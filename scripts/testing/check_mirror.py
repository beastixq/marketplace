"""Verify mirror routing, prefix handling, replica lag and purchase on a disposable stand."""

import argparse
from collections import Counter
from http.cookiejar import CookieJar
import json
import re
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlencode, urlsplit
from urllib.request import HTTPCookieProcessor, Request, build_opener
from uuid import uuid4

from check_balance import address, container, docker, origin
from check_proxy_routes import NoRedirect, PageLinks
from check_replication import sql, wait_for


def main(project):
    proxy = container(project, "nginx")
    primary = container(project, "db")
    standby = container(project, "db-replica")
    writer = container(project, "mirror-api")
    readers = [container(project, f"mirror-read-{n}") for n in (1, 2)]
    base = origin(proxy, 80)
    browser = build_opener(NoRedirect(), HTTPCookieProcessor(CookieJar()))
    prefix = "/mirror/api/v2"

    def probe(path, status=200, *, method="GET", payload=None, token=None, form=None,
              headers=None, target=base):
        request_headers = dict(headers or {})
        body = None
        if payload is not None:
            request_headers["Content-Type"] = "application/merge-patch+json" if method == "PATCH" else "application/json"
            body = json.dumps(payload).encode()
        if form is not None:
            request_headers["Content-Type"] = "application/x-www-form-urlencoded"
            body = urlencode(form).encode()
        if token:
            request_headers["Authorization"] = "Bearer " + token
        try:
            response = browser.open(Request(target + path, body, request_headers, method=method), timeout=5)
        except HTTPError as error:
            response = error
        with response:
            body = response.read()
            assert response.status == status, (method, path, response.status, body[:500])
            if target == base:
                assert response.headers.get_all("Server") == ["Marketplace"], (method, path)
            return response.headers, body

    def api(path, status=200, **kwargs):
        headers, body = probe(prefix + path, status, **kwargs)
        return headers, json.loads(body) if body else None

    def catch_up():
        lsn = sql(primary, "SELECT pg_current_wal_lsn()")
        wait_for(lambda: sql(standby, f"SELECT pg_last_wal_replay_lsn() >= '{lsn}'::pg_lsn") == "t",
                 "standby did not replay primary WAL")

    headers, _ = probe("/mirror", 308)
    assert headers["Location"] == "/mirror/"
    headers, home = probe("/mirror/")
    assert headers.get_content_type() == "text/html"
    links = PageLinks(home).urls
    assert "/mirror/legacy/" in links and "/legacy/" not in links
    assert "/mirror/static/img/catalog.png" in links
    probe("/mirror/static/img/catalog.png")
    _, page = probe("/mirror/legacy/")
    links = PageLinks(page).urls
    assert "/mirror/legacy/login" in links and "/mirror/legacy/static/css/style.css" in links
    assert all(url.startswith("/mirror/legacy/") for url in links if url.startswith("/")), links
    probe("/mirror/legacy/static/css/style.css")
    assert probe("/mirror/legacy/orders", 303)[0]["Location"] == "/mirror/legacy/login"
    probe("/mirror/legacy/api/v2/products", 404)
    probe("/mirror/health")
    probe("/mirror/ready")
    assert probe("/mirror/api/v2/docs", 308)[0]["Location"] == "/mirror/api/v2/docs/"
    for path in ("", "init.js", "swagger-ui.css", "swagger-ui-bundle.js"):
        probe("/mirror/api/v2/docs/" + path)
    _, spec = probe("/mirror/api/v2/docs/openapi.yaml")
    assert b"url: /mirror" in spec
    _, problem = api("/users/me", 401)
    assert problem["instance"] == prefix + "/users/me"
    print("Mirror home, MPA assets/redirects, Swagger and Problem Details use the correct prefix.")

    before = len(docker("logs", proxy).splitlines())
    for _ in range(40):
        _, page = api("/products?page=1&limit=1")
        assert page["page"] == 1 and page["limit"] == 1
    lines = docker("logs", proxy).splitlines()[before:]
    counts = Counter(match.group(1) for line in lines
                     if (match := re.search(r'"GET /mirror/api/v2/products" 200 upstream=([^ ]+)', line)))
    assert counts == {address(writer): 20, **{address(reader): 10 for reader in readers}}, counts
    print("Mirror GET distribution:", dict(counts))

    admin = api("/tokens", 201, method="POST",
                payload={"email": "admin@marketplace.local", "password": "admin123"})[1]["access_token"]

    sql(standby, "SELECT pg_wal_replay_pause()")
    try:
        wait_for(lambda: sql(standby, "SELECT pg_get_wal_replay_pause_state()") == "paused", "replay not paused")
        headers, category = api("/categories", 201, method="POST", token=admin,
                                payload={"name": "c1", "description": ""})
        category_path = f"/categories/{category['id']}"
        assert headers["Location"] == prefix + category_path
        for reader in readers:
            probe("/api/v2" + category_path, 404, target=origin(reader, 8080))
            _, response = probe("/api/v2/categories", 403, method="POST", token=admin,
                                payload={"name": "c2"}, target=origin(reader, 8080))
            assert json.loads(response)["code"] == "read_only_instance"
        # The main application's readers still use primary, which is current.
        probe("/api/v2" + category_path)
        print("Write from mirror reached primary; both mirror readers lacked c1 during paused WAL replay.")
    finally:
        sql(standby, "SELECT pg_wal_replay_resume()")
    catch_up()
    for _ in range(4):
        assert api(category_path)[1]["id"] == category["id"]
    print("All mirror instances read c1 after replay resumed.")
    assert api(category_path, method="PATCH", token=admin, payload={"name": "c2"})[1]["name"] == "c2"
    catch_up()
    assert api(category_path)[1]["name"] == "c2"

    # A real purchase exercises the prefixed payment URL and MPA form/redirect.
    password = "Synthetic-mirror-test"
    tokens = {}
    users = {}
    for role, name in (("buyer", "p2"), ("seller", "s1")):
        email = f"{name}@mirror.test"
        credentials = {"email": email, "password": password}
        headers, users[role] = api("/users", 201, method="POST",
                                  payload=dict(credentials, role=role, full_name=name))
        assert headers["Location"] == f"{prefix}/users/{users[role]['id']}"
        tokens[role] = api("/tokens", 201, method="POST", payload=credentials)[1]["access_token"]
    seller, buyer = tokens["seller"], tokens["buyer"]
    api("/sellers", 201, method="POST", token=seller, payload={"company_name": "s1", "description": ""})
    _, product = api("/products", 201, method="POST", token=seller,
                     payload={"name": "p1", "description": "", "price": "100.00", "stock_quantity": 10,
                              "category_ids": [category["id"]]})
    _, delivery = api("/users/me/addresses", 201, method="POST", token=buyer,
                      payload={"city": "c1", "street": "s1", "house": "1", "zip_code": "1", "is_default": True})
    api("/users/me/cart/items", 201, method="POST", token=buyer,
        payload={"product_id": product["id"], "quantity": 1})
    catch_up()
    _, cart = api("/users/me/cart", token=buyer)
    _, checkout = api("/orders", 201, method="POST", token=buyer,
                      payload={"cart_id": cart["id"], "address_id": delivery["id"]},
                      headers={"Idempotency-Key": str(uuid4())})
    order_id = checkout["orders"][0]["id"]
    catch_up()
    _, payment = api(f"/orders/{order_id}/payment-link", token=buyer)
    assert payment["payment_url"].startswith(base + "/mirror/legacy/mock_bank/payment?")
    payment_url = urlsplit(payment["payment_url"])
    assert payment_url.path == "/mirror/legacy/mock_bank/payment", payment_url.path
    headers, _ = probe("/mirror/legacy/login", 303, method="POST",
                       form={"email": "p2@mirror.test", "password": password})
    assert headers["Location"] == "/mirror/legacy/"
    assert "Path=/mirror/legacy/" in headers["Set-Cookie"]
    _, payment_page = probe(payment_url.path + "?" + payment_url.query)
    assert "/mirror/legacy/mock_bank/payment" in PageLinks(payment_page).urls
    headers, _ = probe(payment_url.path, 303, method="POST",
                       form={"token": parse_qs(payment_url.query)["token"][0], "result": "paid"})
    assert headers["Location"] == f"/mirror/legacy/orders/{order_id}?payment=success"
    catch_up()
    assert api(f"/orders/{order_id}", token=buyer)[1]["status"] == "paid"
    print("Mirror registration, cart, checkout, prefixed MPA payment and redirect: passed.")
    api("/tokens/current", 204, method="DELETE", token=buyer)
    api("/users/me", 401, token=buyer)
    probe("/api/v2/users/me", 401, token=buyer)
    print("JWT revoked through mirror is rejected by both versions.")

    lines = docker("logs", proxy).splitlines()[before:]
    writes = [match.group(1) for line in lines
              if (match := re.search(r'"(?:POST|PATCH|DELETE|PUT) /mirror/(?:api/v2/|legacy/)[^"]+" \d+ upstream=([^ ]+)', line))]
    assert writes and set(writes) == {address(writer)}, writes
    assert "order expiration worker started" in docker("logs", container(project, "api"))
    assert all("order expiration worker started" not in docker("logs", instance)
               for instance in [writer, *readers, container(project, "api-read-1"), container(project, "api-read-2")])
    print(f"All {len(writes)} mirror writes reached mirror-api; only the main worker runs.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, help="Disposable project with a fresh migrated database.")
    main(parser.parse_args().project)
