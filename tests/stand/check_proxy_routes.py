"""Verify the public HTTP routes of a running Marketplace proxy."""

import json
import os
import unittest
from email.message import Message
from html.parser import HTMLParser
from http.cookies import SimpleCookie
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urljoin
from urllib.request import HTTPRedirectHandler, build_opener


ROOT = Path(__file__).resolve().parents[2]


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class PageLinks(HTMLParser):
    def __init__(self, body: bytes):
        super().__init__()
        self.urls: set[str] = set()
        self.feed(body.decode("utf-8"))

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if name in {"href", "src", "action"} and value:
                self.urls.add(value)


class ProxyRoutes(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.origin = os.environ.get("PROXY_URL", "http://127.0.0.1:8080").rstrip("/")
        cls.opener = build_opener(NoRedirect())

    def get(
        self, route: str, status: int = 200, content_type: str | None = None
    ) -> tuple[Message, bytes]:
        try:
            response = self.opener.open(self.origin + route, timeout=5)
        except HTTPError as error:
            response = error
        except URLError as error:
            self.fail(f"GET {route}: {error.reason}")
        with response:
            self.assertEqual(response.code, status, f"GET {route}")
            self.assertEqual(response.headers.get_all("Server"), ["Marketplace"], route)
            if content_type:
                self.assertEqual(response.headers.get_content_type(), content_type, route)
            return response.headers, response.read()

    def check_file(self, body: bytes, filename: str):
        self.assertTrue(body == (ROOT / filename).read_bytes(), f"response differs from {filename}")

    def redirect(self, route: str, destination: str, status: int = 308):
        headers, _ = self.get(route, status)
        self.assertEqual(headers.get("Location"), destination, route)

    def test_api_routes(self):
        _, body = self.get("/api/v2/products?limit=1", content_type="application/json")
        self.assertIsInstance(json.loads(body)["items"], list)
        self.get("/api/v2/users/me", 401, "application/problem+json")
        self.get("/api/v2/docs-extra", 404, "application/problem+json")
        for route in ("/api/v2", "/api/v2/"):
            self.get(route, 404)

    def test_swagger_prefix(self):
        prefix = "/api/v2/docs/"
        self.redirect("/api/v2/docs?ref=probe", prefix + "?ref=probe")
        _, page = self.get(prefix, content_type="text/html")
        links = {urljoin(self.origin + prefix, route) for route in PageLinks(page).urls}
        for filename in ("swagger-ui.css", "swagger-ui-bundle.js", "init.js"):
            route = prefix + filename
            self.assertIn(self.origin + route, links)
            self.get(route)
        _, spec = self.get(prefix + "openapi.yaml", content_type="application/yaml")
        self.check_file(spec, "api/openapi.yaml")
        self.get("/swagger/", 404)

    def test_mpa_prefix(self):
        self.redirect("/legacy", "/legacy/")
        _, page = self.get("/legacy/", content_type="text/html")
        local_links = {route for route in PageLinks(page).urls if route.startswith("/")}
        self.assertIn("/legacy/login", local_links)
        self.assertIn("/legacy/static/css/style.css", local_links)
        self.assertTrue(all(route.startswith("/legacy/") for route in local_links), local_links)
        self.get("/legacy/static/css/style.css", content_type="text/css")
        self.redirect("/legacy/orders", "/legacy/login", 303)
        for route in (
            "/login", "/legacy/api/v2/products", "/legacy/swagger/",
            "/legacy/health", "/legacy/ready",
        ):
            self.get(route, 404)

    def test_welcome_and_images(self):
        self.redirect("/reserved?ref=probe", "/reserved/?ref=probe")
        _, home = self.get("/", content_type="text/html")
        self.check_file(home, "static/index.html")
        _, reserved = self.get("/reserved/", content_type="text/html")
        self.assertTrue(reserved == home, "/ and /reserved/ must serve the same HTML")
        links = PageLinks(home).urls
        for filename in ("catalog.png", "product.png", "cart-checkout.png", "orders-payment.png"):
            route = "/static/img/" + filename
            self.assertIn(route, links)
            _, body = self.get(route, content_type="image/png")
            self.check_file(body, route.lstrip("/"))
        for route in ("/reserved/missing", "/static/img/missing.png", "/missing"):
            self.get(route, 404)

    def test_documentation(self):
        _, page = self.get("/documentation", content_type="text/html")
        self.check_file(page, "static/documentation.html")
        for route in ("/static/assets/pages.css", "/static/assets/documentation.js",
                      "/static/assets/markdown-it.min.js"):
            self.assertIn(route, PageLinks(page).urls)
            _, asset = self.get(route)
            self.check_file(asset, route.lstrip("/"))
        _, diagram = self.get("/diagrams/out/UseCases.png", content_type="image/png")
        self.check_file(diagram, "diagrams/out/UseCases.png")
        headers, body = self.get("/documentation/raw", content_type="text/plain")
        self.assertEqual(headers.get_content_charset(), "utf-8")
        self.check_file(body, "README.md")
        for route in ("/documentation/missing", "/diagrams/src/UseCases.puml",
                      "/static/documentation.html", "/static/assets/missing.js"):
            self.get(route, 404)

    def test_management_links(self):
        _, page = self.get("/management", content_type="text/html")
        expected = {
            "/", "/reserved/", "/legacy/", "/api/v2/products",
            "/api/v2/docs/", "/documentation", "/admin/", "/status",
        }
        self.assertFalse(expected - PageLinks(page).urls, "management page is missing required links")
        self.get("/management/", 404)

    def test_diagnostics(self):
        _, page = self.get("/status", content_type="text/html")
        self.check_file(page, "static/status.html")
        for route in ("/static/assets/pages.css", "/static/assets/status.js"):
            self.assertIn(route, PageLinks(page).urls)
            _, asset = self.get(route)
            self.check_file(asset, route.lstrip("/"))
        headers, status = self.get("/status/raw", content_type="text/plain")
        self.assertEqual(headers.get("Cache-Control"), "no-store")
        self.assertIn(b"Active connections:", status)
        self.get("/status/missing", 404)
        _, health = self.get("/health", content_type="text/plain")
        self.assertEqual(health, b"ok\n")
        _, ready = self.get("/ready", content_type="text/plain")
        self.assertEqual(ready, b"ready\n")

    def test_admin_requires_login(self):
        self.redirect("/admin", "/admin/")
        for route in ("/admin/", "/admin/browser/"):
            headers, _ = self.get(route, 302)
            self.assertEqual(headers.get("Location", "").partition("?")[0], "/admin/login", route)
        headers, _ = self.get("/admin/login", content_type="text/html")
        cookies = SimpleCookie()
        for header in headers.get_all("Set-Cookie", []):
            cookies.load(header)
        self.assertIn("pga4_session", cookies)
        self.assertEqual(cookies["pga4_session"]["path"], "/admin/")
        self.get("/admin-extra", 404)


if __name__ == "__main__":
    unittest.main(verbosity=2)
