"""Create private daily agents. Accept secrets only on stdin and report status by exit code."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import tempfile
from urllib.error import HTTPError
from urllib.parse import urlsplit

import guest


HERE = Path(__file__).resolve().parent
WORKERS = guest.STATE / "extra-workers"
CLAUDE = "multica-vm-claude-1"


def run(*args, data="", timeout=20):
    return subprocess.run(args, input=data, text=True, capture_output=True,
                          check=True, timeout=timeout).stdout


def environment(provider, name, model, key, harness="claude", endpoint=""):
    if (not re.fullmatch(r"[\w][\w .()-]{0,59}", name) or name != name.strip()
            or not re.fullmatch(r"[a-zA-Z0-9~][a-zA-Z0-9_./:~+-]{0,199}", model)
            or not re.fullmatch(r"[!-~]{0,2048}", key)):
        sys.exit(10)
    if provider == "custom":
        try:
            url = urlsplit(endpoint)
            if (not re.fullmatch(r"https?://[A-Za-z0-9.\-:\[\]]+[/A-Za-z0-9_.~%+-]*", endpoint)
                    or not url.hostname or url.username or url.query or url.fragment or url.port == 0
                    or len(endpoint) > 1024 or (key and url.scheme != "https")):
                sys.exit(19)
        except ValueError:
            sys.exit(19)
        endpoint = endpoint.rstrip("/")
        if harness == "claude":
            if not key:
                sys.exit(21)
            return {"ANTHROPIC_BASE_URL": endpoint, "ANTHROPIC_AUTH_TOKEN": key, "ANTHROPIC_API_KEY": ""}
        if harness != "opencode":
            sys.exit(10)
        # OpenCode loads this per process. Keep the key in a separate
        # variable so rotating it never requires editing the model definition.
        gateway = {"npm": "@ai-sdk/openai-compatible", "name": "Gateway",
                   "options": {"baseURL": endpoint, "apiKey": "{env:CUSTOM_API_KEY}"},
                   "models": {model: {"name": model, "tool_call": True}}}
        config = {"enabled_providers": ["gateway"], "provider": {"gateway": gateway}}
        return {"OPENCODE_CONFIG_CONTENT": json.dumps(config), "CUSTOM_API_KEY": key}
    if len(key) < 12:
        sys.exit(10)
    if provider == "anthropic" and key.startswith("sk-ant-") and model.startswith("claude-") and "/" not in model:
        return {"CLAUDE_CONFIG_DIR": "/home/worker/.claude-console", "ANTHROPIC_API_KEY": key}
    if provider == "openrouter" and key.startswith("sk-or-") and "/" in model and not model.endswith("/"):
        return {"ANTHROPIC_BASE_URL": "https://openrouter.ai/api", "ANTHROPIC_AUTH_TOKEN": key,
                "ANTHROPIC_API_KEY": ""}
    sys.exit(10)


def enroll(name, settings):
    # Use one-off containers on the same home volume before starting the daemon.
    def cli(*args, data=""):
        return run("docker", "compose", "-p", f"multica-extra-{name}", "--env-file", str(settings),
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
    label = "OpenRouter" if name == "openrouter" else name
    pat = guest.api("/api/tokens/", token, {"name": f"VM {label} daemon", "expires_in_days": 90})["token"]
    cli("login", "--token", data=pat + "\n")
    cli("workspace", "switch", space["id"])


def ensure_opencode():
    image = "multica-local/opencode:vm"
    try:
        recipe = (HERE / "opencode.Dockerfile").read_text()
        label = "local.multica.opencode-recipe=" + hashlib.sha256(recipe.encode()).hexdigest()
        if run("docker", "image", "ls", "-q", "--filter", "label=" + label, image).strip():
            return
        with tempfile.TemporaryDirectory() as context:
            run("docker", "build", "--label", label, "-t", image, "-f", "-", context,
                data=recipe, timeout=240)
    except (OSError, subprocess.SubprocessError):
        sys.exit(20)


def worker(action, name="openrouter", harness="claude"):
    if (not re.fullmatch(r"openrouter|custom-[a-z][a-z0-9-]{0,32}", name)
            or harness not in ("claude", "opencode")):
        sys.exit(10)
    container = f"multica-extra-{name}-worker-1"
    settings = WORKERS / (name + ".env")
    config = f"WORKER_BASE={harness}\nWORKER_NAME={name}\nPORTAL_MANAGED=1\n"
    if not settings.exists():
        if action != "start":
            sys.exit(17)
        WORKERS.mkdir(mode=0o700, exist_ok=True)
        with settings.open("x") as f:
            f.write(config)
    if settings.read_text() != config:
        sys.exit(12)
    if action == "create":
        return container
    try:
        if action == "start" and not run("docker", "ps", "-q", "--filter", f"name=^/{container}$").strip():
            if harness == "opencode":
                ensure_opencode()
            enroll(name, settings)
        run("bash", str(HERE / "extra-worker.sh"), action, name, timeout=35)
        return container
    except HTTPError as exc:
        sys.exit(18 if exc.code == 429 else 13)
    except (OSError, ValueError, KeyError, StopIteration, subprocess.SubprocessError):
        sys.exit(16 if action == "stop" else 13)


def cli(container, *args, data=""):
    return json.loads(run("docker", "exec", "-i", container, "multica", *args,
                          "--output", "json", data=data) or "null")


def runtime(container, harness="claude"):
    # Several Claude daemons can be online. Never fall back to the first one.
    for _ in range(15):
        try:
            daemon = cli(container, "daemon", "status")["daemon_id"]
            for item in cli(container, "runtime", "list"):
                if (daemon and item["daemon_id"] == daemon and item["provider"] == harness
                        and not item.get("profile_id") and item["status"] == "online"):
                    return item["id"]
        except (subprocess.CalledProcessError, KeyError, ValueError, TypeError):
            pass
        time.sleep(1)
    sys.exit(14)


def main(request):
    action, provider = request["Action"], request["Provider"]
    custom = provider == "custom"
    harness = request["Harness"] if custom else "claude"
    worker_name = "custom-" + request["Worker"] if custom else "openrouter"
    if action in ("start", "stop") and provider in ("openrouter", "custom"):
        container = worker(action, worker_name, harness)
        if action == "start":
            runtime(container, harness)
        return
    if action != "create":
        sys.exit(10)
    name, model = request["Name"], request["Model"]
    env = environment(provider, name, model, request["Key"], harness, request.get("Endpoint", ""))
    container = CLAUDE
    if provider in ("openrouter", "custom"):
        container = worker(action, worker_name, harness)
    if harness == "opencode":
        model = "gateway/" + model
    target = runtime(container, harness)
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
