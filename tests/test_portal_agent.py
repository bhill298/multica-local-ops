import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import HTTPError


helpers = Path(__file__).resolve().parents[1] / "hyperv"
sys.path.insert(0, str(helpers))
spec = importlib.util.spec_from_file_location("portal_agent", helpers / "portal-agent.py")
portal = importlib.util.module_from_spec(spec)
spec.loader.exec_module(portal)


class AgentTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.settings = Path(directory.name) / "openrouter.env"
        settings = patch.object(portal, "SETTINGS", self.settings)
        settings.start()
        self.addCleanup(settings.stop)

    def test_create_only_on_matching_daemon(self):
        for provider, container, key, model in [
                ("anthropic", portal.CLAUDE, "sk-ant-test-only", "claude-haiku-4-5"),
                ("openrouter", portal.ROUTER, "sk-or-test-only", "~test/example:free")]:
            self.settings.write_text(portal.CONFIG)
            runtime = dict(provider="claude", status="online", daemon_id="match", id="correct")
            rows = [dict(runtime, daemon_id="other", id="wrong"), dict(runtime, profile_id="custom", id="other"), runtime]
            with patch.object(portal, "cli", side_effect=[{"daemon_id": "match"}, rows, [], {}]) as cli:
                portal.main(dict(Action="create", Provider=provider, Name="Test", Model=model, Key=key))
            args = cli.call_args.args
            self.assertEqual(args[:3], (container, "agent", "create"))
            self.assertIn("correct", args)
            self.assertIn("private", args)
            self.assertIn(model, args)
            self.assertNotIn(key, str(args))
            self.assertIn("--custom-env-stdin", args)
            env = json.loads(cli.call_args.kwargs["data"])
            if provider == "openrouter":
                self.assertEqual(env, {"ANTHROPIC_AUTH_TOKEN": key, "ANTHROPIC_API_KEY": "",
                                       "ANTHROPIC_BASE_URL": "https://openrouter.ai/api"})
            else:
                self.assertEqual(env, {"CLAUDE_CONFIG_DIR": "/home/worker/.claude-console", "ANTHROPIC_API_KEY": key})

    def test_bad_requests_never_touch_docker(self):
        request = dict(Action="create", Provider="openrouter", Name="Test", Model="x/y", Key="sk-or-test-only")
        with patch.object(portal, "run") as run:
            for override in ({"Provider": "admin"}, {"Action": "remove"}, {"Name": "--test"},
                             {"Key": "sk-ant-test-only"}, {"Model": "foo"}, {"Model": "x/y\n"},
                             {"Key": "sk-or-foo\nbar"}, {}):
                with self.assertRaises(SystemExit) as error:
                    portal.main({**request, **override})
                self.assertIn(error.exception.code, (10, 17))
            self.settings.write_text("WORKER_BASE=claude\nWORKER_NAME=openrouter\n")
            with self.assertRaises(SystemExit) as error:
                portal.worker("start")
            self.assertEqual(error.exception.code, 12)
            run.assert_not_called()

    def test_duplicate_and_unreachable_worker(self):
        with patch.object(portal, "runtime", return_value="id"), patch.object(portal, "cli", return_value=[{"name": "test"}]) as cli:
            with self.assertRaises(SystemExit) as error:
                portal.main(dict(Action="create", Provider="anthropic", Name="Test",
                                 Model="claude-test", Key="sk-ant-test-only"))
            self.assertEqual(error.exception.code, 11)
            cli.assert_called_once_with(portal.CLAUDE, "agent", "list")
        with patch.object(portal, "cli", side_effect=subprocess.CalledProcessError(1, "cmd")), patch.object(portal.time, "sleep"):
            with self.assertRaises(SystemExit) as error:
                portal.runtime(portal.ROUTER)
            self.assertEqual(error.exception.code, 14)

    def test_throttled_enrollment_is_retryable(self):
        with patch.object(portal, "run", return_value=""), patch.object(portal, "enroll") as enroll:
            enroll.side_effect = [HTTPError("local", 429, "", {}, None), None]
            with self.assertRaises(SystemExit) as error:
                portal.worker("start")
            self.assertEqual(error.exception.code, 18)
            portal.worker("start")
            self.assertEqual(enroll.call_count, 2)
