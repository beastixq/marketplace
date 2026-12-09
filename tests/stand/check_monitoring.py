"""Check Grafana, per-instance metrics, and logs on the full WebLab#5 stand."""

import base64
import json
import os
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, build_opener, urlopen

from check_proxy_routes import NoRedirect


SERVICES = {"api", "api-read-1", "api-read-2", "mirror-api", "mirror-read-1", "mirror-read-2"}
SERVICE_LABEL = "container_label_com_docker_compose_service"
PROJECT_LABEL = "container_label_com_docker_compose_project"


def main(origin, project, password):
    credentials = base64.b64encode(f"admin:{password}".encode()).decode()
    monitoring = origin + "/monitoring"

    def grafana(path, **params):
        url = monitoring + path
        if params:
            url += "?" + urlencode(params)
        with urlopen(Request(url, headers={"Authorization": f"Basic {credentials}"}), timeout=10) as response:
            assert response.headers.get_all("Cache-Control") == ["no-store"], path
            assert response.headers.get_all("Server") == ["Marketplace"], path
            return json.load(response)

    def source(uid, endpoint, **params):
        return grafana(f"/api/datasources/proxy/uid/{uid}/{endpoint}", **params)

    try:
        build_opener(NoRedirect()).open(monitoring, timeout=5)
        raise AssertionError("Expected /monitoring redirect")
    except HTTPError as response:
        assert response.code == 308, response.code
        assert response.headers["Location"] == "/monitoring/"
    try:
        build_opener(NoRedirect()).open(monitoring + "/api/dashboards/uid/marketplace", timeout=5)
        raise AssertionError("Grafana dashboard must require authentication")
    except HTTPError as response:
        assert response.code == 401, response.code
    assert grafana("/api/health")["database"] == "ok"

    dashboard = grafana("/api/dashboards/uid/marketplace")["dashboard"]
    for prefix in ("", "/mirror"):
        for _ in range(12):
            with urlopen(origin + prefix + "/api/v2/products?limit=1", timeout=5) as response:
                assert response.status == 200

    prometheus = "marketplace-prometheus"
    loki = "marketplace-loki"
    deadline = time.monotonic() + 90
    while True:
        try:
            for metric in ("container_cpu_usage_seconds_total", "container_memory_usage_bytes"):
                result = source(prometheus, "api/v1/query", query=metric)["data"]["result"]
                assert all(s["metric"][PROJECT_LABEL] == project for s in result), metric
                seen = {s["metric"][SERVICE_LABEL] for s in result}
                assert SERVICES <= seen, (metric, SERVICES - seen)
            logs = source(loki, "loki/api/v1/query_range",
                          query='{service=~"api|api-read-[12]|mirror-api|mirror-read-[12]"} | json | msg="http request" | path="/api/v2/products"',
                          limit=100, start=str(time.time_ns() - 300_000_000_000))["data"]["result"]
            assert all(stream["stream"]["project"] == project for stream in logs)
            seen = {stream["stream"]["service"] for stream in logs}
            assert SERVICES <= seen, ("logs", SERVICES - seen)
            break
        except (AssertionError, URLError):
            if time.monotonic() >= deadline:
                raise
            time.sleep(2)
    print("Grafana requires authentication; Prometheus CPU/memory and Loki API request logs:",
          ", ".join(sorted(SERVICES)))
    print("All returned data belong to project:", project)

    for panel in dashboard["panels"]:
        uid = panel["datasource"]["uid"]
        query = panel["targets"][0]["expr"]
        if uid == prometheus:
            result = source(uid, "api/v1/query", query=query)
        elif panel["type"] == "logs":
            result = source(uid, "loki/api/v1/query_range", query=query, limit=10)
        else:
            result = source(uid, "loki/api/v1/query", query=query)
        assert result["status"] == "success", panel["title"]
        print(f'{panel["title"]}: {len(result["data"]["result"])} series/streams')


if __name__ == "__main__":
    main(os.environ["PROXY_URL"].rstrip("/"), os.environ["MONITORING_PROJECT"],
         os.environ["GRAFANA_ADMIN_PASSWORD"])
