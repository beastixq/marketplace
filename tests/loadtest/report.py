import argparse
from collections import Counter, defaultdict
from datetime import datetime
import gzip
import json
import math
from pathlib import Path
import re
import statistics

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np

COMPONENTS = {
    "api": ("Приложение", "#176a9e"), "db": ("PostgreSQL", "#ca6728"),
    "cache": ("Redis", "#25805c"), "k6": ("k6", "#8055a6"),
    "cadvisor": ("cAdvisor", "#777777"), "prometheus": ("Prometheus", "#b89510"),
    "api-read-1": ("Reader 1", "#2f90a1"), "api-read-2": ("Reader 2", "#0e676b"),
    "nginx": ("NGINX", "#6055a0"), "pgadmin": ("pgAdmin", "#999999"),
}
METRICS = {"http_reqs", "http_req_duration", "http_req_failed",
           "buyer_journeys_completed", "buyer_journey_failed", "vus",
           "buyer_operations", "buyer_error_operations", "buyer_error_operations_rejected",
           "load_iterations_completed", "load_iteration_failed"}
PERCENTILES = (50, 75, 90, 95, 99)
RESOURCE_METRICS = {
    "cpu_pct": ("container_cpu_usage_seconds_total", None, 100, True),
    "ram_mib": ("container_memory_usage_bytes", None, 1 / 2**20, False),
    "read_mib_s": ("container_blkio_device_usage_total", "Read", 1 / 2**20, True),
    "write_mib_s": ("container_blkio_device_usage_total", "Write", 1 / 2**20, True),
}
plt.rcParams.update({"font.family": "DejaVu Sans", "font.size": 10,
                     "axes.spines.top": False, "axes.spines.right": False,
                     "axes.grid": True, "grid.alpha": .18, "figure.dpi": 150})


def ts(iso):
    return datetime.fromisoformat(iso).timestamp()


def distribution(values):
    if not values:
        return {name: None for name in ("min", "mean", "max", *(f"p{p}" for p in PERCENTILES))}
    ordered = sorted(values)
    return {"min": ordered[0], "mean": statistics.mean(ordered), "max": ordered[-1],
            **{f"p{p}": ordered[math.ceil(len(ordered) * p / 100) - 1] for p in PERCENTILES}}


def read_run(directory):
    phases = json.loads((directory / "phases.json").read_text())["phases"]
    origin = ts(phases[0]["start"])
    for phase in phases:
        for key in ("start", "end"):
            phase[key] = ts(phase[key]) - origin
    metrics = defaultdict(list)
    statuses = []
    operations = defaultdict(lambda: (defaultdict(list), []))
    collect_operations = (directory / "topology.txt").exists()
    duration = phases[-1]["end"]
    with gzip.open(directory / "http.json.gz", "rt") as file:
        for line in file:
            entry = json.loads(line)
            if entry["type"] != "Point" or entry["metric"] not in METRICS:
                continue
            name, data = entry["metric"], entry["data"]
            elapsed = ts(data["time"]) - origin
            if 0 <= elapsed < duration:
                metrics[name].append((elapsed, data["value"]))
                if name == "http_reqs":
                    statuses.append((elapsed, data["tags"]["status"]))
                if collect_operations and name in ("http_req_duration", "http_reqs", "http_req_failed"):
                    operation = data["tags"].get("name", "unknown")
                    grouped_metrics, grouped_statuses = operations[operation]
                    grouped_metrics[name].append((elapsed, data["value"]))
                    if name == "http_reqs":
                        grouped_statuses.append((elapsed, data["tags"]["status"]))
    return phases, origin, metrics, statuses, operations


