"""Host-side Telegram QA controller. The MCP wrapper owns its environment."""

from contextlib import contextmanager
from datetime import datetime, timezone
import fcntl
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import signal
import socket
import stat
import subprocess
import sys
import tempfile
import threading
import time


SHA = re.compile(r"[a-f0-9]{40}")
HEX = re.compile(r"[a-f0-9]{64}")
RUN_ID = re.compile(r"[a-f0-9]{32}")
NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]*")
VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+(?:[+-][A-Za-z0-9.-]+)?")
TARGET_VERSION = "0.109.0"
TOKEN = re.compile(r"(?<![0-9])[0-9]+:[A-Za-z0-9_-]{30,}")
LOG_STAMP = re.compile(r"(?m)^[0-9]{4}[-/][0-9]{2}[-/][0-9]{2}[T ][0-9:.+-]+(?:Z| ?UTC)? +")
LOOPBACK = "127.0.0.1"
PLUGIN = "kandev-plugin-telegram"
PLUGIN_ROUTE = "/api/plugins/" + PLUGIN
TOOL_NAMES = {"notify_user", "request_project_feedback", "read_project_feedback", "ack_project_feedback"}
SUITE_FILE = Path(__file__).with_name("suite") / "scenarios.json"
MAX_HTTP = 2 * 1024 * 1024
MAX_PACKAGE = 128 * 1024 * 1024
HTTP_TIMEOUT = 8
STARTUP_TIMEOUT = 120
INSTALL_TIMEOUT = 120
TIMEOUTS = {
    "startup_timeout_seconds": (STARTUP_TIMEOUT, 10, 300),
    "install_timeout_seconds": (INSTALL_TIMEOUT, 30, 300),
    "http_timeout_seconds": (HTTP_TIMEOUT, 2, 30),
}
BOT_CONNECT_TIMEOUT = 60
BOT_CONNECT_INTERVAL = 2
INTERRUPT_SIGNALS = {signal.SIGTERM, signal.SIGINT, signal.SIGHUP}
READY_ROUTE = "/ready"
INSTALL_ROUTE = "/api/plugins/install"
PHASES = ("start", "ready", "install", "handshake", "before_restart", "restart", "after_restart", "stop")
UNCERTAIN_INSTALL_CODES = frozenset({"install_timeout", "install_response_lost"})
INCOMPLETE_CODES = frozenset({"install_identity_unverified"})
ERROR_CODES = frozenset({
    "busy", "configuration_or_evidence_unavailable", "docker_failed", "docker_logs_failed",
    "install_identity_unverified", "install_not_applied",
    "install_rejected_starting", "install_response_lost", "install_timeout",
    "integration_response_unverified", "interrupted", "invalid_arguments",
    "invalid_artifact", "invalid_configuration", "invalid_private_file",
    "invalid_test_authentication", "invalid_test_token", "logs_unavailable",
    "memory_unmeasured", "package_version_conflict", "plugin_manifest_or_handshake_unverified",
    "ready_contract_unverified", "resource_limits_unverified", "restart_unverified",
    "scenario_driver_failed", "scenario_evidence_unverified", "start_unverified",
    "stop_unverified", "suite_incomplete", "suite_invalid", "target_already_running",
    "target_rejected", "test_bot_not_connected", "test_http_oversize",
    "test_http_response_unavailable", "test_http_unavailable",
    "test_http_unexpected_status", "test_not_ready",
})

_CLEANUP = False
# None outside the part of a run that owns the target and publishes a receipt.
_SIGNALLED = None


class Refused(Exception):
    """Fixed diagnostic codes safe to return to an agent."""


class Interrupted(BaseException):
    """Cancellation that must bypass recoverable integration errors."""


def arguments(argv):
    if argv == ["status"]:
        return argv[0], None
    if len(argv) == 3:
        operation, flag, value = argv
        if operation == "run" and flag == "--sha" and SHA.fullmatch(value):
            return operation, value
        if operation in ("receipt", "logs") and flag == "--run" and RUN_ID.fullmatch(value):
            return operation, value
    raise Refused("invalid_arguments")


