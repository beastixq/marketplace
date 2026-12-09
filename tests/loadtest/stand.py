from contextlib import contextmanager
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from urllib.error import URLError
from urllib.request import urlopen
from uuid import uuid4


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
DOCKER = ["sudo", "-n", "docker", "--host", "unix:///run/docker.sock"]
DAEMON_FORMAT = "{{.DockerRootDir}} {{json .SecurityOptions}}"


def command(args, **kwargs):
    return subprocess.run(args, cwd=ROOT, check=True, **kwargs)


def output(args, **kwargs) -> str:
    return command(args, stdout=subprocess.PIPE, text=True, **kwargs).stdout.strip()


def poll(check, timeout: float, description: str):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        try:
            if result := check():
                return result
        except (URLError, ConnectionError, TimeoutError) as error:
            last_error = error
        time.sleep(1)
    raise RuntimeError(f"Timed out waiting for {description}") from last_error


@contextmanager
def rootful_docker():
    default = output(["docker", "info", "--format", DAEMON_FORMAT])
    if "name=rootless" not in default:
        raise RuntimeError("Expected regular Docker to point to the user's rootless daemon.")
    command(["sudo", "-v"])
    to_stop = [
        unit for unit in ("docker.service", "docker.socket")
        if subprocess.run(["systemctl", "is-active", "--quiet", unit]).returncode != 0
    ]
    try:
        command(["sudo", "-n", "systemctl", "start", "docker.service"])
        if "name=rootless" in output([*DOCKER, "info", "--format", DAEMON_FORMAT]):
            raise RuntimeError("The system Docker socket points to a rootless daemon.")
        yield
    finally:
        original_error = sys.exc_info()[0] is not None
        try:
            if to_stop:
                command(["sudo", "-n", "systemctl", "stop", *to_stop])
            if output(["docker", "info", "--format", DAEMON_FORMAT]) != default:
                raise RuntimeError("The default Docker daemon changed during the run.")
        except (OSError, subprocess.CalledProcessError, RuntimeError) as error:
            print(f"Docker service cleanup: {error}", file=sys.stderr)
            if not original_error:
                raise


@contextmanager
def project():
    name = "marketplace-lab4-" + uuid4().hex[:12]
    image = "marketplace-api:" + name
    with tempfile.TemporaryDirectory(prefix="marketplace-lab4-") as temp:
        env_path = Path(temp) / "compose.env"
        env_path.write_text(
            f"API_CONTAINER_NAME={name}-api\nDB_CONTAINER_NAME={name}-db\n"
            f"CACHE_CONTAINER_NAME={name}-cache\nAPI_IMAGE={image}\n"
            "DB_PORT=0\nUI_PORT=0\nCACHE_PORT=0\nPROMETHEUS_PORT=0\n"
            f"TEST_COMMIT_SHA={output(['git', 'rev-parse', 'HEAD'])}\n",
            encoding="utf-8",
        )
        compose = [*DOCKER, "compose", "--env-file", str(env_path), "-p", name,
                   "-f", "docker-compose.yml", "-f", "docker-compose.metrics.yml",
                   "-f", "tests/loadtest/compose.yml"]
        built = False
        try:
            command([*compose, "build", "api"])
            built = True
            yield name, compose
        finally:
            original_error = sys.exc_info()[0] is not None
            cleanup = [
                [*compose, "down", "--volumes", "--remove-orphans"],
                *([[*DOCKER, "image", "rm", image]] if built else []),
            ]
            failures = [args for args in cleanup if subprocess.run(args, cwd=ROOT).returncode]
            if failures:
                print(f"Incomplete cleanup for project {name}", file=sys.stderr)
                if not original_error:
                    raise RuntimeError(f"Project {name} cleanup failed.")


def port_url(compose, service: str, port: int) -> str:
    return "http://" + output([*compose, "port", service, str(port)])


def http_get(url: str) -> bytes:
    with urlopen(url, timeout=5) as response:
        return response.read()


def start_api(compose, *other_services) -> str:
    command([*compose, "up", "-d", "--no-deps", "--no-build", "api", *other_services])
    url = port_url(compose, "api", 8080)
    poll(lambda: http_get(url + "/login"), 20, "the buyer login page")
    return url
