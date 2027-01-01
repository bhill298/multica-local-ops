# Run an extra Multica worker

A base URL or API key in the agent editor configures the program on the
selected runtime. For example, two agents can use different gateways on the
same Codex worker. Create an extra worker when you want a separate home,
login or executable. It gets its own Docker container, volume and Multica
daemon in Ubuntu. Stock Multica handles enrollment, agents, keys and custom
runtime profiles. The installer creates no extra workers by default.

## Add an API agent from the browser

For a fresh install with no subscription prompts, run
`./install.ps1 -HyperV -Https -SetManagementPassword -SkipProviderLogin`.
Set the management password when prompted. For an older deployment, see
[remote management setup](../hyperv/README.md#remote-management-password).

Open **Manage installation** over HTTPS and unlock it. The controls create
private agents in **Daily workspace**. They leave VM administration and
existing subscription logins alone. Use a limited key. Multica stores
agent environment variables in plaintext in its database and backups.

### Claude Platform credits

1. Under **Add a daily agent**, choose **Claude Platform**.
2. Enter a unique name, a model ID such as `claude-haiku-4-5` and a Claude
   Console API key starting with `sk-ant-`. Choose **Create private agent**.
3. Open **Daily workspace → Agents** to edit the instructions or run a task.
   Runs use API credits. Creation makes no model call and cannot confirm billing.

The agent uses Claude Code in the existing Claude container with
`ANTHROPIC_API_KEY` and `CLAUDE_CONFIG_DIR=/home/worker/.claude-console`.
It shares the container's filesystem with subscription agents. The portal's
**Sign in to Claude** button is for subscriptions. The separate Anthropic
`ant auth login` flow isn't part of this setup.

### OpenRouter

1. Select **OpenRouter**, then **Create or start worker**. The portal
   creates a separate container, home and daily Multica daemon named
   `extra-openrouter`. If you just signed in to the daily dashboard, Multica
   may rate-limit enrollment. Wait a minute and try again.
2. Supply a unique name, the
   full model ID from OpenRouter (including any `:free` suffix) and an
   `sk-or-` key. Choose **Create private agent**.
3. Open **Daily workspace → Agents**. Multica lists the runtime as Claude
   because [Claude Code](https://openrouter.ai/docs/cookbook/coding-agents/claude-code-integration)
   runs the agent. All agents created here for OpenRouter share this worker.

Choose a text model that supports tool calls. OpenRouter's
[`GET /api/v1/models/user`](https://openrouter.ai/docs/api/api-reference/models/list-models-filtered-by-user-provider-preferences-privacy-settings-and-guardrails)
filters the catalog using account preferences, privacy settings and guardrails.
The portal accepts a model ID directly. Listing a model doesn't guarantee
that it can handle Claude Code's tools, context size or request format.

The agent gets `ANTHROPIC_BASE_URL=https://openrouter.ai/api`,
`ANTHROPIC_AUTH_TOKEN` containing the OpenRouter key and an empty
`ANTHROPIC_API_KEY`. To rotate either provider's key, edit the matching
variable in **Agents → select the agent → Settings → Environment**.

Enrollment uses a separate 90-day daily
personal access token named `VM OpenRouter daemon`. Stop and start the
worker to renew an expired login. The token carries daily account permissions.
The container separates files and processes, but shares the daily workspace,
project folders and network. Treat workers with access to that account as
trusted. See [removal](#stop-update-or-remove) for permanent cleanup. Use
`openrouter` as the worker name. The portal won't adopt an existing manual
worker of that name.

### Custom endpoints

1. Select **Custom endpoint**. Keep **OpenCode** for OpenAI-compatible
   Chat Completions. Choose **Claude Code** for Anthropic Messages.
2. Enter a worker name such as `local-ai` and choose **Create or start worker**.
   The first build downloads [OpenCode 2.7.0](https://github.com/anomalyco/opencode/releases/tag/v2.7.0)
   from GitHub and verifies the archive's SHA-256 checksum.
   Give it a few minutes. If a reverse proxy times out, check the worker
   status and retry with the same name. The [nginx example](examples/multica-https-upstream.conf)
   allows five minutes.
3. Enter the base URL, a unique agent name and the exact model ID from the
   server. Use a model that streams text and supports tools. OpenCode lets
   you leave the key blank for an unauthenticated server. Claude Code
   requires a bearer token. Enter keys only over HTTPS.
4. Choose **Create private agent**. Creating the agent doesn't contact the
   model server. Run a small issue from **Daily workspace** to check access.

| Harness | Example base URL | Request path | Key variable |
| --- | --- | --- | --- |
| OpenCode | `https://inference.example/v1` | `/v1/chat/completions` | `CUSTOM_API_KEY` |
| Claude Code | `https://inference.example` | `/v1/messages` | `ANTHROPIC_AUTH_TOKEN` |

The portal generates OpenCode's provider and model definition in
`OPENCODE_CONFIG_CONTENT`. Enter `vendor/model` in the form. Multica stores
`gateway/vendor/model` and the server receives `vendor/model`. No catalog
import or JSON editing is required. Add another agent on the same worker
for another model. For OpenRouter through OpenCode, use the custom base
`https://openrouter.ai/api/v1` with the OpenRouter model ID and key.
The dedicated OpenRouter option uses Claude Code.

OpenCode 2.7.0 accepts the same inline configuration as 1.19.6. Keep your
existing agents, model IDs and keys. The [compatibility tests](testing-guide.md#custom-endpoints-and-extra-worker-upgrades)
covered tool calls and session migration. They didn't cover custom MCP
servers. Test those separately before relying on them.

Each name maps to one container and harness. Reuse the name and harness to
stop or restart it. For PowerShell removal use `custom-local-ai` as the
worker name. The dashboard machine name is `extra-custom-local-ai`.
As with OpenRouter, the container has daily account access. Use different
names for separate homes and keep shared projects free of secrets.

### Refresh OpenCode on an existing VM

With Ubuntu running, run `./hyperv/Install-Portal.ps1` from the updated
checkout on Windows. This refreshes the portal and its guest helpers.
Finish active tasks, then use **Stop worker** and **Create or start worker**
for each OpenCode worker. Keep the same name and harness so Docker reuses
its home. The first start rebuilds an outdated image. Subsequent starts
reuse the image until the [Dockerfile](../hyperv/opencode.Dockerfile)
changes. A Multica release update alone keeps the installed OpenCode version.

To verify the version, open the worker shell and run `opencode --version`.
For a worker named `local-ai`, open its shell from Windows with
`./hyperv/Connect-Guest.ps1 -Action ExtraWorker -WorkerName custom-local-ai -WorkerAction Shell`.

### Allow a LAN endpoint

By default the VM blocks LAN connections even when DNS works. The portal
doesn't change Windows network policy. If you need a LAN server, prefer a
dedicated IP or port. **This exception lets every process in the VM reach
that IP and port**, including other virtual hosts on a shared reverse proxy.
It can't restrict access by hostname, URL path or worker. Keep the rest of
the LAN blocked.

In administrator PowerShell, replace the example IPv4 address and TCP port
with the server's reserved LAN address and listening port. Use the proxy
address if the hostname resolves to a proxy. Check that weight 63000 is free.

```powershell
$nic = Get-VMNetworkAdapter -VMName Multica-Ubuntu
$ip = '192.0.2.50'
$port = 443
if (Get-VMNetworkAdapterExtendedAcl -VMNetworkAdapter $nic | Where-Object Weight -eq 63000) {
    throw 'Weight 63000 is already in use.'
}
Add-VMNetworkAdapterExtendedAcl -VMNetworkAdapter $nic -Direction Outbound `
    -Action Allow -Protocol TCP -RemoteIPAddress "$ip/32" -RemotePort $port -Weight 63000
```

The [higher weight](https://learn.microsoft.com/en-us/powershell/module/hyper-v/add-vmnetworkadapterextendedacl)
takes precedence over the private network denies. Test from the worker
with `./hyperv/Connect-Guest.ps1 -Action ExtraWorker -WorkerName custom-local-ai -WorkerAction Shell`,
then `curl -fsS https://inference.example/v1/models`. Use a certificate
trusted inside Ubuntu. Test the configured hostname so TLS still validates.

The boot task rebuilds the adapter rules when the gateway or blocked
routes change. Recheck the exception after network changes and reapply it
if missing. To revoke it, use the same variables and verify the selected rule.

```powershell
$rule = Get-VMNetworkAdapterExtendedAcl -VMNetworkAdapter $nic |
    Where-Object Weight -eq 63000
$rule | Format-List
$rule | Remove-VMNetworkAdapterExtendedAcl -Confirm
```

## Create and enroll from PowerShell

From PowerShell in this checkout:

```powershell
$worker = @{Action='ExtraWorker'; WorkerName='gateway'}
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Create -Provider codex
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Shell
```

Choose `codex`, `claude` or `agy` for the base image and installed tools.
From the **daily** dashboard, create a personal access token for this worker.
In its Linux shell, run `multica login --token` and paste the token at the
prompt. Check `multica workspace list` and use `multica workspace switch
<workspace-id>` if needed. This token connects the daemon to Multica. A
model API key belongs in the agent's provider configuration. Exit the shell
and start the worker:

```powershell
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Start
```

Create an agent in the daily dashboard. Select the runtime on the machine
named `extra-gateway`. Set its model, instructions and any provider-specific
environment variables or arguments there. The provider CLI still has to
support the endpoint and protocol. Multica stores agent environment values
in its database in plaintext. **Manage installation** shows agents, runtimes
and containers from the two workspaces.

## Use a Python script with LiteLLM

The [example](../hyperv/examples/litellm-worker.py) sends one text request
to an OpenAI-compatible Chat Completions endpoint. It reads Multica's input
on stdin, retrieves the assigned issue title and description through the
stock CLI when available, and returns text to the run. It implements the
single-turn part of the Claude stream-JSON protocol and requires neither a
Claude subscription nor the Claude executable. It has no tool loop, chat
history, streaming or usage accounting. Use a full provider CLI for those
features. Your own script can use any protocol family stock Multica supports.

Open the **running** worker's shell again. Install the example in the
persistent home, then register a machine-bound profile:

```sh
mkdir -p ~/.local/bin
install -m 700 /opt/examples/litellm-worker.py ~/.local/bin/gateway-text
multica runtime profile create --display-name GatewayText --protocol-family claude --command-name gateway-text
multica runtime profile set-path <profile-id> --path "$HOME/.local/bin/gateway-text"
exit
```

Use the profile ID from the create command. From Windows, run the worker
helper with `-WorkerAction Stop` and then `-WorkerAction Start`. In the daily
agent editor select **GatewayText** on **extra-gateway**, and set these
environment variables:

| Variable | Value |
| --- | --- |
| `GATEWAY_BASE_URL` | Your gateway's API base, including `/v1` if required |
| `GATEWAY_MODEL` | Model or alias configured in LiteLLM |
| `GATEWAY_API_KEY` | A key issued for this agent |

Set the agent model to the same alias for clarity. The example reads
`GATEWAY_MODEL` for its request. With the stock Codex or Claude CLI you
would use that CLI's own endpoint and key settings instead.

A gateway in another container can join the Ubuntu Docker network
`multica-vm_web`, e.g. with the network alias `litellm`. The daily worker
can then use `http://litellm:4000/v1` without publishing a Windows port.
That network also contains the daily web and API and any other extra
workers. Use authentication on the gateway. For a remote gateway use HTTPS.
Loopback inside the worker reaches only that container. Host and LAN blocks
still apply to a gateway running on Windows. This helper leaves those
rules in place and does not install LiteLLM.

## Use a custom executable on the Ubuntu admin daemon

A profile attached to the admin daemon runs directly on Ubuntu with the
admin user's sudo access. Add it from the **admin** workspace and create a
separate admin agent for it. The built-in VM Admin agent can keep using Codex.
From Windows, open `./hyperv/Connect-Guest.ps1 -Action Shell`, then run:

```sh
sudo -Hu multica-vm-admin env PATH=/opt/multica-owner-bin:/usr/bin:/bin MULTICA_SERVER_URL=http://127.0.0.1:43231 bash
mkdir -p ~/.local/bin
install -m 700 /opt/multica-local/hyperv/examples/litellm-worker.py ~/.local/bin/gateway-text
multica runtime profile create --display-name AdminGateway --protocol-family claude --command-name gateway-text
multica runtime profile set-path <profile-id> --path "$HOME/.local/bin/gateway-text"
exit
sudo systemctl restart multica-vm-admin
```

Wait for idle admin jobs before restarting. Select **AdminGateway** in the
admin dashboard and set the same three variables. An Ubuntu loopback
endpoint works here. A gateway container can publish its port to Ubuntu's
`127.0.0.1` for this purpose. Treat the script and its dependencies as
VM administrator code.

## Stop, update or remove

**Stop** keeps the home and enrollment. **Start** reuses them and picks up
the current base image. A running worker restarts with Docker on guest
boot. A deliberately stopped worker stays stopped. Close worker shells
before upgrading. The [updater](update-multica.md) restarts managed workers
that were running and verifies their registrations.

```powershell
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Stop
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Start
```

Before retiring a worker, archive or reassign its agents in Multica. To
remove a custom profile, run `multica runtime profile delete <profile-id>`
and `multica runtime profile unset-path <profile-id>` in its shell. Then:

```powershell
./hyperv/Connect-Guest.ps1 @worker -WorkerAction Remove
```

**Remove deletes this worker's container and home volume**, including
locally installed scripts and logins. The project input and exchange belong
to the VM and survive. Revoke the worker's Multica token in the daily
dashboard. The stock CLI can remove its offline runtime with `multica
runtime delete <runtime-id>` after you check the machine name.

The [Compose file](../hyperv/extra-worker.compose.yaml) gives extras the
daily project's read-only input and writable exchange. They have sudo
inside their own containers, share the daily web network and receive no
Docker socket, guest root mount, admin credentials or KVM device. The
standard three workers retain KVM. The worker name and base are stored in
`/var/lib/multica-local/extra-workers` on Ubuntu. Home volumes are named
`multica-extra-<name>_home`. Changes outside a persistent mount disappear
when the container is recreated.

During the live test, a disposable daily container and a second profile
on the Ubuntu admin daemon each completed an issue through the Python
example. Local fixtures checked the request path, synthetic bearer key,
model and actual issue text. Multica recorded the returned answer in both
runs. Stop/Start preserved the daily runtime ID, and the management page
showed both agents. The test used a compatible fixture in place of a
running LiteLLM distribution.
