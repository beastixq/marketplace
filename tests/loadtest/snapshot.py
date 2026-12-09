from dataclasses import dataclass
import hashlib
import os
from pathlib import Path
import tempfile

from prepare_buyers import prepare_buyer, verify_buyer_login
import stand


BUYER_PASSWORD = "Lab4-demo-buyers-01"


@dataclass(frozen=True)
class Snapshot:
    buyers: int
    products: int
    sha256: str


def start_database(compose) -> dict[str, str]:
    stand.command([*compose, "up", "-d", "--wait", "--wait-timeout", "75", "db", "cache"])
    env = database_env(compose)
    # The archive grants privileges to roles created by the migrations.
    stand.command(["make", "migrate"], env=env)
    return env


def database_env(compose) -> dict[str, str]:
    port = stand.port_url(compose, "db", 5432).rsplit(":", 1)[1]
    return dict(os.environ, DATABASE_URL=f"postgres://postgres:postgres@127.0.0.1:{port}/marketplace?sslmode=disable")


def query(compose, sql: str) -> list[str]:
    return stand.output([*compose, "exec", "-T", "db", "psql", "-v", "ON_ERROR_STOP=1",
                         "-U", "postgres", "-d", "marketplace", "-Atc", sql]).split("|")


def fixture_sizes(compose) -> tuple[int, int]:
    buyers, largest, addressed, products = query(compose, """
        WITH buyers AS (
            SELECT id, substring(email from '^p([1-9][0-9]*)@lab4[.]test$')::bigint AS number
            FROM users
            WHERE role = 'buyer' AND deleted_at IS NULL
        )
        SELECT count(*), coalesce(max(number), 0),
               count(*) FILTER (WHERE (SELECT count(*) FROM addresses WHERE user_id = buyers.id) = 1),
               (SELECT count(*) FROM products WHERE deleted_at IS NULL)
        FROM buyers WHERE number IS NOT NULL
    """)
    if buyers != largest or buyers != addressed:
        raise ValueError("The snapshot must contain consecutive Lab 4 buyers with one address each.")
    if int(products) < 3:
        raise ValueError("The snapshot must contain at least three available catalog entries.")
    return int(buyers), int(products)


def restore(compose, archive: Path) -> Snapshot:
    env = start_database(compose)
    with archive.open("rb") as dump:
        checksum = hashlib.file_digest(dump, "sha256").hexdigest()
        dump.seek(0)
        stand.command([*compose, "exec", "-T", "db", "pg_restore", "--clean", "--if-exists",
                       "--exit-on-error", "-U", "postgres", "-d", "marketplace"], stdin=dump)
    # Restoring the archive also restores its schema and goose version.
    stand.command(["make", "migrate"], env=env)
    buyers, products = fixture_sizes(compose)
    return Snapshot(buyers, products, checksum)


def prepare(compose, destination: Path, buyer_count: int, baseline: Path | None = None,
            *, seed_profile: str = "bulk"):
    if baseline is None:
        env = start_database(compose)
        stand.command(["go", "run", "./cmd/seed", "-config", "config/docker.yaml",
                       "-profile", seed_profile], env=env)
        buyers = 0
    else:
        buyers = restore(compose, baseline).buyers
        if buyers >= buyer_count:
            raise ValueError("The requested pool must be larger than the source pool.")

    counts = query(compose, "SELECT (SELECT count(*) FROM sellers), (SELECT count(*) FROM products), "
                   "(SELECT count(*) FROM orders), (SELECT count(*) FROM reviews)")
    products = "10000" if seed_profile == "large-catalog" else "2000"
    if counts != ["1000", products, "15000", "2800"]:
        raise RuntimeError(f"Unexpected seed counts for sellers, products, orders, reviews: {counts}")
    url = stand.start_api(compose)
    if buyers:
        verify_login(url)
    for index in range(buyers + 1, buyer_count + 1):
        prepare_buyer(url, index, BUYER_PASSWORD)
    if fixture_sizes(compose)[0] != buyer_count:
        raise RuntimeError("Prepared buyer count differs from the request.")
    stand.command([*compose, "stop", "api"])

    destination.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=destination.parent, prefix=".snapshot-", suffix=".dump") as dump:
        stand.command([*compose, "exec", "-T", "db", "pg_dump", "-U", "postgres", "-Fc", "marketplace"],
                      stdout=dump)
        os.link(dump.name, destination)


def verify_login(base_url: str):
    verify_buyer_login(base_url, BUYER_PASSWORD)


def configure_reader(compose):
    env = dict(database_env(compose), READER_DB_PASSWORD=stand.READER_PASSWORD)
    stand.command(["make", "configure-reader"], env=env)
