import copy
import fcntl
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import controller

SHA = "a" * 40
IMAGE = "sha256:" + "b" * 64
CID = "c" * 64
TOKEN = "fixture-secret"
FIXTURE = Path(__file__).with_name("test-fake-docker")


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
        with patch.object(controller, "Kandev") as api, patch.object(controller, "check_phase") as phases:
            api.return_value.request.return_value = b"{}"
            run = controller.run(self.config, self.artifact, self.package, [TOKEN], label="SIMULATED")
        report = json.loads((self.config["reports_dir"] / run / "report.json").read_text())
        self.assertEqual([x.args[-1] for x in phases.call_args_list], ["before_restart", "after_restart"])
        self.assertIn(["container", "restart", "--time", "10", CID], self.commands())
        self.assertIn(["container", "stop", "--time", "10", CID], self.commands())
        self.assertEqual(report["result"], "incomplete")
        self.assertEqual(report["memory"]["max_bytes"], 10 * 1024**2)

    def test_strict_operands(self):
        for args in (["run", "--sha", "bad"], ["logs", "--run", "../bad"], ["restart"], ["status", "foreign"]):
            with self.subTest(args=args), self.assertRaises(controller.Refused):
                controller.arguments(args)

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
