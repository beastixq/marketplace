"""Generate statistics and figures from benchmark samples."""

import argparse
import csv
import json
import math
import statistics
import sys
from dataclasses import dataclass, field
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np


SCENARIOS = {
    "encode": "Кодирование",
    "decode": "Декодирование",
    "round_trip": "Полный цикл",
}
COLORS = {"encoding/json": "#54677e", "go-json": "#0b7969"}
CASES = [(scenario, library) for scenario in SCENARIOS for library in COLORS] + [("overhead", "noop")]
PHASES = ("warmup", "measurement", "teardown")
PERCENTILES = (50, 75, 90, 95, 99)


@dataclass
class Series:
    scenario: str
    library: str
    data: list[np.ndarray] = field(default_factory=list)
    timeline: list[np.ndarray] = field(default_factory=list)
    phases: list[dict] = field(default_factory=list)
    sorted_delays: np.ndarray = field(init=False)

    def percentile(self, fraction: float) -> int:
        rank = max(1, math.ceil(fraction * len(self.sorted_delays)))
        return int(self.sorted_delays[rank - 1])

    def phase_total(self, phase: str, metric: str) -> int:
        return sum(trial[phase][metric] for trial in self.phases)


def load_trial(path: Path, groups: dict[tuple[str, str], Series]) -> None:
    samples = np.loadtxt(path, delimiter=",", skiprows=1, dtype=np.int64, ndmin=2)
    metadata = path.with_suffix(".jsonl").read_text(encoding="utf-8")
    for line in metadata.splitlines():
        record = json.loads(line)
        group = groups[record["scenario"], record["library"]]
        data = samples[samples[:, 0] == record["case"], 1:]

        group.data.append(data[:, 1].copy())
        count = len(data)
        selected = np.linspace(0, count - 1, min(count, 32), dtype=int)
        plot_samples = data[selected]
        plot_samples[:, 0] += record["started_unix_ns"]
        group.timeline.append(plot_samples)
        group.phases.append(record)


def load_experiment(directory: Path) -> tuple[dict, list[Series]]:
    config = json.loads((directory / "experiment.json").read_text(encoding="utf-8"))
    groups = {(scenario, library): Series(scenario, library) for scenario, library in CASES}
    for path in sorted((directory / "data").glob("trial-*.csv")):
        load_trial(path, groups)

    series = list(groups.values())
    for group in series:
        group.sorted_delays = np.concatenate(group.data)
        group.data.clear()
        group.sorted_delays.sort()
    return config, series


def write_summary(directory: Path, depth: int, series: list[Series]) -> None:
    phase_fields = [f"{phase}_{suffix}" for phase in PHASES for suffix in ("operations", "elapsed_ns")]
    with (directory / "summary.csv").open("w", newline="", encoding="utf-8") as output:
        writer = csv.writer(output)
        writer.writerow(["depth", "scenario", "library", *phase_fields, *(f"p{p}_ns" for p in PERCENTILES)])
        for group in series:
            totals = [group.phase_total(phase, metric) for phase in PHASES
                      for metric in ("operations", "elapsed_ns")]
            input_depth = 0 if group.scenario == "overhead" else depth
            writer.writerow([input_depth, group.scenario, group.library, *totals,
                             *(group.percentile(p / 100) for p in PERCENTILES)])


