"""Create private daily agents. Accept secrets only on stdin and report status by exit code."""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
from urllib.error import HTTPError

import guest


HERE = Path(__file__).resolve().parent
SETTINGS = guest.STATE / "extra-workers/openrouter.env"
CONFIG = "WORKER_BASE=claude\nWORKER_NAME=openrouter\nPORTAL_MANAGED=1\n"
ROUTER = "multica-extra-openrouter-worker-1"
CLAUDE = "multica-vm-claude-1"


def run(*args, data="", timeout=20):
    return subprocess.run(args, input=data, text=True, capture_output=True,
                          check=True, timeout=timeout).stdout


def environment(provider, name, model, key):
    if (not re.fullmatch(r"[\w][\w .()-]{0,59}", name) or name != name.strip()
            or not re.fullmatch(r"[a-zA-Z0-9~][a-zA-Z0-9_./:~+-]{0,199}", model)
            or not re.fullmatch(r"[!-~]{12,2048}", key)):
        sys.exit(10)
    if provider == "anthropic" and key.startswith("sk-ant-") and model.startswith("claude-") and "/" not in model:
        return {"CLAUDE_CONFIG_DIR": "/home/worker/.claude-console", "ANTHROPIC_API_KEY": key}
    if provider == "openrouter" and key.startswith("sk-or-") and "/" in model and not model.endswith("/"):
        return {"ANTHROPIC_BASE_URL": "https://openrouter.ai/api", "ANTHROPIC_AUTH_TOKEN": key,
                "ANTHROPIC_API_KEY": ""}
    sys.exit(10)


def enroll():
    # Use one-off containers on the same home volume before starting the daemon.
    def cli(*args, data=""):
        return run("docker", "compose", "-p", "multica-extra-openrouter", "--env-file", str(SETTINGS),
                   "-f", str(HERE / "extra-worker.compose.yaml"), "run", "--rm", "-T", "--no-deps",
                   "--entrypoint", "multica", "worker", *args, data=data)

    try:
        cli("workspace", "list")
        return
    except subprocess.CalledProcessError:
        pass
    creds = json.loads((guest.STATE / "credentials.json").read_text())
    email = creds.get("email", guest.SETTINGS["email"])
    guest.api("/auth/send-code", body={"email": email})
    token = guest.api("/auth/verify-code", body={"email": email, "code": creds["code"]})["token"]
    space = next(w for w in guest.api("/api/workspaces", token)
                 if w["slug"] == guest.SETTINGS["workspace"]["slug"])
    pat = guest.api("/api/tokens/", token, {"name": "VM OpenRouter daemon", "expires_in_days": 90})["token"]
    cli("login", "--token", data=pat + "\n")
    cli("workspace", "switch", space["id"])


def worker(action):
    if not SETTINGS.exists():
        if action != "start":
            sys.exit(17)
        SETTINGS.parent.mkdir(mode=0o700, exist_ok=True)
        with SETTINGS.open("x") as f:
            f.write(CONFIG)
    if SETTINGS.read_text() != CONFIG:
        sys.exit(12)
    if action == "create":
        return
    try:
        if action == "start" and not run("docker", "ps", "-q", "--filter", f"name=^/{ROUTER}$").strip():
            enroll()
        run("bash", str(HERE / "extra-worker.sh"), action, "openrouter", "claude", timeout=35)
    except HTTPError as exc:
        sys.exit(18 if exc.code == 429 else 13)
    except (OSError, ValueError, KeyError, StopIteration, subprocess.SubprocessError):
        sys.exit(16 if action == "stop" else 13)


def cli(container, *args, data=""):
    return json.loads(run("docker", "exec", "-i", container, "multica", *args,
                          "--output", "json", data=data) or "null")


def runtime(container):
    # Several Claude daemons can be online. Never fall back to the first one.
    for _ in range(15):
        try:
            daemon = cli(container, "daemon", "status")["daemon_id"]
            for item in cli(container, "runtime", "list"):
                if (daemon and item["daemon_id"] == daemon and item["provider"] == "claude"
                        and not item.get("profile_id") and item["status"] == "online"):
                    return item["id"]
        except (subprocess.CalledProcessError, KeyError, ValueError, TypeError):
            pass
        time.sleep(1)
    sys.exit(14)


def main(request):
    action, provider = request["Action"], request["Provider"]
    if action in ("start", "stop") and provider == "openrouter":
        worker(action)
        if action == "start":
            runtime(ROUTER)
        return
    if action != "create":
        sys.exit(10)
    name, model = request["Name"], request["Model"]
    env = environment(provider, name, model, request["Key"])
    container = CLAUDE
    if provider == "openrouter":
        worker(action)
        container = ROUTER
    target = runtime(container)
    try:
        if any(a["name"].casefold() == name.casefold() for a in cli(container, "agent", "list")):
            sys.exit(11)
        cli(container, "agent", "create", "--name", name, "--runtime-id", target,
            "--model", model, "--permission-mode", "private", "--max-concurrent-tasks", "1",
            "--instructions", (guest.ROOT / "coordination-local.txt").read_text(),
            "--custom-env-stdin", data=json.dumps(env))
    except (OSError, ValueError, subprocess.SubprocessError):
        sys.exit(15)


if __name__ == "__main__":
    os.umask(0o077)
    main(json.load(sys.stdin))
