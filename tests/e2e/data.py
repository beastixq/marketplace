"""API arrangement and fail-closed PostgreSQL cleanup for one synthetic case."""

from __future__ import annotations

import json
import hashlib
import os
import secrets
import subprocess
import socket
import sys
import uuid
from pathlib import Path
from typing import NotRequired, TypedDict

from tests.e2e.client import API
from tests.e2e.mailbox import Mailbox, email_required


class Manifest(TypedDict):
    run_id: str
    marker: str
    emails: dict[str, str]
    ids: dict[str, int]
    cleaned: bool
    database_cleaned: NotRequired[bool]
    checkout_key: NotRequired[str]
    cache_keys: NotRequired[list[str]]


def save_manifest(path: str | Path, manifest: Manifest) -> None:
    temporary = Path(path).with_suffix(".tmp")
    temporary.write_text(json.dumps(manifest, indent=2))
    temporary.replace(path)


class AccountData:
    """Own the registered accounts and issued tokens for a single scenario."""

    def __init__(self, api: API, roles: tuple[str, ...] = ("buyer",)) -> None:
        self.api: API = api
        self.marker: str = "e2e-" + os.environ["RUN_ID"] + "-" + uuid.uuid4().hex[:8]
        self.path: Path = Path(os.getenv("TEST_OUTPUT", "/run")) / "fixtures" / (self.marker + ".json")
        self.path.parent.mkdir(parents=True, exist_ok=True)
        self.manifest: Manifest = {"run_id": os.environ["RUN_ID"], "marker": self.marker, "emails": {
            role: f"{self.marker}-{role}@example.test" for role in roles},
            "ids": {}, "cleaned": False}
        self.passwords = {role: secrets.token_urlsafe(32) for role in roles}
        self.tokens: dict[str, str] = {}
        self.issued_tokens: list[str] = []
        self.save()

    def save(self) -> None:
        save_manifest(self.path, self.manifest)

    def remember(self, name: str, value: int) -> int:
        self.manifest["ids"][name] = value
        self.save()
        return value

    def credentials(self, role: str, password: str | None = None) -> dict[str, str]:
        return {"email": self.manifest["emails"][role],
                "password": self.passwords[role] if password is None else password}

    def register(self, role: str) -> dict:
        user = self.api.call("POST", "/users", 201, body={
            **self.credentials(role), "full_name": {"buyer": "u1", "seller": "s1"}[role], "role": role,
        })
        self.remember(role + "_id", user["id"])
        return user

    def issue_token(self, role: str, password: str | None = None) -> str:
        if email_required():
            challenge = self.api.call("POST", "/tokens", 202, body=self.credentials(role, password))
            if "access_token" in challenge:
                raise AssertionError("JWT issued before email confirmation")
            code = Mailbox().code(self.manifest["emails"][role], challenge["challenge_id"])
            return self.confirm_token(role, challenge["challenge_id"], code)
        result = self.api.call("POST", "/tokens", 201, body=self.credentials(role, password))
        return self.remember_token(role, result)

    def confirm_token(self, role: str, challenge_id: str, code: str) -> str:
        result = self.api.call("POST", "/tokens/confirmations", 201,
                               body={"challenge_id": challenge_id, "code": code})
        return self.remember_token(role, result)

    def remember_token(self, role: str, result: dict) -> str:
        token = result["access_token"]
        assert isinstance(token, str) and token, "login did not return an access token"
        self.tokens[role] = token
        self.issued_tokens.append(token)
        credential_path = self.path.with_suffix(".credentials")
        temporary = credential_path.with_name(f".{credential_path.stem}.tmp.credentials")
        temporary.touch(mode=0o600, exist_ok=True)
        temporary.write_text(json.dumps(self.issued_tokens))
        temporary.replace(credential_path)
        assert result["token_type"] == "Bearer"
        return token

    def cleanup(self) -> None:
        cleanup_manifest(self.path, self.api)


class PurchaseData(AccountData):
    # Created only by prepare(); cleanup relies on the persisted manifest after partial failures.
    seller_id: int
    product_id: int
    address_id: int

    def __init__(self, api: API) -> None:
        super().__init__(api, ("buyer", "seller"))

    def checkout_key(self) -> str:
        if "checkout_key" not in self.manifest:
            self.manifest["checkout_key"] = str(uuid.uuid4())
            self.save()  # A committed checkout may outlive the runner or its HTTP response.
        return self.manifest["checkout_key"]

    def prepare(self) -> PurchaseData:
        categories = self.api.call("GET", "/categories")["items"]
        assert categories, "v2 fixture requires an existing catalog category; prepare the TAD stand"
        for role in ("buyer", "seller"):
            user = self.register(role)
            current = self.api.call("GET", "/users/me", token=self.issue_token(role))
            assert current == user
            assert current["email"] == self.manifest["emails"][role] and current["role"] == role
            if os.getenv("TEST_FAULT") == "fixture" and role == "buyer":
                raise RuntimeError("requested partial API-fixture failure after persisted buyer")
        self.seller_id = self.remember("seller_profile_id", self.api.call("POST", "/sellers", 201,
            token=self.tokens["seller"], body={"company_name": "s1", "description": ""})["id"])
        self.product_id = self.remember("product_id", self.api.call("POST", "/products", 201,
            token=self.tokens["seller"], body={"name": "p1", "description": "", "price": "125.50",
                                             "stock_quantity": 3, "category_ids": [categories[0]["id"]]})["id"])
        self.address_id = self.remember("address_id", self.api.call("POST", "/users/me/addresses", 201,
            token=self.tokens["buyer"], body={"city": "c1", "street": "s1", "house": "1",
                                            "zip_code": "123456", "is_default": True})["id"])
        return self


