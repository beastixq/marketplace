"""Verify asynchronous physical PostgreSQL replication on a disposable Compose project."""

import argparse
import os
import subprocess
import time


def container(project, service):
    ids = subprocess.check_output(
        ["docker", "ps", "-q", "--filter", f"label=com.docker.compose.project={project}",
         "--filter", f"label=com.docker.compose.service={service}"], text=True
    ).splitlines()
    if len(ids) != 1:
        raise RuntimeError(f"expected one running {project}/{service} container, got {ids}")
    return ids[0]


def sql_command(cid, query, user="postgres", *, tcp=False):
    command = ["docker", "exec"]
    if tcp:
        command += ["-e", "PGPASSWORD"]
    command += [cid, "psql"]
    if tcp:
        command += ["-h", "127.0.0.1"]
    return command + ["-U", user, "-d", "marketplace", "-v", "ON_ERROR_STOP=1", "-Atc", query]


def sql(cid, query, *, user="postgres", password=None):
    command = sql_command(cid, query, user, tcp=password is not None)
    env = dict(os.environ)
    if password is not None:
        env["PGPASSWORD"] = password
    return subprocess.check_output(command, env=env, text=True).strip()


def wait_for(check, description, timeout=30):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if check():
            return
        time.sleep(0.1)
    raise TimeoutError(description)


def main(project):
    primary = container(project, "db")
    replica = container(project, "db-replica")
    assert sql(primary, "SELECT pg_is_in_recovery()") == "f"
    assert sql(replica, "SELECT pg_is_in_recovery()") == "t"
    assert sql(replica, "SHOW transaction_read_only") == "on"
    wait_for(lambda: sql(primary, """
        SELECT count(*) FROM pg_stat_replication
        WHERE application_name = 'marketplace-replica'
          AND state = 'streaming' AND sync_state = 'async'
    """) == "1", "replica did not enter asynchronous streaming")

    # Use a fresh database. A marker written after the base backup proves WAL replay.
    sql(primary, "INSERT INTO categories(name, description) VALUES ('c1', '')")
    wait_for(lambda: sql(replica, "SELECT count(*) FROM categories WHERE name='c1'") == "1",
             "c1 did not replicate")
    print("Primary -> standby: c1 replicated; pg_stat_replication=streaming/async.")

    # Deliberately pause replay, not WAL receiving, to demonstrate stale reads.
    sql(replica, "SELECT pg_wal_replay_pause()")
    try:
        wait_for(lambda: sql(replica, "SELECT pg_get_wal_replay_pause_state()") == "paused",
                 "WAL replay did not pause")
        sql(primary, "INSERT INTO categories(name, description) VALUES ('c2', '')")
        target_lsn = sql(primary, "SELECT pg_current_wal_lsn()")
        assert sql(replica, "SELECT count(*) FROM categories WHERE name='c2'") == "0"
        wait_for(lambda: sql(replica, f"SELECT pg_last_wal_receive_lsn() >= '{target_lsn}'::pg_lsn") == "t",
                 "standby did not receive the marker WAL")
        lag = sql(replica, "SELECT pg_wal_lsn_diff(pg_last_wal_receive_lsn(), pg_last_wal_replay_lsn())")
        assert int(lag) > 0, lag
        print(f"Paused replay: c2 absent on standby; received but not replayed: {lag} bytes.")
    finally:
        started = time.monotonic()
        sql(replica, "SELECT pg_wal_replay_resume()")

    wait_for(lambda: sql(replica, "SELECT count(*) FROM categories WHERE name='c2'") == "1",
             "c2 did not replicate after resume")
    assert sql(replica, f"SELECT pg_last_wal_replay_lsn() >= '{target_lsn}'::pg_lsn") == "t"
    print(f"Replay resumed: c2 visible after {(time.monotonic() - started) * 1000:.0f} ms (functional poll).")

    denied = subprocess.run(sql_command(replica, "UPDATE categories SET name=name WHERE false"),
                            capture_output=True, text=True)
    assert denied.returncode != 0 and "read-only transaction" in denied.stderr, denied.stderr
    assert sql(replica, "SELECT count(*) FROM categories WHERE name IN ('c1','c2')") == "2"
    print("Direct UPDATE on standby rejected.")

    # The existing application reader login and grants must also survive physical copy/replay.
    result = sql(replica, "SELECT current_user, count(*) FROM categories WHERE name IN ('c1','c2')",
                 user="marketplace_reader", password=os.environ["READER_DB_PASSWORD"])
    assert result == "marketplace_reader|2", result
    print("marketplace_reader authenticated on standby and read replicated data.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, help="Disposable Compose project with a fresh database.")
    main(parser.parse_args().project)