def private_file(path):
    if not path.is_absolute() or path.is_symlink():
        raise Refused("invalid_private_file")
    attrs = path.stat()
    if not stat.S_ISREG(attrs.st_mode) or attrs.st_uid != os.geteuid() or attrs.st_mode & 0o077:
        raise Refused("invalid_private_file")
    if attrs.st_size > 64 * 1024:
        raise Refused("invalid_private_file")
    return path.read_text()


def load_config(path):
    cfg = json.loads(private_file(path))
    for key in ("container_name", "label_key", "label_value", "network"):
        if not NAME.fullmatch(cfg[key]):
            raise Refused("invalid_configuration")
    if (
        not HEX.fullmatch(cfg["container_id"])
        or not re.fullmatch(r"sha256:[a-f0-9]{64}", cfg["image_id"])
        or not re.fullmatch(r"[1-9][0-9]{0,4}/tcp", cfg["container_http_port"])
        or not SHA.fullmatch(cfg["sdk_commit"])
        or cfg["expected_kandev_version"] != TARGET_VERSION
        or type(cfg["memory_mib"]) is not int
        or not 6 <= cfg["memory_mib"] <= 8192
        or type(cfg["cpu_millis"]) is not int
        or not 1 <= cfg["cpu_millis"] <= 8000
        or not isinstance(cfg["volumes"], list)
        or not cfg["volumes"]
        or not all(NAME.fullmatch(volume) for volume in cfg["volumes"])
    ):
        raise Refused("invalid_configuration")
    for key, (default, minimum, maximum) in TIMEOUTS.items():
        value = cfg.get(key, default)
        if type(value) is not int or not minimum <= value <= maximum:
            raise Refused("invalid_configuration")
        cfg[key] = value
    cfg["memory_bytes"] = cfg["memory_mib"] * (1024 ** 2)
    for key in ("lock_file", "reports_dir", "artifact_dir", "bot_token_file", "headers_file", "redact_file"):
        cfg[key] = Path(cfg[key])
        if not cfg[key].is_absolute():
            raise Refused("invalid_configuration")
    if cfg.get("scenario_driver") is not None:
        driver = Path(cfg["scenario_driver"])
        if not driver.is_absolute() or driver.is_symlink():
            raise Refused("invalid_configuration")
        attrs = driver.stat()
        if not stat.S_ISREG(attrs.st_mode) or attrs.st_uid not in (0, os.geteuid()) or attrs.st_mode & 0o022:
            raise Refused("invalid_configuration")
        cfg["scenario_driver"] = driver
    return cfg


@contextmanager
def locked(path):
    fd = os.open(path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "r+") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise Refused("busy") from None
        yield


def command(args, error, *, timeout=30, stdin=None, include_stderr=False):
    try:
        proc = subprocess.run(args, input=stdin, stdout=subprocess.PIPE,
                              stderr=subprocess.STDOUT if include_stderr else subprocess.DEVNULL,
                              check=True, timeout=timeout)
    except (OSError, subprocess.SubprocessError):
        raise Refused(error) from None
    if len(proc.stdout) > MAX_HTTP:
        raise Refused(error)
    return proc.stdout


def run_docker(*args, timeout=30):
    return command(["docker", *args], "docker_failed", timeout=timeout)