def stats(metrics, statuses, begin, end):
    def vals(name):
        return [v for t, v in metrics[name] if begin <= t < end]
    requests_by_second = [0] * math.ceil(end - begin)
    for t, value in metrics["http_reqs"]:
        if begin <= t < end:
            requests_by_second[int(t - begin)] += value
    requests = sum(requests_by_second)
    success = sum(vals("buyer_journeys_completed")) + sum(vals("load_iterations_completed"))
    failed = sum(vals("buyer_journey_failed")) + sum(vals("load_iteration_failed"))
    latencies = distribution(vals("http_req_duration"))
    operations = sum(vals("buyer_operations"))
    error_attempts = sum(vals("buyer_error_operations"))
    rejected = sum(vals("buyer_error_operations_rejected"))
    status_counts = Counter(status for t, status in statuses if begin <= t < end)
    http_failed = sum(vals("http_req_failed"))
    http_5xx = sum(count for status, count in status_counts.items() if status.startswith("5"))
    result = {
        "start_s": begin, "end_s": end, "requests": requests,
        "rps": requests / (end - begin),
        "success": success, "failed": failed,
        "goodput": success / (end - begin),
        "http_failed": http_failed,
        "http_failed_percent": 100 * http_failed / requests if requests else None,
        "http_statuses": dict(status_counts),
        "http_5xx": http_5xx,
        "http_5xx_percent": 100 * http_5xx / requests if requests else None,
        "latency_ms": latencies, "rps_per_second": distribution(requests_by_second),
        **{f"p{p}_ms": latencies[f"p{p}"] for p in PERCENTILES},
        "operations": operations, "error_attempts": error_attempts, "expected_rejections": rejected,
        "error_percent": 100 * error_attempts / operations if operations else None,
        "vu_min": min(vals("vus"), default=None), "vu_max": max(vals("vus"), default=None),
    }
    return result


# The timestamps come from docker compose logs --timestamps, not NGINX's
# second-resolution local time. A retry has multiple upstream addresses.
NGINX_REQUEST = re.compile(
    r'^(\S+) .*? "\s*(\S+) (/api/v2/[^"]*)" (\d+) upstream=(.*?) upstream_status='
)


def routing_stats(directory, origin, begin, end):
    upstreams = json.loads((directory / "upstreams.json").read_text())
    reads, writes, read_attempts, write_attempts = (Counter() for _ in range(4))
    retries = 0
    with (directory / "nginx.log").open() as file:
        for line in file:
            match = NGINX_REQUEST.match(line)
            if not match:
                continue
            timestamp, method, path, _, addresses = match.groups()
            if not begin <= ts(timestamp) - origin < end:
                continue
            targets = [upstreams.get(address.strip(), "unknown")
                       for address in addresses.split(",") if address.strip() not in ("", "-")]
            is_read = method == "GET"
            final = reads if is_read else writes
            attempts = read_attempts if is_read else write_attempts
            final[targets[-1] if targets else "unrouted"] += 1
            attempts.update(targets)
            retries += len(targets) > 1
    return {"reads": dict(reads), "writes": dict(writes),
            "read_attempts": dict(read_attempts), "write_attempts": dict(write_attempts),
            "read_share_percent": {name: 100 * count / sum(reads.values()) for name, count in reads.items()},
            "write_share_percent": {name: 100 * count / sum(writes.values()) for name, count in writes.items()},
            "retried_requests": retries}


def resources(directory, origin, duration):
    edges = np.arange(0, duration + .01, 10)
    points = defaultdict(dict)
    for series in json.loads((directory / "prometheus.json").read_text())["data"]["result"]:
        tags = series["metric"]
        for key, (metric, operation, scale, counter) in RESOURCE_METRICS.items():
            if tags["__name__"] != metric or tags.get("operation") != operation:
                continue
            if key == "cpu_pct" and tags.get("cpu", "total") != "total":
                continue
            t, v = map(np.array, zip(*[(t - origin, float(v)) for t,v in series["values"]]))
            if counter:
                samples = np.interp(edges, t, v, left=np.nan, right=np.nan)
                rate = np.diff(samples) / np.diff(edges) * scale
                rate[rate < 0] = np.nan
                t, v = (edges[:-1] + edges[1:]) / 2, rate
            else:
                v = v * scale
            component = tags["container_label_com_docker_compose_service"]
            if key in ("read_mib_s", "write_mib_s") and component in points[key]:
                # Each block device exposes its own cumulative counter.
                _, previous = points[key][component]
                v = previous + v
            points[key][component] = (t, v)
    return points


