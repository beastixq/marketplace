"""Read only the synthetic recipient's messages from the private Mailpit."""
import os
import re
import time

import allure
import requests


def email_required() -> bool:
    return os.getenv("TEST_EMAIL_REQUIRED") == "true"


class Mailbox:
    def __init__(self) -> None:
        self.url = os.environ["TEST_MAIL_URL"].rstrip("/") + "/api/v1"
        self.session = requests.Session()
        self.session.trust_env = False

    def messages(self, email: str) -> list[dict]:
        response = self.session.get(self.url + "/search", params={"query": "to:" + email, "limit": 200}, timeout=5)
        response.raise_for_status()
        return [message for message in (response.json()["messages"] or [])
                if any(recipient["Address"] == email for recipient in message["To"])]

    def code(self, email: str, challenge_id: str | None = None) -> str:
        with allure.step("Receive confirmation code through Mailpit"):
            deadline = time.monotonic() + 10
            while time.monotonic() < deadline:
                for summary in self.messages(email):
                    if challenge_id is None and summary["Subject"] != "Marketplace recovery code":
                        continue
                    response = self.session.get(self.url + "/message/" + summary["ID"], timeout=5)
                    response.raise_for_status()
                    body = response.json()["Text"]
                    if challenge_id is None or f"Reference: {challenge_id}" in body:
                        code = re.search(r"(?m)^Code: ([0-9]{6})\s*$", body)
                        if code is None:
                            raise AssertionError("email did not contain a six-digit confirmation code")
                        return code.group(1)
                time.sleep(0.2)
            raise AssertionError("no confirmation email for this challenge")

    def cleanup(self, email: str) -> None:
        ids = [message["ID"] for message in self.messages(email)]
        if ids:
            response = self.session.delete(self.url + "/messages", json={"IDs": ids}, timeout=5)
            response.raise_for_status()
            if self.messages(email):
                raise RuntimeError("scenario mail cleanup incomplete")
