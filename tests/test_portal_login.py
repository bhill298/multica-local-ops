import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


helpers = Path(__file__).resolve().parents[1] / "hyperv"
sys.path.insert(0, str(helpers))
spec = importlib.util.spec_from_file_location("portal_login", helpers / "portal-login.py")
portal = importlib.util.module_from_spec(spec)
spec.loader.exec_module(portal)


class PortalLoginTests(unittest.TestCase):
    def test_challenge_formats(self):
        for code in ("AAAA-1234", "AAAA-12345"):
            prompt = f"https://auth.openai.com/codex/device\n  {code}\n"
            self.assertEqual(portal.challenge("codex", prompt)["code"], code)
        for name, host, prompt in (("claude", "claude.com", "Paste code"),
                                   ("agy", "accounts.google.com", "authorization code")):
            link = f"https://{host}/oauth?state=test"
            text = f"\x1b]8;;{link}\x07{link[:16]}\n{prompt}"
            self.assertEqual(portal.challenge(name, text), {"url": link})

    def test_failed_copy_restores_existing_login(self):
        def account(label):
            return {"auth_mode": "chatgpt", "tokens": dict.fromkeys(
                ["access_token", "refresh_token", "id_token"], label)}

        with tempfile.TemporaryDirectory() as tmp, patch.object(Path, "home", return_value=Path(tmp)):
            portal.install_login(Path(tmp), "codex", account("old"))
            path = portal.cache_path(Path(tmp), "codex")
            previous = path.read_bytes()
            with patch.object(portal, "login", return_value=account("replacement")), \
                    patch.object(subprocess, "run", side_effect=subprocess.CalledProcessError(1, "copy")):
                with self.assertRaises(subprocess.CalledProcessError):
                    portal.main("codex")
            self.assertEqual(json.loads(path.read_bytes()), json.loads(previous))
