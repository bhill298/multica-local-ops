# Local Multica on Windows

Run Multica in an Ubuntu Hyper-V VM and use it from Windows. The **Daily workspace** runs projects in Codex, Claude and Agy containers. **VM administration** gives a separate agent full access to Ubuntu, including worker files and sign-ins.

## Install

You'll need Hyper-V, PowerShell 7.3+, the Windows OpenSSH client and Docker Desktop running Linux containers. See [VM requirements and sizing](hyperv/README.md) before installing.

```powershell
./install.ps1 -HyperV
```

Choose which providers to sign in to, or press Enter to do it later. To see the dashboard links and sign-in details again, run `./hyperv/Connect-Guest.ps1 -Action QuickStart`.

Open [Multica dashboards](http://multica.lan) and choose **Manage installation** to start, stop or update the VM. The Windows portal stays available while Ubuntu is off. For an existing VM, use [Update and restore](docs/update-multica.md).

- **Shared PC**. Add `-RequireManagementKey` to require [browser pairing](hyperv/README.md#windows-management). Otherwise any local browser can manage the installation.
- **HTTPS**. Add `-Https` to serve the Windows portal over HTTPS on port 8443. Set `-WebPort` to change it. See [certificates and reverse proxies](docs/manual-https.md#windows-portal-tls).
- **Remote management**. Enable [LAN access](hyperv/README.md#optional-lan-access) and HTTPS, then run `./hyperv/Set-ManagementPassword.ps1` on Windows. You can [renew subscriptions and restart the VM](hyperv/README.md#remote-management-password) from your phone over a VPN.

For additional accounts, see [dashboard logins](hyperv/README.md#dashboard-accounts). If you're maintaining the older Windows deployment, skip to [native setup](#earlier-native-windows-installation).

## What runs where

Docker Desktop builds the install media. Once setup finishes you can close Docker Desktop. Ubuntu runs the dashboards, databases and workers.

```mermaid
flowchart TB
    subgraph win["Windows host · Docker Desktop builds install media"]
        portal["Browser → local portal<br/>Landing page and management"]
        portal --> relay["SSH dashboard forwards"]
        portal --> power["Power and updates<br/>Boot, network and checkpoint tasks"]
        drive["Explorer drive Z:"]
    end
    subgraph vm["Ubuntu Server on Hyper-V"]
        subgraph engine["Ubuntu Docker Engine"]
            subgraph daily["Daily Multica instance"]
                dw["Daily web"] --> da["Daily API and queue"] --> db["Daily PostgreSQL"]
                workers["3 worker containers<br/>Codex · Claude · Agy"] --> da
                extra["Optional extra worker<br/>Own home and daemon"] --> da
            end
            subgraph admin["Admin Multica instance"]
                aw["Admin web"] --> aa["Admin API and queue"] --> ab["Admin PostgreSQL"]
            end
        end
        root["VM Admin daemon<br/>systemd + sudo"] --> aa
        files["Guest project files<br/>input and exchange"]
        workers --> files
    end
    relay --> dw
    relay --> aw
    power -.-> vm
    drive <-->|encrypted SMB| files
```

The VM can take jobs before Windows sign-in. Signing in starts the portal, forwards the dashboards and reconnects the project drive.

Windows connects to files *stored in the VM*. From Explorer you can write
to both folders. Daily workers can read `/project/input` and can create,
edit or delete files in `/project/exchange`. Each worker has its own
provider home, container-local sudo and, by default, `/dev/kvm`. They have
no mount of the Windows filesystem, guest root or Docker socket. VM Admin
has sudo on Ubuntu and can read all those provider homes and change Docker.
Windows enforces the VM network rules, including the host and LAN blocks.
Public internet access is allowed, so treat anything a worker can read,
including its own login, as data it could send out. See the [VM isolation
and recovery notes](hyperv/README.md#boot-isolation-and-recovery).

## Give the team work

The daily dashboard starts with eight agents on three provider workers.
Give **Mika** an outcome. Mika delegates to **Code Lead** or **Research
Lead**. The leads can assign **Builder** or **Researcher** and ask
**Reviewer** to check the result. Those six roles share the Codex
container. **Claude Worker** and **Agy Flash Worker** use their respective
containers. You can also assign work directly. For a goal that should
keep moving while you're away, this command registers a recovery timer
before dispatching the first run:

```powershell
./new-goal.ps1 -HyperV -Title "Review the project" -OutcomeFile ./outcome.txt
```

Use the daily dashboard to check progress or send a correction. Workers can share files through the exchange folder. The admin instance has its own database, queue and credentials.


For [Claude Platform, OpenRouter or custom endpoints](docs/extra-workers.md#add-an-api-agent-from-the-browser),
unlock **Manage installation** over HTTPS. Claude Platform uses the existing
Claude container. You can create a separate OpenRouter worker there and
add private agents to the daily workspace. Custom endpoints default to
OpenCode in a named container. [LAN servers need a Windows network exception](docs/extra-workers.md#allow-a-lan-endpoint).
To set a management password
during setup, use `./install.ps1 -HyperV -Https -SetManagementPassword`.

To add an agent directly in Multica, select its runtime in the dashboard and set its model and
instructions. An agent using an API key on an existing provider runs in
that same worker, alongside any subscription-backed agents assigned to it.
A compatible endpoint may also need CLI-specific settings. A different CLI
needs an installed, registered runtime. Adding an agent or a key alone
doesn't provision a container. For a separate home or a custom executable,
use the [extra worker helper](docs/extra-workers.md). The same guide shows
how to register a Python gateway on either a daily worker or the Ubuntu
admin daemon. **Manage installation** lists agents from both workspaces,
their assigned runtimes and their current status. Agents sharing a worker also share its home
and filesystem permissions. Multica stores agent environment values,
including keys entered there, in its database in plaintext.

For installer defaults see [role instructions](config/roles.json),
[models and timers](config/settings.json) and the [coordination
instructions](coordination-local.txt). The VM guide covers [provider sign-in
and renewal](hyperv/README.md#sign-in-or-renew-a-provider-from-windows) and
[custom endpoints and keys](hyperv/README.md#other-model-endpoints-and-api-keys).
See the [repository guide](docs/repository-guide.md) for dependencies, maintenance and testing.

## Earlier native Windows installation

The remaining setup and login instructions below apply to native Windows workers.

Start with these installed:

- Windows, PowerShell 7.2 or later, Git and Go 1.24 or later. Go's toolchain
  support downloads the upstream-required Go 1.26.9 when needed.
- Docker Desktop running Linux containers, with Docker Compose available.
- Native Codex CLI on PATH, signed in normally. If needed, run `codex login`.
  Provider sign-in is separate from signing in to the local Multica website.

Clone this repository or extract its ZIP, review
[config/settings.json](config/settings.json), then run:

```powershell
pwsh -NoProfile -File .\install.ps1
```

Set `-SettingsFile` to use different accounts or models. Keep credentials out of that file. The native installer builds the CLI and supervisor, starts Docker services, creates six agents and registers a scheduled task. It runs at sign-in and once a minute.

The first fetch/build can take several minutes. Repeat installs keep the same
database, uploads, workspace, team IDs and secrets. They leave existing agent
instructions and custom arguments alone. The installer refuses to interrupt
active work or silently replace an existing installation. Interrupted fresh
workspace creation is recorded so setup can continue with the same settings.

### Browser login

Open [Local Work](http://localhost:43130/local-work/chat). On the login screen:

1. Enter `orchestration-trial@example.test` and request a code.
2. Enter `888888`. You do not need to receive an email.

Anyone who can reach the service and knows this code can sign in. Keep both published ports on `127.0.0.1`. Do not expose this setup through a public port or tunnel. The browser can expire a session before the server token expires. The local CLI uses a separate, renewable 90-day personal access token (PAT).

### Use and manage it

In Chat, use + to start a conversation with Mika. Give it an outcome and an
authorized project folder. Attach
the folder as a project resource. Project leads delegate to Builder or Researcher,
with Reviewer available for independent review. See [settings](config/settings.json) for model defaults.

To schedule progress checks for an unattended goal, run

```powershell
.\new-goal.ps1 -Title 'My outcome' -OutcomeFile .\outcome.txt -ProjectId '<project UUID>'
```

The timer checks progress every ten minutes for up to eight hours (48 checks). It doesn't cap provider spending. See [operating notes](docs/operating-notes.md).

```powershell
.\manage.ps1 -Action Status
.\manage.ps1 -Action Backup
.\manage.ps1 -Action Stop
.\manage.ps1 -Action Start
```

Stop refuses active work. Backup writes a PostgreSQL archive, uploads archive and
private configuration copies; avoid editing uploads during the backup. A full
disaster restore has not been tested. Keep backups private.

The default installed locations are:

| Location | Contents |
| --- | --- |
| `~/.multica/local-ops` | Private `.env`, setup manifest, helpers, assets, source checkout, build cache, logs and backups |
| `~/.multica/stock-runtime/bin` | Stock CLI and GUI-subsystem supervisor executable |
| `~/.multica/workspaces-local` | Native agent work directories and session data |
| `~/.multica/profiles/orchestration-trial-20261024` | Normal Multica CLI profile and authentication |
| Docker volumes | PostgreSQL data and uploaded files; names recorded in the setup manifest |

Keep Docker Desktop running for the native installation. The supervisor resumes after Windows sign-in. To upgrade Multica, update the pinned versions and retest. Recheck provider settings after CLI updates.

### Existing installations

To adopt an existing native stack, substitute its Compose project name below. Check your backups first and avoid running two stacks on the same ports.

```powershell
pwsh -NoProfile -File .\install.ps1 -AdoptExisting -AdoptComposeProject orchestration-trial-multica -RenewLocalAuth
```

Adoption backs up the database, preserves the existing named data volumes and
JWT signing secret, recreates containers from this repo's configuration,
preserves team IDs/instructions, and replaces the idle native daemon. The renewal
switch uses a new ordinary local login and PAT; it does not copy provider
credentials. Review this mode before using it on a live install.

### Maintenance

- [Docker backup and recovery](docs/docker-recovery-2026-11-20.md)
- [Disk maintenance](docs/disk-maintenance.md)
- [Cleanup](docs/cleanup.md)
- [Access and permissions](docs/security-posture.md)
- [Adding tools](docs/tools.md)

## Development

See [dependencies](docs/repository-guide.md#dependencies-and-upstream-compatibility), the [testing guide](docs/testing-guide.md) and [test results](docs/findings.md). The [historical reports](docs/history/README.md) cover earlier versions.

```powershell
go test ./...
go vet ./...
node --test ./tests/office-fixture.test.mjs
pwsh -NoProfile -File .\tests\installer.tests.ps1 -Docker
pwsh -NoProfile -File .\tests\disk-maintenance.tests.ps1
```