def write_comparison(directory: Path, series: list[Series]) -> None:
    figure, axis = plt.subplots(figsize=(8, 3.8))
    rows = np.arange(len(SCENARIOS))
    for offset, (library, color) in zip((-0.16, 0.16), COLORS.items()):
        means = [group.sorted_delays.mean() / 1e3 for group in series if group.library == library]
        bars = axis.barh(rows + offset, means, height=0.27, color=color, label=library)
        labels = [f"{value:.2f}".replace(".", ",") for value in means]
        axis.bar_label(bars, labels=labels, padding=5)

    axis.set_yticks(rows, SCENARIOS.values())
    axis.invert_yaxis()
    axis.set_xlabel("Задержка одного вызова, мкс")
    axis.grid(axis="x", alpha=0.18)
    axis.set_axisbelow(True)
    axis.spines[["top", "right", "left"]].set_visible(False)
    axis.tick_params(axis="y", length=0, pad=7)
    axis.margins(x=0.15)
    axis.legend(loc="lower left", bbox_to_anchor=(0, 1.01), frameon=False, ncol=2)
    figure.suptitle("Средняя задержка JSON-операций", fontsize=14, fontweight="bold")
    figure.tight_layout(rect=(0, 0, 1, 0.93))
    figure.savefig(directory / "comparison.png", dpi=150)
    plt.close(figure)


def new_figure(title: str, x_label: str, y_label: str):
    figure, axes = plt.subplots(3, figsize=(8, 7.6), sharex=True)
    figure.suptitle(title, fontsize=14, fontweight="bold", y=0.98)
    figure.supxlabel(x_label, y=0.02)
    figure.supylabel(y_label, x=0.02)
    for axis, label in zip(axes, SCENARIOS.values()):
        axis.set_title(label, loc="left", fontsize=10, fontweight="bold")
        axis.grid(alpha=0.18)
        axis.spines[["right", "top"]].set_visible(False)
    return figure, axes


def save_figure(figure, axes, path: Path) -> None:
    handles, labels = axes[0].get_legend_handles_labels()
    figure.legend(handles, labels, loc="upper center", bbox_to_anchor=(0.5, 0.95),
                  ncol=2, frameon=False)
    figure.tight_layout(rect=(0.04, 0.035, 1, 0.91))
    figure.savefig(path, dpi=150)
    plt.close(figure)


def write_timeline(directory: Path, series: list[Series]) -> None:
    first = min(record["started_unix_ns"] for group in series for record in group.phases)
    figure, axes = new_figure("Задержка во времени", "Время от начала измерений, с", "Задержка, мкс")
    for i, axis in enumerate(axes):
        groups = series[i * 2:i * 2 + 2]
        for group in groups:
            points = np.concatenate(group.timeline)
            axis.scatter((points[:, 0] - first) / 1e9, points[:, 1] / 1e3,
                         color=COLORS[group.library], label=group.library, s=6, alpha=0.35)
        axis.set_yscale("log")
    save_figure(figure, axes, directory / "timeline.png")


def write_percentiles(directory: Path, series: list[Series]) -> None:
    figure, axes = new_figure("Перцентили задержек", "Перцентиль", "Задержка, мкс")
    percentiles = np.linspace(1, 99, 197)
    ranks = np.array(PERCENTILES)
    for i, axis in enumerate(axes):
        groups = series[i * 2:i * 2 + 2]
        for group in groups:
            values = [group.percentile(p / 100) / 1e3 for p in percentiles]
            axis.plot(percentiles, values, label=group.library, color=COLORS[group.library])
            axis.scatter(ranks, [group.percentile(p / 100) / 1e3 for p in ranks],
                         color=COLORS[group.library], s=16)
    axes[-1].set_xticks([1, 25, 50, 75, 90, 99])
    save_figure(figure, axes, directory / "percentiles.png")


def write_histograms(directory: Path, series: list[Series]) -> None:
    figure, axes = new_figure("Распределение задержек", "Задержка, мкс", "Число операций")
    for i, axis in enumerate(axes):
        groups = series[i * 2:i * 2 + 2]
        first = min(group.sorted_delays[0] for group in groups)
        last = max(group.sorted_delays[-1] for group in groups)
        edges = np.geomspace(max(1, first) / 1e3, max(2, last + 1) / 1e3, num=61)
        if first == 0:
            edges[0] = 0
        for group in groups:
            frequencies, _ = np.histogram(group.sorted_delays / 1e3, bins=edges)
            axis.stairs(frequencies, edges, label=group.library, color=COLORS[group.library])
        axis.set_yscale("log")
        axis.set_xscale("symlog", linthresh=0.001)
    save_figure(figure, axes, directory / "histograms.png")


