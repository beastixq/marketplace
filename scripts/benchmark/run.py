"""Build the Docker image and run the microbenchmark in isolated containers."""

import argparse
import csv
import json
import subprocess
import sys
import time
import uuid
from contextlib import contextmanager
from datetime import datetime, timezone
from pathlib import Path


SCRIPT = Path(__file__).resolve()
ROOT = SCRIPT.parents[2]


def positive_int(value: str) -> int:
    number = int(value)
    if number <= 0:
        raise argparse.ArgumentTypeError("expected a positive number")
    return number


def options() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cpu", type=int, default=15, help="logical CPU for all trials")
    parser.add_argument("--depth", type=int, choices=(1, 10, 100), default=1)
    parser.add_argument("--trials", type=positive_int, default=100)
    parser.add_argument("--warmup", type=positive_int, help="warmup operations per case")
    parser.add_argument("--bench", type=positive_int, help="measured operations per case")
    parser.add_argument("--output", type=Path)
    return parser.parse_args()


def docker(*args: str) -> str:
    return subprocess.run(
        ("docker", *args), cwd=ROOT, stdout=subprocess.PIPE, text=True, check=True
    ).stdout.strip()


def measurement_args(args: argparse.Namespace) -> list[str]:
    command = ["-depth", str(args.depth)]
    if args.warmup is not None:
        command.extend(("-warmup", str(args.warmup)))
    if args.bench is not None:
        command.extend(("-bench", str(args.bench)))
    return command


def cleanup(*args: str) -> None:
    process = subprocess.run(("docker", *args), text=True, capture_output=True)
    if process.returncode and "No such container" not in process.stderr:
        print(process.stderr.strip(), file=sys.stderr)


@contextmanager
def benchmark_image(tag: str):
    dockerfile = SCRIPT.with_name("Dockerfile")
    docker("build", "--quiet", "-f", str(dockerfile), "-t", tag, str(ROOT))
    try:
        yield
    finally:
        cleanup("image", "rm", tag)


@contextmanager
def trial_images(base_tag: str):
    template = docker("create", "--network", "none", base_tag)
    try:
        yield template
    finally:
        cleanup("container", "rm", template)


def run_trial(args: argparse.Namespace, data: Path, trial: int, template: str,
              image_tag: str, container_name: str) -> tuple[str, int]:
    image_id = docker("commit", "--change", f'LABEL marketplace.benchmark.trial="{trial}"',
                      template, image_tag)
    try:
        command = [
            "docker", "run", "--rm", "--name", container_name, "--network", "none",
            "--entrypoint", "/bin/taskset", image_tag, "-c", str(args.cpu), "/benchmark",
            *measurement_args(args),
        ]
        if trial % 2 == 0:
            command.append("-reverse")

        raw = data / f"trial-{trial:03d}.csv"
        phases = raw.with_suffix(".jsonl")
        started = time.monotonic_ns()
        try:
            with raw.open("w", encoding="utf-8") as samples, phases.open("w", encoding="utf-8") as log:
                subprocess.run(command, stdout=samples, stderr=log, check=True, timeout=120)
        except (subprocess.SubprocessError, KeyboardInterrupt):
            cleanup("container", "rm", "--force", container_name)
            raise
        return image_id, time.monotonic_ns() - started
    finally:
        cleanup("image", "rm", image_tag)


def record_trials(args: argparse.Namespace, data: Path, token: str, template: str) -> None:
    started = time.monotonic()
    with (data / "trials.csv").open("w", newline="", encoding="utf-8") as journal:
        writer = csv.writer(journal)
        writer.writerow(("trial", "image_id", "container_elapsed_ns", "elapsed_ns"))
        for trial in range(1, args.trials + 1):
            trial_started = time.monotonic_ns()
            name = f"marketplace-benchmark-{token}-{trial:03d}"
            tag = f"marketplace-benchmark:{token}-{trial:03d}"
            image_id, elapsed = run_trial(args, data, trial, template, tag, name)
            writer.writerow((trial, image_id, elapsed, time.monotonic_ns() - trial_started))
            journal.flush()
            if trial == 5 or trial % 10 == 0 or trial == args.trials:
                seconds = time.monotonic() - started
                estimate = seconds * args.trials / trial
                print(f"{trial}/{args.trials} trials, {seconds:.1f} s elapsed, "
                      f"{estimate:.1f} s estimated for all trials", flush=True)


def main() -> int:
    args = options()
    token = uuid.uuid4().hex[:10]
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    output = args.output or ROOT / "artifacts" / "benchmark" / f"depth-{args.depth}-{stamp}-{token}"
    output = output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    data = output / "data"
    data.mkdir()
    print(f"Results: {output}", flush=True)

    started = time.monotonic_ns()
    base_tag = f"marketplace-benchmark:{token}-base"
    with benchmark_image(base_tag):
        parameters = json.loads(docker(
            "run", "--rm", "--network", "none", base_tag, "-verify", *measurement_args(args)
        ))
        config = {"trials": args.trials, "cpu": args.cpu, "depth": args.depth, **parameters}
        manifest = output / "experiment.json"
        manifest.write_text(json.dumps(config, indent=2) + "\n", encoding="utf-8")
        with trial_images(base_tag) as template:
            record_trials(args, data, token, template)

    config["elapsed_ns"] = time.monotonic_ns() - started
    manifest.write_text(json.dumps(config, indent=2) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, subprocess.SubprocessError) as error:
        sys.exit(str(error))
