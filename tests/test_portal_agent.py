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
        settings = patch.object(portal, "WORKERS", Path(directory.name))
        settings.start()
        self.addCleanup(settings.stop)

    def test_create_only_on_matching_daemon(self):
        for provider, container, key, model in [
                ("anthropic", portal.CLAUDE, "sk-ant-test-only", "claude-haiku-4-5"),
                ("openrouter", "multica-extra-openrouter-worker-1", "sk-or-test-only", "~test/example:free")]:
            self.settings.write_text("WORKER_BASE=claude\nWORKER_NAME=openrouter\nPORTAL_MANAGED=1\n")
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
                portal.runtime(portal.CLAUDE)
            self.assertEqual(error.exception.code, 14)

    def test_throttled_enrollment_is_retryable(self):
        with patch.object(portal, "run", return_value=""), patch.object(portal, "enroll") as enroll:
            enroll.side_effect = [HTTPError("local", 429, "", {}, None), None]
            with self.assertRaises(SystemExit) as error:
                portal.worker("start")
            self.assertEqual(error.exception.code, 18)
            portal.worker("start")
            self.assertEqual(enroll.call_count, 2)

    def test_opencode_rebuilds_only_for_missing_or_changed_recipe(self):
        folder = self.settings.parent
        recipe = folder / "opencode.Dockerfile"
        recipe.write_text("FROM example:1\n")
        images = set()

        def docker(*args, **kwargs):
            if args[1] == "image":
                label = args[args.index("--filter") + 1].removeprefix("label=")
                return "image-id" if label in images else ""
            self.assertEqual(args[1], "build")
            self.assertEqual(kwargs["data"], recipe.read_text())
            images.add(args[args.index("--label") + 1])

        with patch.object(portal, "HERE", folder), patch.object(portal, "run", side_effect=docker) as run:
            portal.ensure_opencode()
            portal.ensure_opencode()
            recipe.write_text("FROM example:2\n")
            portal.ensure_opencode()
            self.assertEqual(len(images), 2)
            self.assertEqual(sum(call.args[1] == "build" for call in run.call_args_list), 2)

    def test_opencode_build_failure_does_not_enroll(self):
        with patch.object(portal, "run", side_effect=["", "", subprocess.CalledProcessError(1, "build")]), \
                patch.object(portal, "enroll") as enroll:
            with self.assertRaises(SystemExit) as error:
                portal.worker("start", "custom-test", "opencode")
            self.assertEqual(error.exception.code, 20)
            enroll.assert_not_called()

    def test_custom_worker_identity_and_optional_key(self):
        req = dict(Provider="custom", Worker="local-ai", Harness="opencode")
        with patch.object(portal, "run", return_value=""), patch.object(portal, "ensure_opencode"), \
                patch.object(portal, "enroll"), patch.object(portal, "runtime", return_value="id") as runtime:
            portal.main(dict(Action="start", **req))
            runtime.assert_called_with("multica-extra-custom-local-ai-worker-1", "opencode")
            with self.assertRaises(SystemExit) as error:
                portal.worker("start", "custom-local-ai", "claude")
            self.assertEqual(error.exception.code, 12)
            with patch.object(portal, "cli", side_effect=[[], {}]) as cli:
                portal.main(dict(Action="create", Name="Local", Endpoint="http://local.example/v1/",
                                 Model="test/model:8b", Key="", **req))
            self.assertIn("gateway/test/model:8b", cli.call_args.args)
            env = json.loads(cli.call_args.kwargs["data"])
            self.assertEqual(env["CUSTOM_API_KEY"], "")
            provider = json.loads(env["OPENCODE_CONFIG_CONTENT"])["provider"]["gateway"]
            self.assertEqual(provider["options"]["baseURL"], "http://local.example/v1")
            self.assertIn("test/model:8b", provider["models"])

    def test_custom_secrets_and_validation(self):
        with self.assertRaises(SystemExit) as error:
            portal.environment("custom", "Test", "example", "", "claude", "https://example.org")
        self.assertEqual(error.exception.code, 21)
        for harness in ("claude", "opencode"):
            env = portal.environment("custom", "Test", "example", "synthetic", harness, "https://example.org")
            self.assertIn("synthetic", env.values())
            self.assertNotIn("synthetic", env.get("OPENCODE_CONFIG_CONTENT", ""))
            for endpoint in ("https://user:password@host", "https://host?token=key", "file:///tmp/test",
                             "http://host", "https://host:65536", "https://host/{file:foo}"):
                with self.assertRaises(SystemExit):
                    portal.environment("custom", "Test", "example", "synthetic", harness, endpoint)
        for name in ("../../test", "custom-../other", "custom-", "custom-user;id"):
            with self.assertRaises(SystemExit):
                portal.worker("start", name, "opencode")