class Target:
    def __init__(self, cfg):
        self.cfg = cfg
        self.id = cfg["container_id"]
        self.port = None

    def inspect(self):
        records = json.loads(run_docker("container", "inspect", self.id))
        if not isinstance(records, list) or len(records) != 1:
            raise Refused("target_rejected")
        return records[0]

    def verify(self, *, initial=False):
        info = self.inspect()
        cfg = self.cfg
        host = info["HostConfig"]
        mounts = info["Mounts"]
        ports = host.get("PortBindings") or {}
        bindings = ports.get(cfg["container_http_port"], [])
        if (
            info["Name"] != "/" + cfg["container_name"]
            or info["Id"] != self.id
            or info["Image"] != cfg["image_id"]
            or (info["Config"].get("Labels") or {}).get(cfg["label_key"]) != cfg["label_value"]
            or host.get("Privileged") is not False
            or host["RestartPolicy"]["Name"] not in ("no", "")
            or any(host.get(key) for key in ("CapAdd", "Devices", "DeviceRequests", "VolumesFrom"))
            or any(str(host.get(key, "")).startswith(("host", "container:")) for key in ("PidMode", "IpcMode", "NetworkMode"))
            or set(info["NetworkSettings"]["Networks"]) != {cfg["network"]}
            or any(mount.get("Type") != "volume" for mount in mounts)
            or {mount.get("Name") for mount in mounts} != set(cfg["volumes"])
            or len(ports) != 1
            or len(bindings) != 1
            or bindings[0].get("HostIp") != LOOPBACK
            or not re.fullmatch(r"[1-9][0-9]{0,4}", bindings[0].get("HostPort", ""))
        ):
            raise Refused("target_rejected")
        if initial and info["State"]["Running"] is not False:
            raise Refused("target_already_running")
        self.port = int(bindings[0]["HostPort"])
        if self.port > 65535:
            raise Refused("target_rejected")
        return info

    def limit(self):
        cpu = self.cfg["cpu_millis"]
        memory = self.cfg["memory_bytes"]
        run_docker("container", "update", "--memory", str(memory), "--memory-swap", str(memory),
                   "--cpus", f"{cpu // 1000}.{cpu % 1000:03d}", self.id)
        host = self.verify(initial=True)["HostConfig"]
        if (host["Memory"], host["MemorySwap"], host["NanoCpus"]) != (memory, memory, cpu * (10 ** 6)):
            raise Refused("resource_limits_unverified")

    def start(self):
        run_docker("container", "start", self.id)

    def restart(self):
        # Check the immutable target and the same published endpoint before reconnecting.
        port = self.port
        run_docker("container", "restart", "--time", "10", self.id)
        if self.verify()["State"]["Running"] is not True or self.port != port:
            raise Refused("restart_unverified")

    def stop(self):
        run_docker("container", "stop", "--time", "10", self.id)
        info = self.inspect()
        if info["Id"] != self.id or info["State"]["Running"] is not False:
            raise Refused("stop_unverified")

    def logs(self):
        return command(["docker", "container", "logs", "--tail", "80", self.id],
                       "docker_logs_failed", include_stderr=True).decode(errors="replace")

    def memory(self):
        raw = run_docker("container", "stats", "--no-stream", "--format", "{{.MemUsage}}", self.id, timeout=5)
        number = re.fullmatch(r"([0-9]+(?:\.[0-9]+)?)(B|KiB|MiB|GiB)", raw.decode().split("/")[0].strip())
        if number is None:
            return None
        units = {"B": 1, "KiB": 1024, "MiB": 1024**2, "GiB": 1024**3}
        return round(float(number[1]) * units[number[2]])


class MemorySamples:
    def __init__(self, target):
        self.target = target
        self.samples = []
        self.end = threading.Event()
        self.thread = threading.Thread(target=self.collect, daemon=True)

    def sample(self):
        try:
            sample = self.target.memory()
        except Refused:
            return
        if sample is not None:
            self.samples.append(sample)

    def collect(self):
        while not self.end.wait(2):
            self.sample()

    def __enter__(self):
        self.sample()
        self.thread.start()
        return self.samples

    def __exit__(self, *_exc):
        self.end.set()
        self.thread.join()


def read_attestation(cfg, sha):
    directory = cfg["artifact_dir"]
    attestation = directory / (sha + ".json")
    package = directory / (sha + ".tar.gz")
    if attestation.is_symlink() or package.is_symlink() or attestation.stat().st_size > 8192:
        raise Refused("invalid_artifact")
    proof = json.loads(attestation.read_text())
    if (proof["sha"] != sha or proof["sdk_commit"] != cfg["sdk_commit"]
            or not SHA.fullmatch(proof["sha_base"]) or not HEX.fullmatch(proof["package_sha256"])
            or not VERSION.fullmatch(proof["plugin_version"])):
        raise Refused("invalid_artifact")
    return {key: proof[key] for key in ("sha", "sha_base", "sdk_commit", "package_sha256", "plugin_version")}, package


def read_package(path, expected):
    with path.open("rb") as stream:
        if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
            raise Refused("invalid_artifact")
        package = stream.read(MAX_PACKAGE + 1)
    if not package or len(package) > MAX_PACKAGE or sha256(package) != expected:
        raise Refused("invalid_artifact")
    return package


