"""Run one interactive provider login. Only the challenge crosses SSH."""
import json
import os
from pathlib import Path
import re
import select
import signal
import struct
import subprocess
import sys
import tempfile
import time

from provider_auth_cache import cache_path, install_login, login_fields


def challenge(provider, text):
    if provider == "codex":
        code = re.search(r"(?m)^\s*([A-Z0-9]{4}-[A-Z0-9]{4,6})\s*$", text)
        if code and "https://auth.openai.com/codex/device" in text:
            return {"url": "https://auth.openai.com/codex/device", "code": code[1]}
    elif provider == "claude":
        url = re.search(r"https://(?:claude\.com|claude\.ai)/[^\s\x07\x1b]+", text)
        if url and "Paste code" in text:
            return {"url": url[0]}
    else:
        # The TUI wraps visible text. Its terminal hyperlink has the full URL.
        url = re.search(r"https://accounts\.google\.com/[^\s\x07\x1b]+(?=\x07|\x1b\\)", text)
        if url and "authorization code" in text.lower():
            return {"url": url[0]}


def login(provider, home):
    import fcntl
    import pty
    import termios

    tools = Path("/opt/multica-owner-bin")
    commands = {
        "codex": [tools / "codex", "login", "--device-auth"],
        "claude": [tools / "providers/claude/claude", "auth", "login", "--claudeai"],
        "agy": [tools / "providers/agy/agy", "--model", "gemini-3.8-flash-low"],
    }
    if not commands[provider][0].is_file():
        # Optional CLIs may be absent when initial sign-in was skipped.
        subprocess.run(["sudo", "-n", "python3", "-B", "-c",
                        "import admin_provider,sys; admin_provider.install_tool(sys.argv[1])",
                        provider], cwd=Path(__file__).parent, check=True, timeout=45,
                       stdout=subprocess.DEVNULL)
    env = {"HOME": str(home), "PATH": "/usr/bin:/bin", "TERM": "xterm-256color",
           "NO_COLOR": "1", "BROWSER": "false", "SSH_CONNECTION": os.getenv("SSH_CONNECTION", "")}
    master, slave = pty.openpty()
    fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 60, 500, 0, 0))
    proc = subprocess.Popen(commands[provider], cwd=home, env=env, stdin=slave, stdout=slave,
                            stderr=slave, start_new_session=True)
    os.close(slave)
    deadline = time.monotonic() + 900
    selected = sent = submitted = False
    data = b""
    try:
        while time.monotonic() < deadline:
            if sent and (provider == "codex" or submitted):
                path = cache_path(home, provider)
                if path.is_file():
                    try:
                        return login_fields(provider, json.loads(path.read_text()))
                    except ValueError:
                        # A CLI can create the file before finishing the write.
                        pass
            if proc.poll() is not None:
                break
            ready, _, _ = select.select([master, sys.stdin], [], [], 0.25)
            if sys.stdin in ready:
                code = sys.stdin.readline(4096).strip()
                if not code or not sent or submitted or provider == "codex":
                    return None
                if not re.fullmatch(r"[a-zA-Z0-9._~+/#%=-]{1,2048}", code):
                    return None
                os.write(master, code.encode() + b"\r")
                submitted = True
            if master in ready:
                try:
                    chunk = os.read(master, 16384)
                except OSError:
                    chunk = b""
                if not chunk:
                    proc.wait(timeout=3)
                    continue
                if sent:
                    continue
                data = (data + chunk)[-65536:]
                text = re.sub(r"\x1b\[[0-9;?<>:]*[A-Za-z~]", "", data.decode(errors="replace"))
                if provider == "agy" and not selected and "Google OAuth" in text:
                    os.write(master, b"\r")
                    selected = True
                info = challenge(provider, text)
                if info:
                    print(json.dumps(info), flush=True)
                    sent = True
    finally:
        os.close(master)
        if proc.poll() is None:
            os.killpg(proc.pid, signal.SIGKILL)
        proc.wait()
    return None


def main(provider):
    # Use a clean profile so opening or cancelling a login cannot clear the
    # active one. Transfer only the provider fields used by the existing helper.
    with tempfile.TemporaryDirectory() as directory:
        credentials = login(provider, Path(directory))
    if not credentials:
        sys.exit(1)
    path = cache_path(Path.home(), provider)
    previous = json.loads(path.read_text()) if path.exists() else None
    install_login(Path.home(), provider, credentials)
    try:
        subprocess.run(["sudo", "-n", "bash", str(Path(__file__).with_name("provider-auth.sh")),
                        "copy", provider], stdout=subprocess.DEVNULL, check=True, timeout=45)
    except (OSError, subprocess.SubprocessError):
        if previous is None:
            path.unlink(missing_ok=True)
        else:
            install_login(Path.home(), provider, previous)
        raise


if __name__ == "__main__":
    main(sys.argv[1])
