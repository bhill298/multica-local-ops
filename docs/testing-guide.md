# Testing and evidence guide

The [findings](findings.md) and [security posture](security-posture.md) describe
the earlier native Windows deployment. [Historical notes](history/README.md) preserve 29 setup,
comparison, test and intervention reports. Their dates/configurations matter;
older claims about forks, unrepeated reboot tests or missing provider tests are
superseded by the current findings.

The [November 20 blank-disk test](../hyperv/README.md#blank-disk-test-november-20-2026)
covers a fresh Hyper-V install, both dashboard logins, jobs before and after
a checkpoint restore, network and file boundaries, and cleanup.

## Browser provisioning for API agents

On Multica v0.17.0, a phone-width Chrome session used a temporary HTTPS
portal, the VM's SSH connection and a disposable daily database. The test
unlocked management, created a Claude Platform agent, retried a rate-limited
OpenRouter enrollment, created an OpenRouter agent and stopped its worker.
Both agents were private. Separate checks verified their runtime IDs,
synthetic credentials and model IDs, duplicate rejection and runtime
identity after a restart. The test stacks and volumes were removed.

In a disconnected container, Claude Code sent the expected headers and
model IDs to a local fixture, including a non-Anthropic ID ending in
`:free`. Live OpenRouter checks only listed models. They didn't verify
inference, billing or tool execution. See [browser setup](extra-workers.md#add-an-api-agent-from-the-browser).

## Custom endpoints and extra worker upgrades

The phone-width portal test provisioned a named OpenCode worker, created
a private agent without a key and stopped and restarted its container.
A separate disposable Multica issue completed through OpenCode 1.19.6
against a local streaming Chat Completions fixture. The fixture received
the requested model ID and tool definitions without an Authorization header.
A standalone test checked bearer authentication with a synthetic key.
Claude Code refused to start without credentials.

For the [OpenCode 2.7.0 upgrade](extra-workers.md#refresh-opencode-on-an-existing-vm),
the installer built the checksum-verified release image and reused it on a
second check. A phone-width browser test created a private agent on that
image, stopped the worker and started it again. A disposable Multica
v0.17.0 issue used the existing inline
configuration and a model ID containing both a slash and a colon. The
loopback fixture requested a file read, verified the returned contents and
sent a final answer that Multica recorded. The worker retained its runtime
ID after a stop and start.

Standalone tests checked no-key access, synthetic bearer key rotation and
session migration. A 1.19.6 conversation retained its ID and earlier message
when resumed on 2.7.0 and again in a second container with the same home.
These tests used a mock model endpoint and no custom MCP servers.

The upgrade helper stopped and recreated an actual disposable OpenCode
worker and verified the original runtime ID. A Compose label change forced
recreation. Unit tests covered busy workers, interrupted updates and missing
registrations. These checks didn't migrate the live database, install a new
upstream release, change the LAN policy or test a real LAN model.

## Local source checks

```powershell
go test ./...
go vet ./...
python -B -m unittest discover -s tests -p "test_*.py"
pwsh -NoProfile -File ./tests/installer.tests.ps1
pwsh -NoProfile -File ./tests/disk-maintenance.tests.ps1
node --test ./tests/office-fixture.test.mjs
```

The optional installer `-Docker` check renders its own disposable Compose fixture.
It does not replace the live stack. The Office live test is opt-in and requires
desktop Office; its [README](../tools/office-fixture/README.md) explains it. CI runs
the ordinary Go/PowerShell/protocol checks and does not claim Office availability.

## What is preserved for integration testing

| Area | Source/method and acceptance |
| --- | --- |
| Installation, repeat install and adoption | Installer source/tests plus current setup docs. Use separate ports, profile, task and volumes for a disposable stack. Verify identity/data preservation rather than only a successful process exit. Back up before live adoption. |
| Codex boundary | Fresh actors under the documented never/MXC settings; allowed inside writes, denied command/patch outside-canary writes, narrow grant/continuation tests. Use owner-created disposable canaries, never personal files. Do not resume an older asking context. |
| Crash and reboot recovery | [Checkpoint source and method](../examples/recovery/README.md). Save independent prefixes, verify actual processes/runs and distinguish a fresh recovery attempt from identical execution resume. An operator controls physical restart. |
| Multi-hour coordination | The stock reduction plan/results and historical v5 reports preserve the 17-issue mixed-project conditions, scheduled late correction, review, independent checks and supplied decision milestone. Current contract includes review adjudication and explicit project binding. Do not present the eight-hour default timer as an eight-hour test. |
| Claude and Agy workflows | Each used fresh lead/builder/reviewer actors, isolated CSV/spec/source fixtures, total 42.00 then an explicit changed requirement for 43.00. Check Decimal output, Unicode names, input hash, current source revision, fresh review after implementation, actual Done closure and no remaining runs/guards. Only Flash was authorized for Agy. Claude's native Windows sandbox was not established. |
| Agy native boundary | [Probe/method](../examples/agy-boundary.md) plus current findings. Positive owner controls, separate fresh policy arms, actual AppContainer flag and canary bytes. The unsandboxed outside write succeeded: do not relabel that result a pass. |
| Office host tool | [Bundled source/setup](../tools/office-fixture/README.md), protocol tests and independent artifact checker. Earlier stock-Codex integration and relocated direct-MCP testing are distinct checks. |
| Browser | [Diagnostic source](../examples/browser-proof.mjs) and operating notes. Owner-context headless Edge passed; the tested Codex worker failed before interaction. No general browser service is installed. |

## Evidence limits and exclusions

The archive preserves narrative reports and plans, including failures and operator
interventions. It excludes raw model/session logs, provider homes, databases,
binary patch exports, downloaded upstream trees, generated work products and
proof documents. Historical links to those artifacts are labeled unbundled.

Fresh application IDs and run receipts must be generated on a new installation.
Old hardcoded trial IDs are provenance, not portable setup values. Current
installer/team helpers create/select appropriate IDs; test actors should stay
separate from the daily team and be archived when finished. Retain independent
owner verification and record manual repairs honestly.

No full disaster restore, monetary hard cap, eight-hour completed pilot,
pre-login recovery, generic desktop service, Claude WSL2 isolation or safe Agy
whole-agent native boundary is claimed. See findings for the exact distinctions.
