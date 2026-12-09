"""Demonstrate writer outage and natural asynchronous replica delay on a disposable stand."""
import argparse
from collections import Counter
import http.client
import json
import re
import time
from urllib.parse import urlsplit

from check_balance import address, container, docker, origin
from check_replication import sql, wait_for


class Client:
    def __init__(self, base):
        url = urlsplit(base)
        self.connection = http.client.HTTPConnection(url.hostname, url.port, timeout=5)

    def request(self, path, method="GET", payload=None, token=None):
        headers = {"Accept": "application/json"}
        if token:
            headers["Authorization"] = "Bearer " + token
        if payload is not None:
            headers["Content-Type"] = "application/json"
        self.connection.request(method, path, body=json.dumps(payload) if payload is not None else None,
                                headers=headers)
        response = self.connection.getresponse()
        content = response.read()
        body = json.loads(content) if content and (response.getheader("Content-Type") or "").startswith(
            ("application/json", "application/problem+json")) else None
        return response.status, body

    def close(self):
        self.connection.close()


def expect(result, status):
    actual, body = result
    assert actual == status, (status, actual, body)
    return body


def login(client, prefix):
    return expect(client.request(prefix + "/tokens", "POST", {
        "email": "admin@marketplace.local", "password": "admin123",
    }), 201)["access_token"]


def access_entries(proxy, before):
    pattern = re.compile(r'"(GET|POST) (/api/v2/[^"]+)" (\d+) upstream=(.*?) upstream_status=(.*)')
    return [match.groups() for line in docker("logs", proxy).splitlines()[before:]
            if (match := pattern.search(line))]


def check_writer_outage(project, client):
    proxy = container(project, "nginx")
    writer = container(project, "api")
    db = container(project, "db")
    readers = [container(project, "api-read-1"), container(project, "api-read-2")]
    writer_addr = address(writer)
    reader_addresses = {address(reader) for reader in readers}
    token = login(client, "/api/v2")
    path = "/api/v2/categories"
    payload = {"name": "c1000", "description": ""}
    before = len(docker("logs", proxy).splitlines())
    docker("stop", writer)
    try:
        for _ in range(12):
            expect(client.request("/api/v2/products?limit=1"), 200)
        write_status, _ = client.request(path, "POST", payload, token)
        assert write_status in (502, 504), write_status
        assert sql(db, "SELECT count(*) FROM categories WHERE name='c1000'") == "0"
        entries = access_entries(proxy, before)
        reads = [row for row in entries if row[0] == "GET" and row[1] == "/api/v2/products"]
        writes = [row for row in entries if row[0] == "POST" and row[1] == path]
        assert len(reads) == 12 and all(row[2] == "200" for row in reads), reads
        final = Counter(row[3].split(",")[-1].strip() for row in reads)
        assert set(final) == reader_addresses, final
        assert any(writer_addr in row[3] and any(code in row[4] for code in ("502", "504"))
                   for row in reads), reads
        assert len(writes) == 1 and writes[0][2:4] == (str(write_status), writer_addr), writes
        print("Writer unavailable: GET 12/12 HTTP 200, final upstreams", dict(final),
              f"POST HTTP {write_status} only to writer, row absent. NGINX retried failed GET.", flush=True)
    finally:
        docker("start", writer)
    wait_for(lambda: client.request("/ready")[0] == 200, "writer did not recover")
    created = expect(client.request(path, "POST", payload, token), 201)
    assert created["name"] == "c1000"
    time.sleep(11)  # NGINX default passive failure timeout.
    before = len(docker("logs", proxy).splitlines())
    for _ in range(100):
        expect(client.request("/api/v2/products?limit=1"), 200)
    reads = access_entries(proxy, before)
    actual = Counter(row[3].split(",")[-1].strip() for row in reads if row[0] == "GET")
    expected = {address(writer): 50, **{address(reader): 25 for reader in readers}}
    assert set(actual) == set(expected) and sum(actual.values()) == 100, actual
    assert all(abs(actual[cid] - count) <= 2 for cid, count in expected.items()), (actual, expected)
    assert all(row[4] == "200" for row in reads if row[0] == "GET"), reads
    print("Writer restored: POST HTTP 201, GET split", dict(actual), flush=True)


def check_natural_lag(project, writer_client):
    primary = container(project, "db")
    replica = container(project, "db-replica")
    reader = container(project, "mirror-read-1")
    reader_client = Client(origin(reader, 8080))
    token = login(writer_client, "/mirror/api/v2")
    assert sql(replica, "SELECT pg_is_in_recovery()") == "t"
    assert sql(replica, "SHOW transaction_read_only") == "on"
    wait_for(lambda: sql(primary, """
        SELECT count(*) FROM pg_stat_replication
        WHERE application_name='marketplace-replica' AND state='streaming' AND sync_state='async'
    """) == "1", "standby is not asynchronously streaming")
    next_number = int(sql(primary, """
        SELECT greatest(1099, coalesce(max(substring(name from 2)::numeric), 0)) + 1
        FROM categories WHERE name ~ '^c[0-9]+$'
    """))
    expect(reader_client.request("/api/v2/categories"), 200)  # Warm the TCP connection.
    first_statuses = Counter()
    try:
        for number in range(next_number, next_number + 100):
            category = expect(writer_client.request("/mirror/api/v2/categories", "POST",
                                                    {"name": f"c{number}", "description": ""}, token), 201)
            written = time.monotonic_ns()
            path = f"/api/v2/categories/{category['id']}"
            response = reader_client.request(path)
            elapsed = (time.monotonic_ns() - written) / 1e6
            first_statuses[response[0]] += 1
            if response[0] == 404:
                missing_ms = elapsed
                deadline = time.monotonic() + 5
                while response[0] == 404 and time.monotonic() < deadline:
                    response = reader_client.request(path)
                    if response[0] == 404:
                        time.sleep(0.01)
                actual = expect(response, 200)
                assert actual["id"] == category["id"], actual
                found_ms = (time.monotonic_ns() - written) / 1e6
                print(f"Natural lag observed: category {category['id']} first GET 404 at {missing_ms:.3f} ms, "
                      f"then 200 at {found_ms:.3f} ms; direct standby reader, no replay pause.", flush=True)
                break
            actual = expect(response, 200)
            assert actual["id"] == category["id"], actual
        else:
            print("Natural stale read not observed in 100 immediate attempts; this does not prove zero lag.", flush=True)
        print("First GET statuses:", dict(first_statuses), flush=True)
    finally:
        reader_client.close()


def main(project, scenario="all"):
    proxy = container(project, "nginx")
    client = Client(origin(proxy, 80))
    try:
        if scenario in ("all", "outage"):
            check_writer_outage(project, client)
        if scenario in ("all", "lag"):
            check_natural_lag(project, client)
    finally:
        client.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, help="Disposable full mirror Compose project with fresh data.")
    parser.add_argument("--scenario", choices=("all", "outage", "lag"), default="all",
                        help="Run both checks or only the selected one.")
    args = parser.parse_args()
    main(args.project, args.scenario)