def resource_stats(points, begin, end):
    result = defaultdict(dict)
    for resource, components in points.items():
        for component, (t, v) in components.items():
            sample = v[(t >= begin) & (t < end) & np.isfinite(v)]
            result[component][resource] = dict(
                min=float(np.min(sample)), max=float(np.max(sample)), mean=float(np.mean(sample)),
                samples=len(sample),
            ) if len(sample) else None
    return result


def recovery(phases, metrics, windows):
    before, ramp, after = phases[0], phases[-2], phases[-1]
    normal_target = before["target"]
    baseline = statistics.median(w["rps"] for w in windows
                                 if before["start"] + 20 <= w["start_s"] < before["end"])
    threshold = baseline * .9
    actual = sorted((t, v) for t,v in metrics["vus"] if ramp["start"] <= t < after["end"])
    high_times = [t for t, v in actual if v > normal_target]
    last_high = max(high_times, default=ramp["start"])
    normal_time = next((t for t,v in actual if t > last_high and v == normal_target), None)
    if normal_time is None:
        return {"baseline_rps_median": baseline, "rps_threshold": threshold, "recovered": False}
    eligible = [w for w in windows if w["start_s"] >= max(normal_time, after["start"])]
    count = 0
    result = {"baseline_rps_median": baseline, "rps_threshold": threshold,
              "ramp_start_s": ramp["start"], "planned_normal_s": after["start"],
              "actual_normal_s": normal_time, "recovered": False}
    for w in eligible:
        qualifies = (w["p95_ms"] is not None and w["p95_ms"] <= 500
                     and w["rps"] >= threshold and w["http_failed"] == 0)
        count = count + 1 if qualifies else 0
        if count == 3:
            start = w["end_s"] - 30
            result.update(recovered=True, recovery_start_s=start, confirmation_s=w["end_s"],
                          seconds_after_planned_normal=start - after["start"],
                          seconds_after_actual_normal=start - normal_time,
                          confirmation_after_planned_normal=w["end_s"] - after["start"])
            break
    return result


def decorate(ax, phases, duration, recovered=None):
    for phase in phases:
        if phase["name"] == "warmup" or phase["name"].startswith("ramp_"):
            ax.axvspan(phase["start"], phase["end"], color="#a8a8a8", alpha=.20)
        elif phase["name"] == "hold_overload":
            ax.axvspan(phase["start"], phase["end"], color="#ca6728", alpha=.06)
    if recovered and recovered["recovered"]:
        ax.axvline(recovered["recovery_start_s"], color="#25805c", ls=":", lw=1.5)
    ax.set_xlim(0, duration)
    ax.set_ylim(bottom=0)


def save(figure, output, name):
    for extension in ("png", "pdf"):
        figure.savefig(output / f"{name}.{extension}", bbox_inches="tight")
    plt.close(figure)


