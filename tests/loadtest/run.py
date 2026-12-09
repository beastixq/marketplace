import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlencode
from uuid import uuid4

import snapshot
import stand


HERE = stand.HERE
ARTIFACTS = stand.ROOT / "artifacts/lab4"
K6_IMAGE = "grafana/k6:2.2.0"
K6_CPU = "11"
PROXY_K6_CPU = "0,2"
# The two P-core sibling threads share physical execution resources with k6.
PROXY_HOST_CPUS = (0, 1, 2, 3, 8, 9, 10, 11, 12, 13, 14, 15)
MEMORY_LIMIT_BYTES = 1024 ** 3
CATALOG_CART_MODES = ("catalog-read", "cart-write", "mixed")
MODE_SCRIPTS = {"web-html": "buyer.js", "json-api": "buyer-api.js",
                **dict.fromkeys(CATALOG_CART_MODES, "catalog-cart.js")}
LIVE_MODES = (*CATALOG_CART_MODES, "json-api")
SMOKE_PROFILE = HERE / "profiles/monitor-smoke.json"
PROXY_SMOKE_PROFILE = HERE / "profiles/catalog-cart-smoke.json"


def prom_query(url: str, query: str):
    body = json.loads(stand.http_get(url + "/api/v1/query?" + urlencode({"query": query})))
    if body.get("status") != "success":
        raise RuntimeError(f"Prometheus query failed: {body.get('error', 'unknown error')}")
    return body


def verify_resources(compose, k6: str, destination: Path, k6_cpu: str = K6_CPU):
    config = json.loads(stand.output([*compose, "config", "--format", "json"]))
    resources = [(k6, k6_cpu, [*stand.DOCKER, "exec"])]
    resources += [(service, settings["cpuset"], [*compose, "exec", "-T"])
                  for service, settings in config["services"].items()]
    with (destination / "cpu.txt").open("w", encoding="utf-8") as file, \
            (destination / "memory.txt").open("w", encoding="utf-8") as memory_file:
        for service, expected, prefix in resources:
            status = stand.output([*prefix, service, "cat", "/proc/1/status"])
            allowed = next(line.split()[1] for line in status.splitlines() if line.startswith("Cpus_allowed_list:"))
            print(service, allowed, file=file)
            if allowed != expected:
                raise RuntimeError(f"{service} is running on CPU {allowed}; wanted {expected}.")
            container = k6 if service == k6 else stand.output([*compose, "ps", "-q", service])
            memory = int(stand.output([*stand.DOCKER, "inspect", "--format",
                                       "{{.HostConfig.Memory}}", container]))
            print(service, memory, file=memory_file)
            if memory != MEMORY_LIMIT_BYTES:
                raise RuntimeError(f"{service} has RAM limit {memory}; wanted {MEMORY_LIMIT_BYTES}.")


