"""Check balancing and database roles on an explicitly selected disposable project."""

import argparse
from collections import Counter
import json
import os
import re
import subprocess
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def request(origin, path, method="GET", payload=None, token=None):
    headers = {"Accept": "application/json"}
    if payload is not None:
        headers["Content-Type"] = "application/merge-patch+json" if method == "PATCH" else "application/json"
    if token:
        headers["Authorization"] = "Bearer " + token
    req = Request(origin + path, json.dumps(payload).encode() if payload is not None else None,
                  headers, method=method)
    try:
        response = urlopen(req, timeout=5)
    except HTTPError as error:
        response = error
    with response:
        return response.status, None if response.status == 204 else json.load(response)


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, stderr=subprocess.STDOUT).strip()


def container(project, service):
    ids = docker("ps", "-q", "--filter", f"label=com.docker.compose.project={project}",
                 "--filter", f"label=com.docker.compose.service={service}").splitlines()
    if len(ids) != 1:
        raise RuntimeError(f"expected one container for {project}/{service}, got {ids}")
    return ids[0]


def origin(cid, port):
    return "http://" + docker("port", cid, f"{port}/tcp")


def address(cid):
    return docker("inspect", "--format",
                  "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", cid) + ":8080"


def expect(result, status):
    actual, body = result
    if actual != status:
        raise AssertionError(f"expected HTTP {status}, got {actual}: {body}")
    return body


def main(project):
    api = container(project, "api")
    readers = [container(project, f"api-read-{n}") for n in (1, 2)]
    proxy = container(project, "nginx")
    db = container(project, "db")
    proxy_url = origin(proxy, 80)

    # Capture only requests issued by this check on the disposable stand.
    before = len(docker("logs", proxy).splitlines())
    for _ in range(40):
        expect(request(proxy_url, "/api/v2/products?limit=1"), 200)
    users = "/api/v2/users"
    credentials = {"email": "p1@lab5.test", "password": "Synthetic-lab5-test"}
    user = expect(request(proxy_url, users, "POST",
                          dict(credentials, full_name="p1", role="buyer")), 201)
    token = expect(request(proxy_url, "/api/v2/tokens", "POST", credentials), 201)["access_token"]
    addresses = "/api/v2/users/me/addresses"
    created = expect(request(proxy_url, addresses, "POST", {
        "city": "c1", "street": "s1", "house": "1", "zip_code": "123456", "is_default": True,
    }, token), 201)
    address_path = f"{addresses}/{created['id']}"
    updated = expect(request(proxy_url, address_path, "PATCH", {"street": "s2"}, token), 200)
    assert updated["street"] == "s2", updated
    expect(request(proxy_url, address_path, "DELETE", token=token), 204)
    expect(request(proxy_url, address_path, "PUT", {}, token), 405)
    expect(request(proxy_url, address_path, token=token), 404)

    for reader in readers:
        reader_url = origin(reader, 8080)
        expect(request(reader_url, "/api/v2/products?limit=1"), 200)
        assert expect(request(reader_url, "/api/v2/users/me", token=token), 200)["id"] == user["id"]
        for method, path, payload in [
            ("POST", users, dict(credentials, email="p2@lab5.test", full_name="p2", role="buyer")),
            ("PATCH", "/api/v2/users/me/password", {"current_password": credentials["password"], "new_password": "Other-test-password"}),
            ("DELETE", "/api/v2/tokens/current", None),
        ]:
            problem = expect(request(reader_url, path, method, payload, token), 403)
            assert problem["code"] == "read_only_instance", problem
        assert expect(request(reader_url, "/api/v2/users/me", token=token), 200)["id"] == user["id"]

    lines = docker("logs", proxy).splitlines()[before:]
    reads = Counter()
    writes = Counter()
    for line in lines:
        match = re.search(r'"(GET|POST|PATCH|DELETE|PUT) (/api/v2/[^"]+)" (\d+) upstream=([^ ]+)', line)
        if match:
            method, path, status, upstream = match.groups()
            if method == "GET" and path == "/api/v2/products" and status == "200":
                reads[upstream] += 1
            elif method != "GET" and path in {users, "/api/v2/tokens", addresses, address_path}:
                writes[upstream] += 1
    expected_reads = {address(api): 20, **{address(reader): 10 for reader in readers}}
    assert reads == expected_reads, (reads, expected_reads)
    assert writes == {address(api): 6}, writes
    print("GET:", dict(reads), "POST/PATCH/DELETE/PUT:", dict(writes))

    # Check actual SQL login, then both privilege metadata and rejection of DML.
    env = dict(os.environ, PGPASSWORD=os.environ["READER_DB_PASSWORD"])
    sql = ["docker", "exec", "-e", "PGPASSWORD", db, "psql", "-h", "127.0.0.1",
           "-U", "marketplace_reader", "-d", "marketplace", "-v", "ON_ERROR_STOP=1", "-Atc"]
    select = subprocess.check_output(sql + ["SELECT current_user, count(*) FROM products"], env=env, text=True)
    assert select.startswith("marketplace_reader|"), select
    unchanged = subprocess.check_output(sql + ["SELECT count(*) FROM users WHERE email = 'p2@lab5.test'"], env=env, text=True)
    assert unchanged.strip() == "0", unchanged
    rights = subprocess.check_output(sql + ["""
        SELECT bool_and(has_table_privilege(current_user, format('%I.%I', schemaname, tablename), 'SELECT')
            AND NOT has_table_privilege(current_user, format('%I.%I', schemaname, tablename), 'INSERT,UPDATE,DELETE,TRUNCATE'))
        FROM pg_tables WHERE schemaname = 'public'
    """], env=env, text=True)
    assert rights.strip() == "t", rights
    denied = subprocess.run(sql + ["UPDATE products SET name = name WHERE false"], env=env,
                            capture_output=True, text=True)
    assert denied.returncode != 0 and "permission denied" in denied.stderr, denied.stderr
    print("PostgreSQL: SELECT allowed, UPDATE and mutation privileges denied.")
    assert "order expiration worker started" in docker("logs", api)
    assert all("order expiration worker started" not in docker("logs", cid) for cid in readers)
    print("Expiration worker: primary only.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, help="Disposable Compose project with a fresh database.")
    args = parser.parse_args()
    main(args.project)