def plot_activity(label, phases, metrics, windows, recovered, error_percent, output):
    duration = phases[-1]["end"]
    has_operations = bool(metrics["buyer_operations"])
    rows = 6 if has_operations else 5
    figure, axes = plt.subplots(rows, 1, figsize=(12, 2.2 * rows),
                                sharex=True, constrained_layout=True)
    figure.suptitle(label, fontsize=17, weight="bold")
    t, vus = zip(*sorted(metrics["vus"]))
    axes[0].step(t, vus, where="post", color="#176a9e")
    axes[0].set_ylabel("VU")
    x = [(w["start_s"] + w["end_s"]) / 2 for w in windows]
    for ax, key, title, color in [
        (axes[1], "rps", "RPS", "#176a9e"),
        (axes[2], "p95_ms", "p95, мс", "#ca6728"),
        (axes[3], "goodput", "Успешных\nсценариев/с", "#176a9e"),
    ]:
        ax.plot(x, [w[key] for w in windows], marker="o", ms=3, color=color)
        ax.set_ylabel(title)
    axes[2].axhline(500, color="#b23a3a", ls="--", label="500 мс")
    axes[2].legend(loc="upper left")
    axes[4].plot(x, [w["failed"] for w in windows], color="#ca6728", label="Неуспешные сценарии")
    axes[4].plot(x, [w["http_failed"] for w in windows], color="#176a9e", ls="--", label="Неуспешные HTTP-запросы")
    axes[4].set_ylabel("Ошибок за окно")
    axes[4].legend(loc="upper left")
    if has_operations:
        axes[5].plot(x, [w["error_percent"] for w in windows], color="#8055a6",
                     marker="o", ms=3, label="Фактическая доля")
        axes[5].axhline(error_percent, color="#555555", ls="--", label="Заданная доля")
        axes[5].set_ylabel("Ошибочных\nопераций, %")
        axes[5].set_ylim(0, max(25, error_percent + 5))
        axes[5].legend(loc="upper left")
    for ax in axes:
        decorate(ax, phases, duration, recovered)
    axes[-1].set_xlabel("Время от начала, с")
    save(figure, output, "performance")


def plot_resources(label, phases, points, recovered, output):
    duration = phases[-1]["end"]
    figure, axes = plt.subplots(4, 1, figsize=(12, 9), sharex=True, constrained_layout=True)
    figure.suptitle(label + " — ресурсы", fontsize=17, weight="bold")
    for ax, key, title in zip(axes, RESOURCE_METRICS,
                             ("CPU, % ядра", "RAM, МиБ", "Чтение, МиБ/с", "Запись, МиБ/с")):
        for component, (t, v) in points[key].items():
            name, color = COMPONENTS.get(component, (component, "#555555"))
            ax.plot(t, v, color=color, label=name, lw=1.5)
        ax.set_ylabel(title)
        decorate(ax, phases, duration, recovered)
    cpu_values = [float(value) for _, values in points["cpu_pct"].values()
                  for value in values if np.isfinite(value)]
    axes[0].set_ylim(0, max(100, 100 * math.ceil(max(cpu_values, default=0) / 100)))
    axes[0].legend(loc="upper left", ncol=3, fontsize=8)
    axes[-1].set_xlabel("Время от начала, с")
    save(figure, output, "resources")


def plot_latency(phases, metrics, output):
    series = []
    for phase in phases:
        values = [v for t, v in metrics["http_req_duration"]
                  if phase["start"] <= t < phase["end"]]
        if values:
            series.append((phase, np.array(sorted(values))))
    if not series:
        raise ValueError("No HTTP latency samples in the selected stages")
    lower = max(.001, min(values[0] for _, values in series))
    upper = max(lower * 1.01, max(values[-1] for _, values in series))
    bins = np.geomspace(lower, upper, 65)
    figure, axes = plt.subplots(1, 2, figsize=(13, 5), constrained_layout=True)
    figure.suptitle("Распределение задержек HTTP-ответов", fontsize=16, weight="bold")
    for phase, values in series:
        label = f'{phase["name"]} ({phase["target"]} VU)'
        values = np.maximum(values, lower)
        axes[0].hist(values, bins=bins, weights=np.full(len(values), 100 / len(values)),
                     histtype="step", lw=1.8, label=label)
        axes[1].plot(values, np.arange(1, len(values) + 1) * 100 / len(values),
                     lw=1.5, label=label)
    for ax in axes:
        ax.set_xscale("log")
        ax.set_xlabel("Задержка, мс")
        ax.legend(fontsize=8, loc="best")
        ax.set_ylim(bottom=0)
    axes[0].set(title="Гистограмма", ylabel="Доля HTTP-ответов в интервале, %")
    axes[1].set(title="Накопленное распределение", ylabel="Доля HTTP-ответов, %", ylim=(0, 101))
    axes[1].axhline(95, color="#777777", ls=":", lw=1)
    axes[1].axvline(500, color="#b23a3a", ls="--", lw=1)
    save(figure, output, "latency-distribution")