@contextmanager
def run_k6(name: str, compose, fixtures: snapshot.Snapshot, destination: Path, *, mode: str):
    k6 = name + "-k6"
    k6_cpu = PROXY_K6_CPU if mode in CATALOG_CART_MODES else K6_CPU
    args = [
        *stand.DOCKER, "run", "-d", "--name", k6, "--cpuset-cpus", k6_cpu,
        "--memory", str(MEMORY_LIMIT_BYTES),
        "--network", name + "_default", "--label", "com.docker.compose.project=" + name,
        "--label", "com.docker.compose.service=k6", "--user", f"{os.getuid()}:{os.getgid()}",
        "--env", f"BUYER_PASSWORD={snapshot.BUYER_PASSWORD}",
        "--env", f"CATALOG_PRODUCTS={fixtures.products}",
        "--env", "PROFILE_FILE=/results/profile.json",
        "--mount", f"type=bind,src={HERE},dst=/tests,readonly",
        "--mount", f"type=bind,src={destination},dst=/results",
    ]
    if mode in CATALOG_CART_MODES:
        args += ["--env", "BASE_URL=http://nginx", "--env", f"LOAD_WORKLOAD={mode}"]
    args += [K6_IMAGE, "run", "--log-format=json", "--out", "json=/results/http.json.gz",
             "/tests/" + MODE_SCRIPTS[mode]]
    log_path = destination / "k6.log"
    started = time.monotonic()
    try:
        stand.command(args)
        verify_resources(compose, k6, destination, k6_cpu)
        follow = [*stand.DOCKER, "logs", "-f", k6]
        with log_path.open("w", encoding="utf-8") as log:
            with subprocess.Popen(follow, cwd=stand.ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                  text=True, encoding="utf-8", errors="replace") as stream:
                for line in stream.stdout:
                    log.write(line)
                    log.flush()
                    print(line, end="", flush=True)
                if status := stream.wait():
                    raise subprocess.CalledProcessError(status, follow)
        status = stand.output([*stand.DOCKER, "wait", k6])
        if status != "0":
            raise RuntimeError(f"k6 exited with {status}; see {log_path}")
        # Keep the stopped container available while the caller saves monitoring data.
        yield started
    finally:
        subprocess.run([*stand.DOCKER, "rm", "-f", k6], cwd=stand.ROOT,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def save_schedule(destination: Path):
    with (destination / "k6.log").open(encoding="utf-8") as log:
        for line in log:
            if not line.startswith("{"):
                continue
            record = json.loads(line)
            message = record.get("msg", "")
            if record.get("source") == "console" and message.startswith('{"profile":'):
                (destination / "phases.json").write_text(message + "\n", encoding="utf-8")
                return
    raise RuntimeError("The k6 log does not contain a phase schedule.")


def required_buyers(profile: dict, mode: str) -> int:
    target = max(stage["target"] for stage in profile["stages"])
    if mode == "catalog-read":
        return 0
    if mode == "mixed":
        return target // 5
    return target


def validate_catalog_cart_profile(profile: dict, mode: str):
    stages = profile["stages"]
    if sum(stage["seconds"] for stage in stages) > 300:
        raise ValueError("Catalog/cart load duration must not exceed 300 seconds.")
    if mode != "catalog-read":
        targets = {stage["target"] for stage in stages}
        if len(targets) != 1 or required_buyers(profile, mode) > 20:
            raise ValueError("Cart workloads require a constant target and at most 20 writers.")
        if mode == "mixed" and stages[0]["target"] % 5:
            raise ValueError("Mixed target must be divisible by five for the 80/20 split.")


def save_upstreams(name, compose, destination):
    addresses = {}
    services = stand.output([*compose, "config", "--services"]).splitlines()
    for service in ("api", "api-read-1", "api-read-2"):
        if service not in services:
            continue
        container = stand.output([*compose, "ps", "-q", service])
        networks = json.loads(stand.output([*stand.DOCKER, "inspect", "--format",
                                            "{{json .NetworkSettings.Networks}}", container]))
        addresses[networks[name + "_default"]["IPAddress"] + ":8080"] = service
    (destination / "upstreams.json").write_text(json.dumps(addresses, indent=2) + "\n")


def save_host(destination, label):
    with (destination / f"host-{label}.txt").open("w") as file:
        for path in ("/proc/meminfo", "/proc/stat", "/proc/vmstat"):
            print(path, "\n", Path(path).read_text(), file=file)


def host_state():
    memory = next(int(line.split()[1]) for line in Path("/proc/meminfo").read_text().splitlines()
                  if line.startswith("MemAvailable:"))
    vmstat = dict(line.split() for line in Path("/proc/vmstat").read_text().splitlines())
    cpu_ticks = {}
    for line in Path("/proc/stat").read_text().splitlines():
        fields = line.split()
        if fields[0] in {f"cpu{i}" for i in PROXY_HOST_CPUS}:
            ticks = [int(value) for value in fields[1:9]]
            cpu_ticks[fields[0][3:]] = [sum(ticks), ticks[3]]
    return {"memory_kib": memory, "swap": [int(vmstat["pswpin"]), int(vmstat["pswpout"])],
            "cpu_ticks": cpu_ticks}


def host_readiness(before, after):
    cpu_busy = {}
    for cpu in map(str, PROXY_HOST_CPUS):
        total0, idle0 = before["cpu_ticks"][cpu]
        total1, idle1 = after["cpu_ticks"][cpu]
        cpu_busy[cpu] = 100 * (1 - (idle1 - idle0) / (total1 - total0))
    memory = min(before["memory_kib"], after["memory_kib"])
    swap = [last - first for first, last in zip(before["swap"], after["swap"])]
    swap_in_bytes = swap[0] * os.sysconf("SC_PAGE_SIZE")
    cpu_ready = all(busy <= (15 if int(cpu) < 4 else 10) for cpu, busy in cpu_busy.items())
    return {"memory_available_kib": memory, "cpu_busy_percent": cpu_busy,
            "swap_pages_in_out": swap, "swap_in_bytes": swap_in_bytes,
            "passed": (memory >= 4 * 1024**2 and cpu_ready
                       and 0 <= swap_in_bytes <= 1024**2 and swap[1] == 0)}


def wait_for_host(destination):
    attempts = []
    for _ in range(3):
        before = host_state()
        time.sleep(30)
        after = host_state()
        result = host_readiness(before, after)
        attempts.append({"seconds": 30, "before": before, "after": after, **result})
        (destination / "host-readiness.json").write_text(json.dumps(attempts, indent=2) + "\n")
        print("Host readiness:", json.dumps(result), flush=True)
        if result["passed"]:
            return
    raise RuntimeError("Host did not meet the agreed readiness criteria in three 30-second windows.")


def run_profile(name: str, compose, archive: Path, profile: dict, destination: Path, *,
                mode: str, topology: str = "direct"):
    (destination / "profile.json").write_text(json.dumps(profile, indent=4) + "\n", encoding="utf-8")
    fixtures = snapshot.restore(compose, archive)
    (destination / "snapshot.sha256").write_text(fixtures.sha256 + "\n", encoding="utf-8")
    if topology != "direct":
        (destination / "fixtures.json").write_text(json.dumps({
            "buyers": fixtures.buyers, "products": fixtures.products,
        }, indent=2) + "\n", encoding="utf-8")
    required = required_buyers(profile, mode)
    if fixtures.buyers < required:
        raise ValueError(f"The profile requires {required} buyers, but the snapshot contains {fixtures.buyers}.")
    if mode in CATALOG_CART_MODES:
        if fixtures.products != 10000 or fixtures.buyers != 20:
            raise ValueError("Catalog/cart tests require a snapshot with 10,000 products and 20 load buyers.")
        if snapshot.query(compose, "SELECT count(*) FROM orders WHERE status='pending'") != ["0"]:
            raise ValueError("The comparison snapshot must not contain expiring pending orders.")
    if topology == "balanced":
        snapshot.configure_reader(compose)
    api_url = stand.start_api(compose, "cadvisor", "prometheus", topology=topology)
    snapshot.verify_login(api_url)
    prom_url = stand.port_url(compose, "prometheus", 9090)
    stand.poll(lambda: stand.http_get(prom_url + "/-/ready"), 20, "Prometheus")
    project_label = f'container_label_com_docker_compose_project="{name}"'
    postgres_memory = (
        f'container_memory_usage_bytes{{{project_label},container_label_com_docker_compose_service="db"}}'
    )
    stand.poll(lambda: prom_query(prom_url, postgres_memory)["data"]["result"], 20, "PostgreSQL metrics")
    if topology != "direct":
        save_upstreams(name, compose, destination)
        (destination / "topology.txt").write_text(topology + "\n")
        (destination / "commit.txt").write_text(stand.output(["git", "rev-parse", "HEAD"]) + "\n")
        (destination / "tracked-changes.txt").write_text(
            stand.output(["git", "status", "--porcelain", "--untracked-files=no"]) + "\n")
        (destination / "compose-files.txt").write_text("\n".join(stand.compose_files(topology)) + "\n")
        if sum(stage["seconds"] for stage in profile["stages"]) > 5:
            stand.poll(lambda: prom_query(
                prom_url, f'container_blkio_device_usage_total{{{project_label},container_label_com_docker_compose_service="db"}}'
            )["data"]["result"], 20, "PostgreSQL disk metrics")
            wait_for_host(destination)
        save_host(destination, "before")
    print(f"Running k6, logs in {destination}", flush=True)

    with run_k6(name, compose, fixtures, destination, mode=mode) as started:
        finished_at = time.time()
        save_schedule(destination)

        def has_final_sample():
            samples = prom_query(prom_url, "timestamp(" + postgres_memory + ")")["data"]["result"]
            return samples and float(samples[0]["value"][1]) >= finished_at

        stand.poll(has_final_sample, 12, "a PostgreSQL sample after k6 stopped")
        seconds = int(time.monotonic() - started) + 5
        series = prom_query(prom_url, f"{{{project_label}}}[{seconds}s]")
        (destination / "prometheus.json").write_text(json.dumps(series) + "\n")
        if topology != "direct":
            (destination / "nginx.log").write_text(stand.output(
                [*compose, "logs", "--no-color", "--no-log-prefix", "--timestamps", "nginx"]) + "\n")
            save_host(destination, "after")


def read_profile(path: Path) -> dict:
    profile = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(profile, dict) or not isinstance(profile.get("name"), str) or not profile["name"].strip():
        raise ValueError("expected a non-empty profile name")

    unknown = profile.keys() - {"name", "stages", "minCompleted", "errorPercent"}
    if unknown:
        raise ValueError(f"unknown profile fields: {', '.join(sorted(unknown))}")
    stages = profile.get("stages")
    if (not isinstance(stages, list) or not stages or any(
            not isinstance(stage, dict)
            or not isinstance(stage.get("name"), str) or not stage["name"].strip()
            or type(stage.get("seconds")) is not int or stage["seconds"] < 1
            or type(stage.get("target")) is not int or stage["target"] < 1
            for stage in stages)):
        raise ValueError("expected stages with a name, positive seconds and a positive target")
    if len({stage["name"] for stage in stages}) != len(stages):
        raise ValueError("stage names must be unique")
    minimum = profile.get("minCompleted", 0)
    if type(minimum) is not int or minimum < 0:
        raise ValueError("minCompleted must be a non-negative integer")
    error_percent = profile.get("errorPercent", 0)
    if type(error_percent) is not int or error_percent not in (0, 10, 20):
        raise ValueError("errorPercent must be 0, 10 or 20")
    return {"name": profile["name"], "stages": stages, "minCompleted": minimum,
            "errorPercent": error_percent}


def snapshot_path(parser, path: Path) -> Path:
    archive = path.resolve()
    if archive.suffix != ".dump" or not archive.is_file():
        parser.error(f"expected a PostgreSQL .dump file: {archive}")
    return archive


def live_compose(project: str) -> list[str]:
    return ["docker", "compose", "-p", project, "-f", "docker-compose.yml"]


def live_container(project: str, service: str) -> str | None:
    containers = stand.output(["docker", "ps", "-q", "--filter",
                               f"label=com.docker.compose.project={project}", "--filter",
                               f"label=com.docker.compose.service={service}"]).splitlines()
    if len(containers) > 1:
        raise ValueError(f"Expected one {service} container in project {project}.")
    return containers[0] if containers else None


def live_origin(project: str) -> str:
    # Resolve the published port of the selected project's proxy (or direct API).
    for service, port in (("nginx", 80), ("api", 8080)):
        if container := live_container(project, service):
            return "http://" + stand.output(["docker", "port", container, f"{port}/tcp"])
    raise ValueError(f"No running proxy or API in project {project}.")


def prepare_live_buyers(project: str, count: int):
    if count < 1:
        raise ValueError("Buyer count must be positive.")
    compose = live_compose(project)
    buyers, _ = snapshot.fixture_sizes(compose)
    origin = live_origin(project)
    if buyers:
        snapshot.verify_login(origin)
    for index in range(buyers + 1, count + 1):
        snapshot.prepare_buyer(origin, index, snapshot.BUYER_PASSWORD)
    if snapshot.fixture_sizes(compose)[0] < count:
        raise RuntimeError("The live stand does not contain the requested buyer pool.")
    print(f"Project {project}: at least {count} load buyers ready.")


def run_live(project: str, mode: str, profile_path: Path, base_url: str):
    profile_path = profile_path.resolve()
    profile = read_profile(profile_path)
    if profile["errorPercent"]:
        raise ValueError("errorPercent is supported by the web-html scenario.")
    if mode in CATALOG_CART_MODES:
        validate_catalog_cart_profile(profile, mode)

    required = required_buyers(profile, mode)
    args = ["docker", "run", "--rm", "--network", project + "_default",
            "--label", f"com.docker.compose.project={project}",
            "--label", "com.docker.compose.service=k6",
            "--mount", f"type=bind,src={HERE},dst=/tests,readonly",
            "--mount", f"type=bind,src={profile_path},dst=/profile.json,readonly",
            "--env", "PROFILE_FILE=/profile.json", "--env", f"BASE_URL={base_url}"]
    if required:
        buyers, products = snapshot.fixture_sizes(live_compose(project))
        if buyers < required:
            raise ValueError(f"Need {required} load buyers; found {buyers}. "
                             f"Run make prepare-buyers COUNT={required} PROJECT={project}.")
        args += ["--env", f"BUYER_PASSWORD={snapshot.BUYER_PASSWORD}"]
        if mode == "json-api":
            args += ["--env", f"CATALOG_PRODUCTS={products}"]
    if mode in CATALOG_CART_MODES:
        args += ["--env", f"LOAD_WORKLOAD={mode}"]

    output = []
    if live_container(project, "prometheus"):
        args += ["--env", "K6_PROMETHEUS_RW_SERVER_URL=http://prometheus:9090/api/v1/write",
                 "--env", "K6_PROMETHEUS_RW_TREND_AS_NATIVE_HISTOGRAM=true",
                 "--env", "K6_PROMETHEUS_RW_STALE_MARKERS=true"]
        # Fixed operation names avoid a time series for each product or order ID.
        output = ["--out", "experimental-prometheus-rw", "--tag", f"workload={mode}",
                  "--tag", f"run_id={uuid4().hex[:8]}",
                  "--system-tags", "name,method,status,scenario,expected_response,check"]
    stand.command([*args, K6_IMAGE, "run", *output, "/tests/" + MODE_SCRIPTS[mode]])


def main():
    parser = argparse.ArgumentParser(description="Run Marketplace load tests.")
    commands = parser.add_subparsers(dest="command", required=True)
    prepare = commands.add_parser("prepare", help="Create a populated reusable PostgreSQL snapshot.")
    population = prepare.add_mutually_exclusive_group(required=True)
    population.add_argument("--profile", type=Path)
    population.add_argument("--count", type=int)
    prepare.add_argument("--from-snapshot", type=Path)
    prepare.add_argument("--seed-profile", choices=("bulk", "large-catalog"), default="bulk")
    prepare.add_argument("--output", required=True, type=Path, help="Path of the new .dump file.")
    run = commands.add_parser("run", help="Restore a snapshot and run a profile; omit profile for smoke.")
    run.add_argument("--snapshot", required=True, type=Path)
    run.add_argument("--profile", type=Path)
    run.add_argument("--mode", choices=MODE_SCRIPTS, default="web-html", help="Workload (default: web-html).")
    run.add_argument("--topology", choices=stand.TOPOLOGIES, default="direct")
    run.add_argument("--db-cpus", choices=("9", "9,11"), default="9",
                     help="PostgreSQL CPU budget (default: 9)")
    live = commands.add_parser("live", help="Run a JSON workload on an existing Compose project.")
    live.add_argument("--project", required=True)
    live.add_argument("--mode", choices=LIVE_MODES, required=True)
    live.add_argument("--profile", type=Path, default=HERE / "profiles/catalog-cart-stable.json")
    live.add_argument("--base-url", default="http://nginx")
    prepare_live = commands.add_parser("prepare-live", help="Create missing load buyers in an existing project.")
    prepare_live.add_argument("--project", required=True)
    prepare_live.add_argument("--count", type=int, required=True)
    args = parser.parse_args()
    if args.command == "live":
        run_live(args.project, args.mode, args.profile, args.base_url)
        return
    if args.command == "prepare-live":
        prepare_live_buyers(args.project, args.count)
        return
    profile = None
    if args.profile or args.command == "run":
        profile_path = args.profile or (PROXY_SMOKE_PROFILE if args.command == "run"
                                        and args.mode in CATALOG_CART_MODES else SMOKE_PROFILE)
        try:
            profile = read_profile(profile_path)
        except (OSError, ValueError) as error:
            parser.error(f"{profile_path}: {error}")
    if args.command == "prepare":
        buyer_count = args.count if profile is None else max(stage["target"] for stage in profile["stages"])
        if buyer_count < 1:
            parser.error("--count must be positive")
        baseline = snapshot_path(parser, args.from_snapshot) if args.from_snapshot else None
        destination = args.output.resolve()
        if destination.suffix != ".dump" or destination.exists():
            parser.error(f"expected a new .dump file: {destination}")
        with stand.rootful_docker(), stand.project() as (_, compose):
            snapshot.prepare(compose, destination, buyer_count, baseline, seed_profile=args.seed_profile)
    else:
        if profile["errorPercent"] and args.mode != "web-html":
            parser.error("errorPercent is supported by the web-html scenario")
        if (args.mode in CATALOG_CART_MODES) != (args.topology != "direct"):
            parser.error("catalog-read, cart-write and mixed require single or balanced topology; "
                         "the buyer workflows use direct topology")
        if args.db_cpus != "9" and args.topology != "balanced":
            parser.error("The expanded PostgreSQL CPU budget requires balanced topology.")
        if args.mode in CATALOG_CART_MODES:
            validate_catalog_cart_profile(profile, args.mode)
        archive = snapshot_path(parser, args.snapshot)
        artifacts = ARTIFACTS if args.topology == "direct" else stand.ROOT / "artifacts/loadtest"
        artifacts.mkdir(parents=True, exist_ok=True)
        destination = Path(tempfile.mkdtemp(prefix="run.", dir=artifacts))
        (destination / "mode.txt").write_text(args.mode + "\n", encoding="utf-8")
        if args.topology != "direct":
            (destination / "command.txt").write_text(
                shlex.join(["python3", "-B", *sys.argv]) + "\n", encoding="utf-8")
        with stand.rootful_docker(), stand.project(args.topology, db_cpus=args.db_cpus) as (name, compose):
            print(f"Project {name} ({args.mode}); results in {destination}", flush=True)
            run_profile(name, compose, archive, profile, destination, mode=args.mode, topology=args.topology)
    print(f"Results: {destination}")


if __name__ == "__main__":
    try:
        main()
    except ValueError as error:
        raise SystemExit(str(error)) from None