def cleanup_manifest(path: str | Path, api: API | None = None) -> None:
    manifest: Manifest = json.loads(Path(path).read_text())
    if manifest["cleaned"]:
        verify_deleted_tokens(path, api)
        return
    if not manifest.get("database_cleaned"):
        sql = Path(__file__).with_name("cleanup.sql").read_text()
        result = subprocess.run(["psql", os.environ["DATABASE_URL"], "--no-psqlrc", "--set", "ON_ERROR_STOP=1",
                                 "--set", "manifest=" + json.dumps(manifest)], input=sql, text=True, capture_output=True)
        diagnostics = Path(path).with_suffix(".cleanup.log")
        diagnostics.write_text(result.stdout + result.stderr)
        if result.returncode:
            raise RuntimeError(f"owned-data cleanup refused/failed; see {diagnostics.name}")
        manifest["cache_keys"] = owned_cache_keys(result.stdout, os.environ["DATABASE_URL"])
        manifest["database_cleaned"] = True
        # The SQL rows no longer exist. Persist the exact keys for retries before contacting Redis.
        save_manifest(path, manifest)
    for key in manifest["cache_keys"]:
        values = [b"DEL", key.encode()]
        request = b"*2\r\n" + b"".join(b"$" + str(len(value)).encode() + b"\r\n" + value + b"\r\n" for value in values)
        with socket.create_connection(("cache", 6379), timeout=5) as connection:
            connection.sendall(request)
            if not connection.recv(100).startswith(b":"):
                raise RuntimeError("owned cache-key cleanup failed")
    if os.getenv("TEST_MAIL_URL"):
        mailbox = Mailbox()
        for email in manifest["emails"].values():
            mailbox.cleanup(email)
    manifest["cleaned"] = True
    save_manifest(path, manifest)
    verify_deleted_tokens(path, api)


def owned_cache_keys(sql_output: str, api_dsn: str) -> list[str]:
    # The Compose API and runner use the same DATABASE_URL. Only locked rows
    # matched by cleanup.sql can supply product IDs/revisions or receipt scopes.
    namespace = hashlib.sha256(api_dsn.encode()).hexdigest()
    keys = []
    for line in sql_output.splitlines():
        if line.startswith("CACHE_PRODUCT="):
            product_id, max_revision = map(int, line.removeprefix("CACHE_PRODUCT=").split(":"))
            keys.extend(f"v2:products:{namespace}:{product_id}:{revision}" for revision in range(1, max_revision + 1))
        elif line.startswith("CACHE_RECEIPT="):
            buyer_id, key = line.removeprefix("CACHE_RECEIPT=").split(":")
            scope = f"{int(buyer_id)}:{uuid.UUID(key)}".encode()
            keys.append(f"v2:checkout:{hashlib.sha256(scope).hexdigest()}")
    return keys


def verify_deleted_tokens(path: str | Path, api: API | None = None) -> None:
    credentials = Path(path).with_suffix(".credentials")
    if credentials.exists():
        tokens: list[str] = json.loads(credentials.read_text())
        for token in tokens:
            (api or API()).call("GET", "/users/me", 401, token=token)
        credentials.unlink()


def check_cleanup_guards() -> None:
    own, other = PurchaseData(API()), PurchaseData(API())
    foreign_item: int | None = None
    try:
        own.prepare()
        other.prepare()
        other.api.call("POST", "/users/me/cart/items", 201, token=other.tokens["buyer"],
                       body={"product_id": own.product_id, "quantity": 1})
        cart = other.api.call("GET", "/users/me/cart", token=other.tokens["buyer"])
        foreign_item = cart["items"][0]["product_id"]
        assert foreign_item == own.product_id
        try:
            own.cleanup()
        except RuntimeError:
            diagnostics = own.path.with_suffix(".cleanup.log").read_text()
            assert "foreign references to run data" in diagnostics
        else:
            raise AssertionError("cleanup deleted data with foreign references")
        # Neither side may have lost data when the cleanup was refused.
        own.api.call("GET", "/users/me", token=own.tokens["buyer"])
        assert other.api.call("GET", "/users/me/cart", token=other.tokens["buyer"]) == cart
        assert own.api.call("GET", f"/products/{own.product_id}")["name"] == "p1"
        other.api.call("DELETE", f"/users/me/cart/items/{foreign_item}", 204, token=other.tokens["buyer"])
        foreign_item = None
    finally:
        if foreign_item is not None:
            other.api.call("DELETE", f"/users/me/cart/items/{foreign_item}", 204, token=other.tokens["buyer"])
        own.cleanup()
        other.cleanup()


if __name__ == "__main__":
    if sys.argv[1] != "cleanup-all":
        raise ValueError("expected cleanup-all")
    for manifest_path in (Path(os.getenv("TEST_OUTPUT", "/run")) / "fixtures").glob("*.json"):
        cleanup_manifest(manifest_path)
