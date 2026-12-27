import copy
import fcntl
import json
import os
from pathlib import Path
import signal
import tempfile
import unittest
from unittest.mock import patch

import controller

SHA = "a" * 40
IMAGE = "sha256:" + "b" * 64
CID = "c" * 64
TOKEN = "fixture-secret"
FIXTURE = Path(__file__).with_name("test-fake-docker")
BOT_STARTING = b'{"configured":true,"running":true,"connected":false}'
BOT_CONNECTED = b'{"configured":true,"running":true,"connected":true}'


class ControllerTest(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.root = Path(work.name)
        self.config = {
            "container_name": "fixture-kandev",
            "container_id": CID,
            "image_id": IMAGE,
            "label_key": "qa.role",
            "label_value": "fixture",
            "network": "fixture-network",
            "volumes": ["fixture-volume"],
            "container_http_port": "8080/tcp",
            "memory_bytes": 64 * 1024 * 1024,
            "cpu_millis": 750,
            "reports_dir": self.root / "reports",
            "lock_file": self.root / "lock",
            "artifact_dir": self.root / "artifacts",
        }
        self.config["reports_dir"].mkdir()
        self.config["artifact_dir"].mkdir()
        self.record = {
            "Name": "/fixture-kandev", "Id": CID, "Image": IMAGE,
            "Config": {"Labels": {"qa.role": "fixture"}},
            "HostConfig": {
                "Privileged": False, "RestartPolicy": {"Name": "no"},
                "PortBindings": {"8080/tcp": [{"HostIp": "127.0.0.1", "HostPort": "8090"}]},
                "NanoCpus": 0, "Memory": 0, "MemorySwap": 0,
            },
            "NetworkSettings": {"Networks": {"fixture-network": {}}},
            "Mounts": [{"Type": "volume", "Name": "fixture-volume"}],
            "State": {"Running": False},
        }
        bindir = self.root / "bin"
        bindir.mkdir()
        (bindir / "docker").write_bytes(FIXTURE.read_bytes())
        (bindir / "docker").chmod(0o700)
        self.docker_record = self.root / "record"
        self.trace = self.root / "trace"
        env = patch.dict(os.environ, {
            "PATH": str(bindir) + os.pathsep + os.environ["PATH"],
            "FAKE_DOCKER_RECORD": str(self.docker_record),
            "FAKE_DOCKER_TRACE": str(self.trace),
        })
        env.start()
        self.addCleanup(env.stop)
        self.docker_record.write_text(json.dumps(self.record))
        self.target = controller.Target(self.config)
        self.artifact = {"sha": SHA, "sha_base": "e" * 40, "sdk_commit": "f" * 40,
                         "plugin_version": "0.4.0", "package_sha256": controller.sha256(b"fixture")}
        self.package = self.root / "fixture.tar.gz"
        self.package.write_bytes(b"fixture")

    def commands(self):
        return [json.loads(line) for line in self.trace.read_text().splitlines()]

    def fake_clock(self):
        sleeps = []
        patcher = patch.object(controller, "time")
        clock = patcher.start()
        self.addCleanup(patcher.stop)
        clock.monotonic.side_effect = lambda: sum(sleeps)
        clock.sleep.side_effect = sleeps.append
        return sleeps

    def test_connected_retries_until_bot_is_ready(self):
        sleeps = self.fake_clock()
        api = controller.Kandev(8090, {})
        replies = [BOT_STARTING, controller.Refused("test_http_unexpected_status"),
                   b"{", b"null", b'{"configured":true,"running":true,"connected":1}', BOT_CONNECTED]
        with patch.object(api, "request", side_effect=replies) as request:
            api.connected()
        self.assertEqual(request.call_count, len(replies))
        self.assertEqual(sleeps, [2] * 5)

    def test_connected_refuses_at_deadline(self):
        sleeps = self.fake_clock()
        api = controller.Kandev(8090, {})
        with patch.object(api, "request", return_value=BOT_STARTING) as request:
            with self.assertRaisesRegex(controller.Refused, "^test_bot_not_connected$"):
                api.connected()
        self.assertEqual(request.call_count, 30)
        self.assertEqual(sleeps, [2] * 30)

    def test_connected_caps_http_timeout_at_remaining_time(self):
        api = controller.Kandev(8090, {})
        with patch.object(controller.time, "monotonic", side_effect=[100, 159.5, 159.75]), \
                patch.object(api, "request", return_value=BOT_CONNECTED) as request:
            api.connected()
        request.assert_called_once()
        self.assertGreater(request.call_args.kwargs["timeout"], 0)
        self.assertLessEqual(request.call_args.kwargs["timeout"], 0.5)

    def test_refuses_wrong_name_label_image_and_mount(self):
        for changed in ("name", "label", "image", "mount"):
            with self.subTest(changed=changed):
                record = copy.deepcopy(self.record)
                if changed == "name":
                    record["Name"] = "/foreign"
                elif changed == "label":
                    record["Config"]["Labels"] = {}
                elif changed == "image":
                    record["Image"] = "sha256:" + "a" * 64
                else:
                    record["Mounts"][0]["Type"] = "bind"
                self.docker_record.write_text(json.dumps(record))
                with self.assertRaises(controller.Refused):
                    self.target.verify(initial=True)
        self.assertTrue(all(call[:2] == ["container", "inspect"] for call in self.commands()))

    def test_limits_and_cleanup_after_failure(self):
        with patch.object(controller, "execute_suite", side_effect=controller.Refused("suite_failed")):
            run = controller.run(self.config, self.artifact, self.package, [TOKEN, "42"], label="SIMULATED")
        report = json.loads((self.config["reports_dir"] / run / "report.json").read_text())
        self.assertEqual(report["result"], "failed")
        self.assertEqual(report["errors"], ["suite_failed"])
        self.assertEqual(report["label"], "SIMULATED")
        self.assertIn(["container", "update", "--memory", str(64 * 1024 * 1024),
                       "--memory-swap", str(64 * 1024 * 1024), "--cpus", "0.750", CID], self.commands())
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        for artifact in (self.config["reports_dir"] / run).iterdir():
            self.assertNotIn(TOKEN, artifact.read_text())
        # The filter has operated on a Docker log before publication.
        self.assertIn("[REDACTED]", (self.config["reports_dir"] / run / "run.log").read_text())

    def test_refuses_concurrent_run(self):
        with self.config["lock_file"].open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            with self.assertRaisesRegex(controller.Refused, "busy"):
                controller.run(self.config, self.artifact, self.package, [TOKEN], label="SIMULATED")
        self.assertFalse(self.trace.exists())

    def test_suite_rejects_an_observation_without_matching_evidence(self):
        self.config["scenario_driver"] = Path("fixture-driver")
        self.config["bot_token_file"] = self.root / "bot"
        self.config["headers_file"] = self.root / "headers"
        self.target.port = 8090
        required = {"kandev_version": "0.109.0"}
        cases = [{"id": "compatibilite-r1", "expect": required, "phase": "before_restart"}]
        for observations, digest, outcome in (
            (required, "e" * 64, "passed"),
            ({"kandev_version": "0.95.0"}, "e" * 64, "failed"),
            (required, "absent", "failed"),
        ):
            with self.subTest(outcome=outcome, observations=observations, digest=digest):
                report = {"sha": SHA, "scenarios": []}
                proof = {"observations": observations, "evidence_sha256": digest}
                with patch.object(controller, "command", return_value=json.dumps(proof).encode()):
                    controller.check_phase(self.config, self.target, report, cases, "before_restart")
                self.assertEqual(report["scenarios"][0]["result"], outcome)
                self.assertEqual("kandev_version" in report, outcome == "passed")

    def test_suite_map_and_restart_order(self):
        cases = json.loads(controller.SUITE_FILE.read_text())
        self.assertEqual(len(cases), len({case["id"] for case in cases}))
        covered = {ref for case in cases for ref in case["smoke"]}
        self.assertLessEqual({"R1", "R2", "R3", "R-V2b-5"}, covered)
        for group, count in (("A", 16), ("B", 7), ("C", 6)):
            self.assertLessEqual({f"{group}{i:02}" for i in range(1, count + 1)}, covered)
        headers = self.root / "headers"
        headers.write_text("{}")
        headers.chmod(0o600)
        self.config["headers_file"] = headers
        with patch.object(controller, "Kandev") as api, \
                patch.object(controller, "check_phase", wraps=controller.check_phase) as phases:
            api.return_value.request.return_value = b"{}"
            run = controller.run(self.config, self.artifact, self.package, [TOKEN], label="SIMULATED")
        report = json.loads((self.config["reports_dir"] / run / "report.json").read_text())
        self.assertEqual([x.args[-1] for x in phases.call_args_list], ["before_restart", "after_restart"])
        self.assertIn(["container", "restart", "--time", "10", CID], self.commands())
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertEqual(report["result"], "incomplete")
        self.assertEqual(report["memory"]["max_bytes"], 10 * 1024**2)

    def run_with_bot_restart(self, connected_after_restart):
        headers = self.root / "headers"
        headers.write_text("{}")
        headers.chmod(0o600)
        self.config["headers_file"] = headers
        plugin = {
            "id": controller.PLUGIN, "version": self.artifact["plugin_version"],
            "api_version": 1, "status": "active",
            "capabilities": {"api_read": ["tasks", "interactions", "workflows", "workspaces", "repositories"]},
            "agent_tools": [{"name": name} for name in sorted(controller.TOOL_NAMES)],
        }
        probes = []

        def request(method, route, **_kwargs):
            if (method, route) == ("GET", "/health"):
                return b"{}"
            if (method, route) == ("POST", "/api/plugins/install"):
                return json.dumps({"plugin": plugin}).encode()
            if (method, route) == ("GET", controller.PLUGIN_ROUTE):
                return json.dumps(plugin).encode()
            self.assertEqual((method, route), ("GET", controller.PLUGIN_ROUTE + "/webhooks/status"))
            restarted = ["container", "restart", "--time", "10", CID] in self.commands()
            probes.append(restarted)
            if probes == [False, True] or (restarted and not connected_after_restart):
                return BOT_STARTING
            return BOT_CONNECTED

        with patch.object(controller.Kandev, "request", side_effect=request):
            run = controller.run(self.config, self.artifact, self.package, [TOKEN], label="SIMULATED")
        commands = self.commands()
        self.assertLess(commands.index(["container", "restart", "--time", "10", CID]),
                        commands.index(["container", "stop", "--time", "10", CID]))
        self.assertFalse(json.loads(self.docker_record.read_text())["State"]["Running"])
        report = json.loads((self.config["reports_dir"] / run / "report.json").read_text())
        return report, probes

    def test_suite_waits_for_bot_after_restart(self):
        sleeps = self.fake_clock()
        report, probes = self.run_with_bot_restart(connected_after_restart=True)
        self.assertEqual(probes, [False, True, True])
        self.assertEqual(sleeps, [2])
        self.assertEqual(report["errors"], [])
        cases = json.loads(controller.SUITE_FILE.read_text())
        self.assertEqual([case["id"] for case in report["scenarios"]], [
            "installation-et-handshake", "bot-connecte",
            *(case["id"] for case in cases if case["phase"] == "before_restart"),
            "redemarrage-et-handshake",
            *(case["id"] for case in cases if case["phase"] == "after_restart"),
        ])

    def test_suite_stops_container_when_bot_never_connects_after_restart(self):
        sleeps = self.fake_clock()
        report, probes = self.run_with_bot_restart(connected_after_restart=False)
        self.assertEqual(probes, [False] + [True] * 30)
        self.assertEqual(sleeps, [2] * 30)
        self.assertEqual(report["result"], "failed")
        self.assertEqual(report["errors"], ["test_bot_not_connected"])
        cases = json.loads(controller.SUITE_FILE.read_text())
        self.assertEqual([case["id"] for case in report["scenarios"]], [
            "installation-et-handshake", "bot-connecte",
            *(case["id"] for case in cases if case["phase"] == "before_restart"),
        ])

    def test_strict_operands(self):
        for args in (["run", "--sha", "bad"], ["logs", "--run", "../bad"], ["restart"], ["status", "foreign"]):
            with self.subTest(args=args), self.assertRaises(controller.Refused):
                controller.arguments(args)

    def signal_run(self, *_args, **_kwargs):
        controller.interrupted(signal.SIGTERM, None)

    def test_connected_propagates_interrupt_on_first_probe(self):
        sleeps = self.fake_clock()
        api = controller.Kandev(8090, {})
        with patch.object(api, "request", side_effect=self.signal_run) as request:
            with self.assertRaisesRegex(BaseException, "^interrupted$") as caught:
                api.connected()
        request.assert_called_once()
        self.assertEqual(sleeps, [])
        self.assertNotIsInstance(caught.exception, Exception)

    def test_ready_propagates_interrupt_on_first_probe(self):
        sleeps = self.fake_clock()
        api = controller.Kandev(8090, {})
        with patch.object(api, "request", side_effect=self.signal_run) as request:
            with self.assertRaisesRegex(BaseException, "^interrupted$") as caught:
                api.ready()
        request.assert_called_once()
        self.assertEqual(sleeps, [])
        self.assertNotIsInstance(caught.exception, Exception)

    def request_for_interrupt_run(self, method, route, **_kwargs):
        if (method, route) == ("GET", "/health"):
            return b"{}"
        plugin = {
            "id": controller.PLUGIN, "version": self.artifact["plugin_version"],
            "api_version": 1, "status": "active",
            "capabilities": {"api_read": ["tasks", "interactions", "workflows", "workspaces", "repositories"]},
            "agent_tools": [{"name": name} for name in sorted(controller.TOOL_NAMES)],
        }
        if (method, route) == ("POST", "/api/plugins/install"):
            return json.dumps({"plugin": plugin}).encode()
        if (method, route) == ("GET", controller.PLUGIN_ROUTE):
            return json.dumps(plugin).encode()
        self.assertEqual((method, route), ("GET", controller.PLUGIN_ROUTE + "/webhooks/status"))
        return BOT_CONNECTED

    def run_interrupt_fixture(self, request=None):
        headers = self.root / "headers"
        headers.write_text("{}")
        headers.chmod(0o600)
        self.config["headers_file"] = headers
        sensitive = [TOKEN, CID, "fixture-kandev", "fixture-network", "fixture-volume", str(self.root)]
        with patch.object(controller.Kandev, "request", side_effect=request or self.request_for_interrupt_run):
            run = controller.run(self.config, self.artifact, self.package, sensitive, label="SIMULATED")
        return self.config["reports_dir"] / run

    def assert_failed_receipt(self, directory, reason):
        report = json.loads((directory / "report.json").read_text())
        self.assertEqual(report["result"], "failed")
        self.assertIn(reason, report["errors"])
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertFalse(json.loads(self.docker_record.read_text())["State"]["Running"])

    def run_with_cases(self, cases):
        suite = self.root / "scenarios.json"
        suite.write_text(json.dumps(cases))
        with patch.object(controller, "SUITE_FILE", suite):
            return self.run_interrupt_fixture()

    def test_suite_rejects_unknown_phase(self):
        directory = self.run_with_cases([{"id": "sample", "phase": "unknown", "expect": {}}])
        self.assert_failed_receipt(directory, "suite_invalid")
        self.assertNotIn(["container", "restart", "--time", "10", CID], self.commands())

    def test_suite_rejects_duplicate_identity(self):
        directory = self.run_with_cases([
            {"id": "sample", "phase": "before_restart", "expect": {}},
            {"id": "sample", "phase": "after_restart", "expect": {}},
        ])
        self.assert_failed_receipt(directory, "suite_invalid")
        self.assertNotIn(["container", "restart", "--time", "10", CID], self.commands())

    def test_suite_rejects_missing_result_after_both_phases(self):
        with patch.object(controller, "check_phase"):
            directory = self.run_with_cases([{"id": "sample", "phase": "after_restart", "expect": {}}])
        self.assert_failed_receipt(directory, "suite_incomplete")
        self.assertIn(["container", "restart", "--time", "10", CID], self.commands())

    def test_nested_http_response_publishes_failed_receipt(self):
        def request(method, route, **kwargs):
            if (method, route) == ("POST", "/api/plugins/install"):
                return b"[" * 20000 + b"0" + b"]" * 20000
            return self.request_for_interrupt_run(method, route, **kwargs)

        directory = self.run_interrupt_fixture(request=request)
        self.assert_failed_receipt(directory, "integration_response_unverified")
        self.assertNotIn("Traceback", (directory / "run.log").read_text())

    def test_interrupt_stops_scenario_driver_and_skips_restart(self):
        driver = self.root / "fixture-driver"
        self.config["scenario_driver"] = driver
        self.config["bot_token_file"] = self.root / "bot"
        original_command = controller.command
        driven = []

        def command(args, error, **kwargs):
            if args == [str(driver)]:
                driven.append(json.loads(kwargs["stdin"])["id"])
                self.signal_run()
            return original_command(args, error, **kwargs)

        with patch.object(controller, "command", side_effect=command):
            directory = self.run_interrupt_fixture()
        report = json.loads((directory / "report.json").read_text())
        first_case = next(case for case in json.loads(controller.SUITE_FILE.read_text())
                          if case["phase"] == "before_restart" and not case.get("manual"))
        self.assertEqual(driven, [first_case["id"]])
        self.assertNotIn(["container", "restart", "--time", "10", CID], self.commands())
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertEqual([case["id"] for case in report["scenarios"]], ["installation-et-handshake", "bot-connecte"])
        self.assertEqual(report["result"], "interrupted")
        self.assertEqual(report["errors"], ["interrupted"])

    def test_interrupt_during_bot_probe_publishes_clean_receipt_and_releases_lock(self):
        sleeps = self.fake_clock()

        def request(method, route, **kwargs):
            if route.endswith("/webhooks/status"):
                self.signal_run()
            return self.request_for_interrupt_run(method, route, **kwargs)

        original_command = controller.command
        sensitive_terms = [TOKEN, CID, "fixture-kandev", "fixture-network", "fixture-volume", str(self.root)]
        sensitive_log = " ".join([*sensitive_terms, "8090"])

        def command(args, error, **kwargs):
            output = original_command(args, error, **kwargs)
            if args[:3] == ["docker", "container", "logs"]:
                return output + sensitive_log.encode()
            return output

        with patch.object(controller, "command", side_effect=command):
            directory = self.run_interrupt_fixture(request=request)
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertFalse(json.loads(self.docker_record.read_text())["State"]["Running"])
        with self.config["lock_file"].open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        report = json.loads((directory / "report.json").read_text())
        self.assertEqual(report["result"], "interrupted")
        self.assertEqual(report["errors"], ["interrupted"])
        self.assertEqual([case["id"] for case in report["scenarios"]], ["installation-et-handshake"])
        self.assertEqual(sleeps, [])
        self.assertIn("Résultat `interrupted`", (directory / "report.md").read_text())
        self.assertEqual(report["receipt_sha256"], controller.receipt_hash(report))
        log = (directory / "run.log").read_bytes()
        self.assertEqual(report["log_sha256"], controller.sha256(log))
        self.assertIn(b"[REDACTED]", log)
        self.assertNotIn("signal", report)
        for name in ("report.json", "report.md", "run.log"):
            result = (directory / name).read_text()
            for term in sensitive_terms:
                self.assertNotIn(term, result)
            self.assertNotRegex(result, r"(?<![0-9a-f])8090(?![0-9a-f])")

    def test_interrupt_during_final_stop_allows_stop_to_complete(self):
        original_stop = controller.Target.stop

        def stop(target):
            self.signal_run()
            self.signal_run()
            original_stop(target)

        with patch.object(controller.Target, "stop", autospec=True, side_effect=stop):
            directory = self.run_interrupt_fixture()
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertFalse(json.loads(self.docker_record.read_text())["State"]["Running"])
        report = json.loads((directory / "report.json").read_text())
        self.assertEqual(report["result"], "interrupted")
        self.assertEqual(report["errors"], ["interrupted"])

    def test_interrupt_during_staging_is_in_published_receipt(self):
        original_write = Path.write_text

        def write(path, data, *args, **kwargs):
            result = original_write(path, data, *args, **kwargs)
            if path.name == "report.json" and json.loads(data)["result"] != "interrupted":
                self.signal_run()
            return result

        with patch.object(Path, "write_text", autospec=True, side_effect=write):
            directory = self.run_interrupt_fixture()
        report = json.loads((directory / "report.json").read_text())
        self.assertEqual(report["result"], "interrupted")
        self.assertEqual(report["errors"], ["interrupted"])
        self.assertEqual(report["receipt_sha256"], controller.receipt_hash(report))
        self.assertIn("Résultat `interrupted`", (directory / "report.md").read_text())
        self.assertEqual(list(self.config["reports_dir"].iterdir()), [directory])

    def test_interrupt_before_start_releases_lock_without_receipt(self):
        with patch.object(controller.Target, "limit", side_effect=self.signal_run):
            with self.assertRaisesRegex(BaseException, "^interrupted$") as caught:
                self.run_interrupt_fixture()
        self.assertNotIn(["container", "start", CID], self.commands())
        self.assertEqual(list(self.config["reports_dir"].iterdir()), [])
        with self.config["lock_file"].open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        self.assertNotIsInstance(caught.exception, Exception)

    def test_expurgation_and_deterministic_hash(self):
        raw = "auth=fixture-secret chat_id=42 token 123:" + "x" * 35
        cleaned = controller.redact(raw, [TOKEN, "42"])
        self.assertNotIn(TOKEN, cleaned)
        self.assertNotIn("42", cleaned)
        self.assertNotIn("x" * 35, cleaned)
        report = {"sha": SHA, "scenarios": [], "started_at": "A", "ended_at": "B"}
        other = {"scenarios": [], "sha": SHA, "started_at": "C", "ended_at": "D"}
        self.assertEqual(controller.receipt_hash(report), controller.receipt_hash(other))
        self.assertNotEqual(controller.receipt_hash(report), controller.receipt_hash(dict(report, result="failed")))


if __name__ == "__main__":
    unittest.main()