def plot_capacity(holds, stages, output):
    figure, axes = plt.subplots(2, 2, figsize=(12, 7), constrained_layout=True)
    vus = [phase["target"] for phase in holds]
    values = list(stages.values())
    figure.suptitle("Калибровка нагрузки", fontsize=16, weight="bold")
    panels = [("rps", "RPS"), ("p95_ms", "p95, мс"),
              ("goodput", "Успешных сценариев/с"), ("failed", "Неуспешных сценариев")]
    for ax, (key, caption) in zip(axes.flat, panels):
        ax.plot(vus, [value[key] for value in values], "o-", color="#176a9e", lw=1.8)
        ax.set(xlabel="VU", ylabel=caption, xticks=vus)
        ax.set_ylim(bottom=0)
        if key == "p95_ms":
            ax.axhline(500, color="#b23a3a", ls="--", label="500 мс")
            ax.legend()
    save(figure, output, "capacity")


def main(directory, output):
    phases, origin, metrics, statuses, operations = read_run(directory)
    duration = phases[-1]["end"]
    profile = json.loads((directory / "profile.json").read_text())
    holds = [p for p in phases if p["name"].startswith("hold_")] or phases
    kind = ("stress" if any(p["name"] == "hold_overload" for p in holds)
            else "calibration" if len(holds) > 1 else "stable")
    size = 60 if kind == "stable" and duration >= 60 else 10
    windows = [stats(metrics, statuses, t, min(t + size, duration))
               for t in range(0, int(duration), size)]
    points = resources(directory, origin, duration)
    stages = {p["name"]: stats(metrics, statuses, p["start"], p["end"]) for p in holds}
    result = {"run": directory.name, "profile": profile,
              "mode": (directory / "mode.txt").read_text().strip(),
              "snapshot_sha256": (directory / "snapshot.sha256").read_text().strip(),
              "stages": stages, "windows": windows,
              "total": stats(metrics, statuses, 0, duration),
              "resources": resource_stats(points, 0, duration),
              "resources_by_stage": {
                  p["name"]: resource_stats(points, p["start"], p["end"])
                  for p in holds
              }}
    if (directory / "topology.txt").exists():
        result["topology"] = (directory / "topology.txt").read_text().strip()
        result["http_by_operation"] = {
            p["name"]: {name: stats(data[0], data[1], p["start"], p["end"])
                        for name, data in operations.items()}
            for p in holds
        }
        result["routing_by_stage"] = {
            p["name"]: routing_stats(directory, origin, p["start"], p["end"]) for p in holds
        }
    recovered = None
    if kind == "stress":
        recovered = recovery(phases, metrics, windows)
        result["recovery"] = recovered
    output.mkdir(parents=True, exist_ok=True)
    (output / "summary.json").write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n")
    normal_target = phases[0]["target"]
    maximum_target = max(p["target"] for p in phases)
    if kind == "stress":
        title = f"Стресс-тест и восстановление: {normal_target} → {maximum_target} → {normal_target} VU"
    elif kind == "calibration":
        title = f"Ступенчатая калибровка: {normal_target} → {maximum_target} VU"
        plot_capacity(holds, stages, output)
    else:
        title = (f"Стабильная нагрузка: {normal_target} VU, {duration / 60:g} минут, "
                 f"{profile.get('errorPercent', 0)}% ошибочных операций")
    plot_activity(title, phases, metrics, windows, recovered, profile.get("errorPercent", 0), output)
    plot_resources(title, phases, points, recovered, output)
    plot_latency(holds, metrics, output)
    print(json.dumps({"stages": stages, "recovery": recovered}, ensure_ascii=False))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Build plots and statistics from a completed load test.")
    parser.add_argument("run_directory", type=Path)
    parser.add_argument("--output", type=Path, help="Output directory (default: report inside the run directory)")
    args = parser.parse_args()
    main(args.run_directory, args.output or args.run_directory / "report")
