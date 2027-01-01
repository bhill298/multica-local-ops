# Update Multica in the Ubuntu VM

From the Windows landing page, choose **Manage installation**, then
**Check for updates** or **Install latest stable release**. The default
opens directly. If you enabled a management key, pair that browser once.
[Portal access settings](../hyperv/README.md#windows-management)

**Leave managed extra workers running.** When an update is available,
the plan lists the extra workers it will restart. Finish tasks and close
one-off worker shells. The updater checks the queue and each running
worker, takes the backup, then stops those workers. After the daily
dashboard recovers, it starts them on the updated images and verifies
their original runtime IDs. Stopped workers stay stopped.

If a task races shutdown, the updater tries to reopen the original services.
If migration or verification fails, follow the recovery instructions below.
The backup predates worker shutdown. Unrecognized extra containers and
workers without an online runtime must be checked or stopped manually.

The portal checks both queues and stops the admin plane (the admin containers and VM Admin daemon). It restarts them after a successful update. Use PowerShell to select a specific release, restore a checkpoint or clean up backups.

From the repo root, run `./update-vm.ps1` to see the installed commit and the
latest stable upstream release. This also checks whether GitHub Container
Registry has published both images. To review an exact release, use
`./update-vm.ps1 -Version v0.11.1`.

Finish queued or running jobs in both workspaces. For a PowerShell upgrade, run
`./hyperv/Connect-Guest.ps1 -Action AdminStop` to stop the admin plane. Pick a
maintenance window when nobody will submit work or edit the project drive.
Open PowerShell 7 as administrator under the same Windows account you used
for setup. Run the exact command printed by the plan, for example:

```powershell
./update-vm.ps1 -Apply -Version v0.11.1
```

The script pulls the backend and web images by digest and builds the matching
Multica binary into copies of your three installed worker images. This keeps
their Codex, Claude and Agy versions intact. It leaves PostgreSQL pinned.
Staging checks the CLI version, commit and required flags in each worker image. If a check fails, review the provider and error message before retrying.

Before changing the running application it takes a production checkpoint and
exports that checkpoint to a private Windows directory. Both contain the VM's
database, uploads, worker homes, logins and project files. The export can be
large. Its default location is on the Windows system drive, so copy it to
separate storage if you also need protection against drive failure.

After export, the script stops incoming requests, checks the queue again,
stops the workers and brings up the selected release. The backend performs
its database migrations. The final checks open the dashboard, look up the
existing team by ID, and check the three online runtimes and their CLI access.
After the upgrade, run `./hyperv/Connect-Guest.ps1 -Action Admin` to update
the admin plane and re-enable its automatic startup. Do the same after
restoring an update checkpoint taken while the admin plane was stopped.
Try a small real task with the providers you rely on after an upgrade.

The portal checks both Windows login pages before and after updating. If a previously working URL stays down, check the error and backup location in the result. **The upgrade may already have applied.** The portal shows a restore command once the checkpoint and export are ready. Review the receipt before restoring.

The command-line updater leaves the admin plane stopped. After restarting it, check the admin dashboard’s login page from Windows.

**Keep the backup ID printed by the script.** Under
`%ProgramFiles%\MulticaVM\<VM name>\updates\<backup ID>` you'll find
`receipt.json` with the previous pins, target pins, checkpoint ID and phase,
plus the VM export if that step finished. Update checkpoints have a separate
name from the four rotating weekly checkpoints. The script prints the restore
and cleanup commands before migration and again when it finishes.

* To go back, run `./update-vm.ps1 -Restore -BackupId <ID>` from elevated
  PowerShell. **This rewinds the entire guest.** Copy out any newer work you
  need first, including files on the Windows project drive. If the original
  VM or checkpoint is gone, use Hyper-V Manager's **Import Virtual Machine**
  on the saved export. Keep a recovery copy disconnected until you're ready
  to use it, so two copies can't pick up the same work.
* After accepting the update, run `./update-vm.ps1 -Clear -BackupId <ID>`.
  This removes that update checkpoint, export and receipt. Weekly checkpoints
  and separately copied backups remain. Specify `-Name` for a nondefault VM.

The installed release is saved under `/var/lib/multica-local/release-pins.json`
and survives reprovisioning. A fresh VM uses the commit and image digests in
[initial-release.json](../hyperv/initial-release.json).
Use the updater for later releases or to move an older VM to that baseline.
Depending on the release, a change to upstream configuration or to an adapter
can still require changes here.

### Make the tested VM release the fresh-install default

After you've accepted the update, run this in the installer checkout with
the VM running. For a secondary installation, pass its usual `-Name` and
`-Directory`.

```powershell
./update-vm.ps1 -PromoteInstalled
```

The command reads the VM's saved Multica commit and image digests over SSH
and checks the running daily backend and web containers against those digests.
An interrupted update or image mismatch stops promotion. No GitHub lookup,
VM change or Windows elevation is needed. Matching pins leave the file
untouched. If `hyperv/initial-release.json` was clean, promotion commits
just that file with a message such as `Upgrade pinned version from v0.11.1 to v0.12.0`.
Other staged changes stay staged. If release metadata is unavailable, the
message uses a short upstream commit ID. A digest-only change gets an image
refresh message.

If the pin file already has staged or unstaged edits, promotion warns,
updates the pin values in the working copy, and leaves staging and committing
to you. Review both `git diff` and `git diff --cached` in that case. A local
deletion is left alone. A ZIP checkout without Git gets the file update and
a warning. Push when you want new clones to use the baseline. Provider CLIs,
PostgreSQL and Ubuntu have their own version settings.

## SQL compatibility before an update

When the target commit or image digests differ, both Plan and Apply read
source files from the exact target commit on GitHub. The portal runs Plan
before it stops the admin plane. A failed required source read or an unrecognized
required name stops the update before staging images or changing services.
An already-current install skips this check. Restore and Clear work without it.

The check looks at current sqlc models and queries for the queue and user
tables and columns, the handler's terminal status labels, the questionnaire
fields and version, and the star-prompt limit. Older releases without either
star-prompt column get a warning; our SQL already skips that optional feature.
A partial rename fails the check. Missing required database columns or
changes to the terminal status set block an upgrade. An unrecognized queue
classifier also needs review, since it controls the decision to stop active
workers. JSON tag options, reordered cases and equivalent literal equality
lists are tolerated. A changed questionnaire version blocks the upgrade.
An increase in the GitHub star prompt limit above three only warns that
the prompt may reappear. A moved optional
handler or an indirect prompt constant produces a warning to check prompt
behavior. Old migrations can retain names that the
current application no longer uses, so searching the migration history for
a matching word would give false reassurance.

If the check stops an update, inspect the reported name and candidate source.
A moved source file or rewritten handler can need a checker adjustment even
if the database still works. Conversely, the names can stay the same while
their meaning changes. The check does not run candidate migrations. Keep
the checkpoint/export and verify the upgraded instance as usual. To inspect
a checkout offline, run `./hyperv/Test-UpstreamSql.ps1 -SourceRoot <checkout>`.

On November 21 the daemon argument probe passed against all three real
v0.11.1 worker images. Both installed Windows login URLs responded. We
tested a startup retry, a pre-existing outage and a new outage separately.
An isolated Edge portal displayed the failing URL, HTTP 503 and backup
location for a simulated applied upgrade. A terminal test preserved the
guest's rejected-flag diagnostic. These tests did not migrate the live VM.

We also checked the real v0.7.0 and v0.11.1 sources. The installed
portal updater also planned a v0.11.1 update with a simulated older installed
version and rejected a simulated candidate missing the queue status column.
These were read-only checks; the running VM was already on v0.11.1.

### Why these two operations still use SQL

* **Idle check.** Maintenance needs to know whether *any* row in this
  instance is outside `completed`, `failed` or `cancelled`. The stock
  `GET /api/agent-task-snapshot` covers one workspace, filters by agent
  access, and includes deferred tasks only when they carry a wakeup ID.
  The updater also rechecks after stopping the backend to close intake.
  An equivalent replacement would need an instance-wide drain operation
  that closes intake and confirms quiescence, or an authoritative check
  that remains usable with the backend offline.
  [Snapshot handler](https://github.com/multica-ai/multica/blob/e1fe10d6694848e35dd1aa00e08cd11d93e545ac/server/internal/handler/agent.go#L3379)
  · [Snapshot query](https://github.com/multica-ai/multica/blob/e1fe10d6694848e35dd1aa00e08cd11d93e545ac/server/pkg/db/queries/agent.sql#L2588)
* **Onboarding questionnaire.** `GET /api/me` exposes the answers and
  `PATCH /api/me/onboarding` accepts a replacement questionnaire. An
  installer could submit skip flags for a new account that it controls
  exclusively. On reprovision, a read/merge/write can overwrite an answer
  saved in another tab between requests. Upstream would need an atomic
  “skip unanswered fields” operation or a conditional write that rejects
  stale answers. The existing transaction locks just the owner row.
  [PATCH handler](https://github.com/multica-ai/multica/blob/e1fe10d6694848e35dd1aa00e08cd11d93e545ac/server/internal/handler/onboarding.go#L214)
  · [Upstream update query](https://github.com/multica-ai/multica/blob/e1fe10d6694848e35dd1aa00e08cd11d93e545ac/server/pkg/db/queries/user.sql#L55)
* **GitHub star prompt.** v0.13.0 stops asking after two showings. v0.17.0
  raises that to three and adds a dismissal API. Setup uses the same SQL on
  both versions to raise the owner's count to three, preserving any higher
  count and the actual star history. An existing owner with a count of two
  may see one more prompt after an upgrade and can dismiss it permanently.
  [v0.17.0 star-prompt handler](https://github.com/multica-ai/multica/blob/1d0a81802feb37dd60091fd7c365a6035c1ed99e/server/internal/handler/star_prompt.go)

## Live upgrade test, November 20, 2026

We also checked the v0.11.1 fresh-install pins in a separate Compose project
on the installed VM. With an empty database, fresh worker homes and the
installed images, the setup created the workspace, enrolled all three runtimes
and created the eight agents. The dashboard returned HTTP 200. This exercised
application setup independently of the Ubuntu ISO install and provider sign-in.

The updater took an installed v0.7.0 VM to v0.11.1 (commit
`e1fe10d6694848e35dd1aa00e08cd11d93e545ac`). The existing workspace, team IDs
and issue history survived. The three worker binaries contained the release
commit. Claude Haiku and Gemini 3.8 Flash completed file-writing tasks, and
the Codex lead delegated a writer and independent review. The worker also
passed the browser, document, read-only input and writable exchange checks.
Both Windows network canaries passed. The separate admin database migrated
in prepare mode while the privileged daemon stayed stopped.

A guest reboot interrupted the writer. The team recovered and closed the goal
with 52 verified records, ten written after reboot. The first twelve matched
the prefix saved on Windows. The reboot also changed the guest IP while
Windows stayed signed in. A second guest reboot tested the host address
refresh fix: Windows picked up another new address, reopened the dashboard,
and read the worker output from the original Explorer drive letter without
manual reconnection. The earlier v0.7.0 pilot covers a physical Windows reboot.

The pre-upgrade export passed virtual disk validation and its Ubuntu disk
booted through a disposable differencing disk with no network adapter. After
a new managed checkpoint succeeded, the updater cleared the upgrade
checkpoint and export. Four managed checkpoints remained. Verification also
checked that the probe VM, superseded image references and synthetic project
files were gone. Test issues remained in Multica as history.

## Changes worth trying after v0.7.0

* **Unattended recovery.** v0.8.0 adds retries for tasks interrupted during
  daemon shutdown. v0.10.0 fixes a stall where a woken runtime thought the
  queue was empty. These are good reasons to rerun the delegated reboot pilot,
  especially with our existing lead wakeup timer. [Shutdown retry](https://github.com/multica-ai/multica/pull/9778)
  and [queue recheck](https://github.com/multica-ai/multica/pull/7824).
* **Seeing what a lead delegated.** v0.8.2 includes sub-issue runs in execution
  logs and timelines, making it easier to follow a child worker from the
  parent issue. The release also adds private project membership. Workers
  still have access to whatever folders you mount inside their containers.
  [Execution timeline](https://github.com/multica-ai/multica/pull/9283)
  and [private projects](https://github.com/multica-ai/multica/pull/9868).
* **GUI controls for project environments.** v0.9.0 puts start, stop, restart
  and logs in the issue sidebar for configured environments.
  [Environment controls](https://github.com/multica-ai/multica/pull/10330).
* **Steering work from the GUI or CLI.** v0.10.0 lets you see whose turn it is
  in the inbox and snooze issues. v0.11.1 adds CLI inbox management with
  owner-gated writes. [Inbox views](https://github.com/multica-ai/multica/pull/10573)
  and [CLI commands](https://github.com/multica-ai/multica/pull/10861).
* **Claude and Agy reliability.** v0.7.2 handles Claude Code session and
  weekly limits. v0.9.0 fixes Antigravity turns being treated as failed when
  an earlier step error had already been resolved. [Claude limits](https://github.com/multica-ai/multica/pull/9652)
  and [Antigravity recovery](https://github.com/multica-ai/multica/pull/10274).
* **Delegating to leaders.** v0.11.0 routes a mention of an assigned squad's
  leader to a leader task. This applies if you use Multica squads with your
  team. [Squad routing](https://github.com/multica-ai/multica/pull/8918).