class Kandev:
    def __init__(self, port, headers, cfg=None):
        self.port = port
        self.headers = headers
        cfg = cfg or {}
        self.startup_timeout = cfg.get("startup_timeout_seconds", STARTUP_TIMEOUT)
        self.install_timeout = cfg.get("install_timeout_seconds", INSTALL_TIMEOUT)
        self.http_timeout = cfg.get("http_timeout_seconds", HTTP_TIMEOUT)
        self.expected_version = cfg.get("expected_kandev_version", TARGET_VERSION)
        self.install_attempts = 0

    def request(self, method, route, *, body=None, headers=None, expected=200, timeout=None, deadline=None):
        timeout = self.http_timeout if timeout is None else timeout
        installing = method == "POST" and route == INSTALL_ROUTE
        now = time.monotonic()
        deadline = now + timeout if deadline is None else min(deadline, now + timeout)
        remaining = deadline - now
        if remaining <= 0:
            raise Refused("test_http_unavailable")
        client = http.client.HTTPConnection(LOOPBACK, self.port, timeout=remaining)
        timer = None
        upload_started = False
        try:
            try:
                client.connect()
            except OSError:
                raise Refused("test_http_unavailable") from None
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise Refused("test_http_unavailable")
            # An inactivity timeout alone permits a slow response to extend the
            # operation. Shut down the connected socket at the absolute deadline.
            sock = client.sock
            sock.settimeout(remaining)

            def expire():
                try:
                    sock.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass

            timer = threading.Timer(remaining, expire)
            timer.daemon = True
            timer.start()
            client.auto_open = False
            if time.monotonic() >= deadline:
                raise Refused("test_http_unavailable")
            if installing:
                upload_started = True
                self.install_attempts += 1
            client.request(method, route, body, {**self.headers, **(headers or {})})
            with client.getresponse() as resp:
                if time.monotonic() >= deadline:
                    raise TimeoutError
                status = resp.status
                if installing and status == 409:
                    raise Refused("package_version_conflict")
                if status != expected and not (status == 503 and (route == READY_ROUTE or installing)):
                    raise Refused("test_http_unexpected_status")
                data = resp.read(MAX_HTTP + 1)
                if time.monotonic() >= deadline:
                    raise TimeoutError
                if len(data) > MAX_HTTP:
                    raise Refused("test_http_oversize")
                if resp.length:
                    raise http.client.IncompleteRead(data, resp.length)
                if route == READY_ROUTE:
                    return status, data
                if installing and status == 503:
                    if self.is_starting(data):
                        raise Refused("install_rejected_starting")
                    raise Refused("test_http_unexpected_status")
                return data
        except (OSError, http.client.HTTPException) as error:
            if upload_started:
                if isinstance(error, TimeoutError) or time.monotonic() >= deadline:
                    raise Refused("install_timeout") from None
                raise Refused("install_response_lost") from None
            raise Refused("test_http_response_unavailable") from None
        finally:
            if timer is not None:
                timer.cancel()
            client.close()

    @staticmethod
    def is_starting(data):
        try:
            document = json.loads(data)
        except (ValueError, RecursionError):
            return False
        return isinstance(document, dict) and document.get("status") == "starting"

    def plugin_record(self, *, deadline=None):
        try:
            record = json.loads(self.request("GET", PLUGIN_ROUTE, deadline=deadline))
        except (ValueError, RecursionError):
            raise Refused("integration_response_unverified") from None
        if not isinstance(record, dict) or record.get("id") != PLUGIN:
            raise Refused("integration_response_unverified")
        return record

    def ready(self):
        deadline = time.monotonic() + self.startup_timeout
        consecutive = 0
        observed_starting = False
        while time.monotonic() < deadline:
            try:
                status, data = self.request("GET", READY_ROUTE, deadline=deadline)
                document = json.loads(data)
            except Refused as failure:
                if str(failure) not in {"test_http_unavailable", "test_http_response_unavailable"}:
                    raise Refused("ready_contract_unverified") from None
                consecutive = 0
            except (ValueError, RecursionError):
                raise Refused("ready_contract_unverified") from None
            else:
                if not isinstance(document, dict):
                    raise Refused("ready_contract_unverified")
                version = document.get("version")
                if (
                    document.get("service") != "kandev"
                    or not isinstance(version, str)
                    or version not in {self.expected_version, "v" + self.expected_version}
                    or document.get("status") != ("starting" if status == 503 else "ok")
                ):
                    raise Refused("ready_contract_unverified")
                if status == 503:
                    observed_starting = True
                    consecutive = 0
                else:
                    consecutive += 1
                    remaining = deadline - time.monotonic()
                    if consecutive == 2 and remaining > 0:
                        try:
                            record = self.plugin_record(deadline=deadline)
                        except Refused:
                            consecutive = 0
                        else:
                            if time.monotonic() < deadline:
                                return {
                                    "version": self.expected_version,
                                    "observed": "starting_then_ok" if observed_starting else "ok_first",
                                }, record
            remaining = deadline - time.monotonic()
            if remaining > 0:
                time.sleep(min(1, remaining))
        raise Refused("test_not_ready")

    def install(self, package, version):
        boundary = secrets.token_hex(16)
        start = (f"--{boundary}\r\n"
                 'Content-Disposition: form-data; name="package"; filename="telegram.tar.gz"\r\n'
                 "Content-Type: application/gzip\r\n\r\n").encode()
        end = f"\r\n--{boundary}--\r\n".encode()
        installed = json.loads(self.request("POST", INSTALL_ROUTE, body=(start, package, end),
                    headers={"Content-Type": f"multipart/form-data; boundary={boundary}",
                             "Content-Length": str(len(start) + len(package) + len(end))},
                    expected=201, timeout=self.install_timeout))
        if installed.get("warning"):
            raise Refused("plugin_manifest_or_handshake_unverified")
        self.check_plugin(installed["plugin"], version)

    @staticmethod
    def check_plugin(record, version):
        caps = record.get("capabilities") or {}
        if (
            record.get("id") != PLUGIN or record.get("version") != version
            or record.get("api_version") != 1 or record.get("status") != "active"
            or any(value for key, value in caps.items() if key not in {"events", "api_read", "state"})
            or set(caps.get("api_read", [])) != {"tasks", "interactions", "workflows", "workspaces", "repositories"}
            or set(tool.get("name") for tool in record.get("agent_tools", [])) != TOOL_NAMES
        ):
            raise Refused("plugin_manifest_or_handshake_unverified")

    def connected(self):
        until = time.monotonic() + BOT_CONNECT_TIMEOUT
        while (remaining := until - time.monotonic()) > 0:
            try:
                status = json.loads(self.request(
                    "GET", PLUGIN_ROUTE + "/webhooks/status", timeout=min(self.http_timeout, remaining),
                ))
            except (Refused, ValueError):
                status = None
            remaining = until - time.monotonic()
            if remaining <= 0:
                break
            if isinstance(status, dict) and all(
                status.get(key) is True for key in ("configured", "running", "connected")
            ):
                return
            time.sleep(min(BOT_CONNECT_INTERVAL, remaining))
        raise Refused("test_bot_not_connected")