def write_report(directory: Path, config: dict, depth: int, series: list[Series]) -> None:
    timer = series[-1]
    cost = statistics.median(record["measurement"]["elapsed_ns"] / record["measurement"]["operations"]
                             for record in timer.phases)
    lines = [
        "# Микробенчмарк JSON-кодеков в Go",
        "",
        f"`encoding/json` и `go-json` {config['go_json_version']} измерены "
        f"на данных товара. Глубина JSON — {depth}. Все прогоны выполнены на CPU {config['cpu']}. "
        f"Число прогонов — {len(timer.phases)}, полное время сбора данных — "
        f"{config['elapsed_ns'] / 1e9:.1f} с.",
        "",
        "![Сравнение средних задержек](comparison.png)",
        "",
        "На графике показано среднее арифметическое задержек отдельных вызовов после разогрева.",
        "",
        "## Перцентили и число вызовов",
        "",
        "В таблице задержки указаны в нс. Перцентили рассчитаны по отдельным вызовам.",
        "",
        "| Сценарий | Библиотека | Разогрев, вызовы | Замер, вызовы | Завершение, вызовы | "
        "p50 | p75 | p90 | p95 | p99 |",
        "|---|---|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for group in series[:-1]:
        counts = [str(group.phase_total(phase, "operations")) for phase in PHASES]
        percentiles = [str(group.percentile(p / 100)) for p in PERCENTILES]
        columns = [SCENARIOS[group.scenario], f"`{group.library}`", *counts, *percentiles]
        lines.append("| " + " | ".join(columns) + " |")

    lines.extend(("", "| Сценарий | Отношение p50 `encoding/json` к p50 `go-json` |",
                  "|---|---:|"))
    for i, label in enumerate(SCENARIOS.values()):
        baseline, alternative = series[2 * i:2 * i + 2]
        ratio = baseline.percentile(0.5) / alternative.percentile(0.5)
        lines.append(f"| {label} | {ratio:.2f}× |")

    lines.extend((
        "",
        "## Накладные расходы",
        "",
        f"Пустая операция дала p50 {timer.percentile(0.5)} нс и p99 {timer.percentile(0.99)} нс. "
        f"Медиана среднего времени итерации пустого цикла по прогонам — {cost:.1f} нс. "
        "Вторая величина включает оба чтения часов и сохранение отметок в памяти. "
        "В таблице приведены сырые задержки вместе с накладными расходами. "
        "Измеренная задержка пустой операции превышает ориентир 4–5 нс.",
        "",
        "## Задержка во времени",
        "",
        "![Задержка во времени](timeline.png)",
        "",
        "Для читаемости показано до 32 точек каждой комбинации на прогон.",
        "",
        "## Перцентили задержек",
        "",
        "![Перцентили задержек](percentiles.png)",
        "",
        "## Гистограммы задержек",
        "",
        "![Гистограммы задержек](histograms.png)",
        "",
        "Перцентили и гистограммы рассчитаны по всем замерам.",
        "",
        "## Данные",
        "",
        "- [Сводка с длительностью фаз](summary.csv), [время и образы прогонов](data/trials.csv), "
        "[параметры эксперимента](experiment.json).",
        "- Сырые задержки и счётчики фаз в `data/trial-*.csv` и `data/trial-*.jsonl`.",
        "",
    ))
    (directory / "report.md").write_text("\n".join(lines), encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    directory = parser.parse_args().directory
    config, series = load_experiment(directory)
    depth = config.get("depth", 1)
    write_summary(directory, depth, series)
    write_comparison(directory, series[:-1])
    write_timeline(directory, series[:-1])
    write_percentiles(directory, series[:-1])
    write_histograms(directory, series[:-1])
    write_report(directory, config, depth, series)
    print(f"Report: {directory / 'report.md'}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (KeyError, OSError, ValueError) as error:
        sys.exit(str(error))
