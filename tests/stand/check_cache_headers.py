"""Check the full WebLab#5 proxy's HTTP cache and compression policies on demo data."""

import gzip
from http.cookiejar import CookieJar
import os
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import HTTPCookieProcessor, Request, build_opener

from check_proxy_routes import NoRedirect


PUBLIC = "public, max-age=3600"
NO_STORE = "no-store"


def main(origin):
    browser = build_opener(NoRedirect(), HTTPCookieProcessor(CookieJar()))

    def request(route, status=200, *, cache=NO_STORE, encoding="identity", headers=None, form=None):
        request_headers = dict(headers or {}, **{"Accept-Encoding": encoding})
        data = None
        if form is not None:
            request_headers["Content-Type"] = "application/x-www-form-urlencoded"
            data = urlencode(form).encode()
        try:
            response = browser.open(Request(origin + route, data, request_headers), timeout=5)
        except HTTPError as error:
            response = error
        with response:
            body = response.read()
            assert response.status == status, (route, response.status, body[:300])
            assert response.headers.get_all("Cache-Control") == [cache], (route, response.headers.get_all("Cache-Control"))
            assert response.headers.get_all("Server") == ["Marketplace"], route
            return response.headers, body

    public_paths = [
        "/static/img/catalog.png", "/static/assets/pages.css", "/static/assets/documentation.js",
        "/diagrams/out/UseCases.png", "/legacy/static/css/style.css",
        "/mirror/static/img/catalog.png", "/mirror/legacy/static/css/style.css",
    ]
    for route in public_paths:
        headers, _ = request(route, cache=PUBLIC, headers={"Cookie": "legacy_token=invalid"})
        assert headers.get("Set-Cookie") is None, route

    headers, _ = request("/static/img/catalog.png", cache=PUBLIC)
    request("/static/img/catalog.png", 304, cache=PUBLIC, headers={"If-None-Match": headers["ETag"]})
    for route in ("/static/img/missing.png", "/legacy/static/missing.css", "/mirror/static/img/missing.png"):
        request(route, 404)

    for route in ("/", "/mirror/", "/legacy/", "/mirror/legacy/", "/documentation",
                  "/management", "/status", "/status/raw", "/health", "/ready", "/mirror/health",
                  "/mirror/ready", "/admin/login", "/api/v2/products", "/mirror/api/v2/products",
                  "/api/v2/docs/", "/mirror/api/v2/docs/"):
        request(route)
    for route in ("/api/v2/users/me", "/mirror/api/v2/users/me"):
        request(route, 401)

    # The seeded teaching buyer is used only on the disposable test project.
    for prefix in ("/legacy", "/mirror/legacy"):
        request(prefix + "/login", 303, form={"email": "b1@example.test", "password": "Seed123!"})
        request(prefix + "/profile")
    print("Cache-Control: public assets and 304 cached; missing assets, API, personalized and service pages no-store.")

    for route, cache in [
        ("/", NO_STORE), ("/mirror/", NO_STORE), ("/static/assets/pages.css", PUBLIC),
        ("/static/assets/documentation.js", PUBLIC), ("/legacy/static/css/style.css", PUBLIC),
        ("/mirror/legacy/static/css/style.css", PUBLIC), ("/api/v2/products", NO_STORE),
        ("/mirror/api/v2/products", NO_STORE), ("/api/v2/docs/openapi.yaml", NO_STORE),
        ("/mirror/api/v2/docs/openapi.yaml", NO_STORE),
    ]:
        _, plain = request(route, cache=cache)
        assert len(plain) >= 1024, (route, len(plain))
        headers, compressed = request(route, cache=cache, encoding="gzip")
        assert headers.get("Content-Encoding") == "gzip", (route, headers.get("Content-Encoding"))
        assert "accept-encoding" in ",".join(headers.get_all("Vary", [])).lower(), route
        assert gzip.decompress(compressed) == plain, route
        print(f"Gzip {route}: {len(plain)} -> {len(compressed)} bytes")

    for route, cache in [("/static/img/catalog.png", PUBLIC), ("/health", NO_STORE)]:
        headers, _ = request(route, cache=cache, encoding="gzip")
        assert headers.get("Content-Encoding") is None, route
    print("PNG and short health response remain uncompressed.")


if __name__ == "__main__":
    main(os.environ["PROXY_URL"].rstrip("/"))