def redact(text, terms):
    for term in sorted(set(terms), key=len, reverse=True):
        if term:
            pattern = re.escape(term)
            if term.lstrip("-").isdigit():
                pattern = r"(?<!\d)" + pattern + r"(?!\d)"
            text = re.sub(pattern, "[REDACTED]", text)
    text = TOKEN.sub("[REDACTED]", text)
    text = re.sub(r'(?i)("?(?:chat_id|user_id|recipient)"?\s*[:=]\s*"?)-?[0-9]+', r"\1[REDACTED]", text)
    text = LOG_STAMP.sub("", text)
    return "".join(char for char in text if char in "\n\t" or char.isprintable())


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def canonical(data):
    return json.dumps(data, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode()


def receipt_hash(report):
    return sha256(canonical({key: value for key, value in report.items()
                             if key not in {"started_at", "ended_at", "receipt_sha256"}}))


def add_result(report, case, result, proof):
    if result == "failed":
        record_failure_phase(report)
    report["scenarios"].append({
        "id": case, "result": result,
        "proof_sha256": sha256(canonical(proof)) if proof is not None else None,
    })


def record_failure_phase(report):
    if report["failure_phase"] is None:
        report["failure_phase"] = report["phase_reached"]


def record_error(report, code):
    record_failure_phase(report)
    report["errors"].append(code)


def execute_suite(cfg, target, artifact, package, report):
    cases = json.loads(SUITE_FILE.read_text())
    if not isinstance(cases, list) or not cases:
        raise Refused("suite_invalid")
    expected_ids = {"installation-et-handshake", "bot-connecte", "redemarrage-et-handshake"}
    for case in cases:
        if not isinstance(case, dict) or case.get("phase") not in ("before_restart", "after_restart"):
            raise Refused("suite_invalid")
        case_id = case.get("id")
        if not isinstance(case_id, str) or not case_id or case_id in expected_ids:
            raise Refused("suite_invalid")
        expected_ids.add(case_id)

    headers = json.loads(private_file(cfg["headers_file"]))
    if not isinstance(headers, dict) or set(headers) - {"Authorization", "Cookie", "Origin"}:
        raise Refused("invalid_test_authentication")
    api = Kandev(target.port, headers, cfg)
    report["phase_reached"] = "ready"
    ready_contract, _ = api.ready()
    report["ready_contract"] = ready_contract
    report["kandev_version"] = ready_contract["version"]
    report["phase_reached"] = "install"
    try:
        api.install(package, artifact["plugin_version"])
    except Refused as failure:
        if str(failure) not in UNCERTAIN_INSTALL_CODES:
            raise
        record_error(report, str(failure))
        observed_version = api.plugin_record().get("version")
        if not isinstance(observed_version, str) or not VERSION.fullmatch(observed_version):
            raise Refused("integration_response_unverified") from None
        if observed_version != artifact["plugin_version"]:
            raise Refused("install_not_applied") from None
        raise Refused("install_identity_unverified") from None
    finally:
        report["install_attempts"] = api.install_attempts
    report["phase_reached"] = "handshake"
    add_result(report, "installation-et-handshake", "passed", {"package_sha256": artifact["package_sha256"]})
    api.connected()
    add_result(report, "bot-connecte", "passed", True)
    report["phase_reached"] = "before_restart"
    check_phase(cfg, target, report, cases, "before_restart")

    report["phase_reached"] = "restart"
    target.restart()
    report["phase_reached"] = "after_restart"
    restarted_contract, record = api.ready()
    if restarted_contract["version"] != ready_contract["version"]:
        raise Refused("ready_contract_unverified")
    api.check_plugin(record, artifact["plugin_version"])
    api.connected()
    add_result(report, "redemarrage-et-handshake", "passed", True)
    check_phase(cfg, target, report, cases, "after_restart")
    rendered_ids = [case["id"] for case in report["scenarios"]]
    if len(rendered_ids) != len(expected_ids) or set(rendered_ids) != expected_ids:
        raise Refused("suite_incomplete")


def check_phase(cfg, target, report, cases, phase):
    for case in cases:
        if case["phase"] != phase:
            continue
        required = case["expect"]
        if case.get("manual"):
            add_result(report, case["id"], "manual", None)
            continue
        driver = cfg.get("scenario_driver")
        if driver is None:
            add_result(report, case["id"], "unavailable", None)
            continue
        payload = {"id": case["id"], "port": target.port, "sha": report["sha"],
                   "bot_token_file": str(cfg["bot_token_file"]), "headers_file": str(cfg["headers_file"])}
        try:
            raw = command([str(driver)], "scenario_driver_failed", timeout=case.get("timeout_seconds", 90),
                          stdin=canonical(payload))
            document = json.loads(raw)
            evidence = document["evidence_sha256"]
            observed = document["observations"]
            if not isinstance(evidence, str) or not HEX.fullmatch(evidence):
                raise Refused("scenario_evidence_unverified")
        except (Refused, ValueError, KeyError, TypeError):
            add_result(report, case["id"], "failed", None)
            continue
        if canonical(observed) != canonical(required) or (
            case["id"] == "compatibilite-r1" and observed.get("kandev_version") != report["kandev_version"]
        ):
            add_result(report, case["id"], "failed", None)
        else:
            add_result(report, case["id"], "passed", {"observations": observed, "evidence_sha256": evidence})
            report["scenarios"][-1]["evidence_sha256"] = evidence


def utc_now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def run(cfg, artifact, package_path, redact_terms, *, label="REAL"):
    with run_receipt(cfg, artifact, package_path, redact_terms, label=label) as outcome:
        return outcome["run"]


@contextmanager
def run_receipt(cfg, artifact, package_path, redact_terms, *, label="REAL", keep_mask=False):
    global _CLEANUP, _SIGNALLED
    with locked(cfg["lock_file"]):
        target = Target(cfg)
        target.verify(initial=True)
        package = read_package(package_path, artifact["package_sha256"])
        target.limit()
        report = {
            "schema_version": 1, "label": label, **artifact,
            "kandev_version": None, "image_id": cfg["image_id"],
            "started_at": utc_now(), "scenarios": [], "errors": [],
            "phase_reached": "start", "failure_phase": None,
            "ready_contract": None, "install_attempts": 0,
            "command": f"kandev-qa-recette run --sha {artifact['sha']}",
        }
        samples = []
        try:
            try:
                _SIGNALLED = False
                target.start()
                if target.verify()["State"]["Running"] is not True:
                    raise Refused("start_unverified")
                with MemorySamples(target) as samples:
                    try:
                        execute_suite(cfg, target, artifact, package, report)
                    finally:
                        _CLEANUP = True
            except Interrupted:
                _SIGNALLED = True
                record_failure_phase(report)
            except Refused as failure:
                record_error(report, str(failure))
            except (OSError, KeyError, TypeError, ValueError, AttributeError, RecursionError):
                record_error(report, "integration_response_unverified")
            finally:
                _CLEANUP = True
                report["phase_reached"] = "stop"
                try:
                    target.stop()
                except (Refused, OSError, KeyError, TypeError, ValueError, AttributeError, RecursionError):
                    record_error(report, "stop_unverified")

            report["memory"] = {
                "method": "docker stats --no-stream",
                "samples": len(samples), "max_bytes": max(samples, default=None),
            }
            if not samples:
                record_error(report, "memory_unmeasured")
            try:
                raw_log = target.logs()
            except Refused:
                raw_log = ""
                record_error(report, "logs_unavailable")
            log = redact(raw_log, [*redact_terms, str(target.port)])
            errors = set(report["errors"])
            scenarios = report["scenarios"]
            incomplete_errors = (
                bool(errors & INCOMPLETE_CODES)
                and errors <= INCOMPLETE_CODES | UNCERTAIN_INSTALL_CODES
            )
            if (errors and not incomplete_errors) or any(case["result"] == "failed" for case in scenarios):
                report["result"] = "failed"
            elif errors or not report["kandev_version"] or not scenarios or any(
                case["result"] != "passed" or not case["proof_sha256"] for case in scenarios
            ):
                report["result"] = "incomplete"
            else:
                report["result"] = "passed"
            report["ended_at"] = utc_now()
            report["log_sha256"] = sha256(log.encode())
            with publish(cfg["reports_dir"], report, log, keep_mask=keep_mask) as run_id:
                yield {"run": run_id, "result": report["result"], "receipt_sha256": report["receipt_sha256"]}
        finally:
            _CLEANUP = False
            _SIGNALLED = None


@contextmanager
def publish(root, report, log, *, keep_mask):
    previous_mask = signal.pthread_sigmask(signal.SIG_BLOCK, INTERRUPT_SIGNALS)
    committed = False
    try:
        run_id = secrets.token_hex(16)
        published = root / run_id
        with tempfile.TemporaryDirectory(dir=root, prefix=".pending-") as work:
            staging = Path(work) / "run"
            staging.mkdir(mode=0o700)
            (staging / "run.log").write_text(log)
            write_reports(staging, report)
            staging.rename(published)
            # The pending-signal snapshot immediately after rename commits the outcome.
            if signal.sigpending() & INTERRUPT_SIGNALS or _SIGNALLED:
                report["result"] = "interrupted"
                record_error(report, "interrupted")
                try:
                    write_reports(published, report, replace=True)
                except OSError:
                    # Withdraw the provisional receipt if it could not be finalized.
                    published.rename(staging)
                    raise
        committed = True
        yield run_id
    finally:
        if not keep_mask or not committed:
            # Drain pending signals while the cleanup handler is still active.
            try:
                while signal.sigtimedwait(INTERRUPT_SIGNALS, 0) is not None:
                    continue
            finally:
                signal.pthread_sigmask(signal.SIG_SETMASK, previous_mask)


def write_report_file(path, text, *, replace):
    if replace:
        temporary = path.with_name("." + path.name + ".tmp")
        temporary.write_text(text)
        os.replace(temporary, path)
    else:
        path.write_text(text)


def write_reports(directory, report, *, replace=False):
    report["receipt_sha256"] = receipt_hash(report)
    write_report_file(directory / "report.json", json.dumps(report, indent=2, sort_keys=True) + "\n", replace=replace)
    observed = (report["ready_contract"] or {}).get("observed")
    rows = [f"# Recette {report['label']}", "", f"- SHA testé `{report['sha']}`",
            f"- Résultat `{report['result']}`", f"- Image `{report['image_id']}`",
            f"- Version Kandev observée `{report['kandev_version']}`",
            f"- Contrat de disponibilité observé `{observed}`",
            f"- Dernière phase engagée `{report['phase_reached']}`",
            f"- Première phase en échec `{report['failure_phase']}`",
            f"- Tentatives d’envoi du paquet `{report['install_attempts']}`",
            f"- SDK `{report['sdk_commit']}`", f"- Plugin `{report['plugin_version']}`",
            f"- Empreinte du rapport `{report['receipt_sha256']}`", "",
            "| Scénario | SIMULÉ | RÉEL |", "| --- | --- | --- |"]
    for case in report["scenarios"]:
        result = case["result"]
        simulated, real = ("Voir le banc", result) if report["label"] == "REAL" else (result, "À recetter")
        rows.append(f"| {case['id']} | {simulated} | {real} |")
    rows.extend(["", f"- Mémoire maximum échantillonnée (octets) `{report['memory']['max_bytes']}`",
                 f"- Journal expurgé `{report['log_sha256']}`",
                 f"- Écarts `{', '.join(report['errors']) or 'aucun'}`", "",
                 f"Reproduction avec le contrôleur administré.\n\n```sh\n{report['command']}\n```"])
    write_report_file(directory / "report.md", "\n".join(rows) + "\n", replace=replace)


def main(argv, *, keep_mask=False):
    os.umask(0o077)
    operation, value = arguments(argv)
    cfg = load_config(Path(os.environ["KANDEV_QA_CONFIG"]))
    root = cfg["reports_dir"]
    if operation == "status":
        with locked(cfg["lock_file"]):
            print(json.dumps({"status": "idle"}))
    elif operation == "run":
        token = private_file(cfg["bot_token_file"]).strip()
        if not TOKEN.fullmatch(token):
            raise Refused("invalid_test_token")
        sensitive = private_file(cfg["redact_file"]).splitlines()
        sensitive += [token, cfg["container_name"], cfg["container_id"], cfg["network"], *cfg["volumes"]]
        headers = json.loads(private_file(cfg["headers_file"]))
        sensitive.extend(headers[key] for key in ("Authorization", "Cookie", "Origin") if key in headers)
        artifact, package = read_attestation(cfg, value)
        with run_receipt(cfg, artifact, package, sensitive, keep_mask=keep_mask) as outcome:
            print(json.dumps(outcome))
            return 0 if outcome["result"] == "passed" else 1
    else:
        file = "report.json" if operation == "receipt" else "run.log"
        sys.stdout.write((root / value / file).read_text())
    return 0


def interrupted(_signum, _frame):
    global _SIGNALLED
    already_signalled = _SIGNALLED
    if _SIGNALLED is not None:
        _SIGNALLED = True
    if not _CLEANUP and not already_signalled:
        raise Interrupted("interrupted")


if __name__ == "__main__":
    for sig in INTERRUPT_SIGNALS:
        signal.signal(sig, interrupted)
    try:
        sys.exit(main(sys.argv[1:], keep_mask=True))
    except (Refused, Interrupted) as reason:
        print(json.dumps({"status": "blocked", "reason": str(reason)}), file=sys.stderr)
        sys.exit(2)
    except (OSError, KeyError, TypeError, ValueError, AttributeError, RecursionError):
        print(json.dumps({"status": "blocked", "reason": "configuration_or_evidence_unavailable"}), file=sys.stderr)
        sys.exit(2)
