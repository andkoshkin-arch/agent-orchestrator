# Finite administrative decision qualification

This downstream patch implements owner record
[7597025159](https://github.com/andkoshkin-arch/Impetus/issues/271#issuecomment-7597025159)
and task
[7597051230](https://github.com/andkoshkin-arch/Impetus/issues/271#issuecomment-7597051230).
It is based on installed INC stable commit
`cfeeb1d2059b24d75a295456751de4f2af0b0d9d`, not current upstream main.
It does not authorize product task #331, Prod/BDP, another executor or general
administrative intake. The author cannot accept this patch or its installation.

## Reviewed allowlist and carrier

The compiled allowlist is
`backend/internal/lifecycle/administrative_decision_allowlist.json`.
Its complete bytes are the contract; SHA256 of those bytes identifies it.
It contains full public source/task/owner bodies and SHA256 pins, not secrets.
Owner authority is the explicit approved record delivered to this worker;
a comment label or the shared account login alone grants no authority.

Only this tuple is allowed:

| Field | Exact value |
| --- | --- |
| Canonical decision | #331 comment `7592186938` |
| Source UTF8 bytes / SHA256 | `5136` / `2a6608bf0575be304cac050e157138bb509760fc095540473bb4160fec4f50c2` |
| Source task | `7590298014` |
| Owner record | `7597025159` |
| Project / native recipient | `impetus-inc327` / `impetus-inc327-2` |
| Already owned PR | `https://github.com/andkoshkin-arch/Impetus/pull/332` |
| Expected PR head | `f7581a02baf1e6b1323bdbe5826f992bdd93973c` |
| Expected PR base | `bb3500127cc5fd6dff07991d4e3dabfad4ef48fe` |

After independent acceptance, installation and readback, Sol publishes exactly
the bytes of `administrative-decision-7597051230-envelope.txt` as one genuine
top-level Conversation comment on PR332. That file is a reviewed template,
**not a posted event**. It has no invented future comment ID. Preserve UTF8,
JSON field order and escaping; do not add a code fence or final newline.
The carrier is `INC_ADMINISTRATIVE_DECISION_V1\n` followed by canonical JSON.
Its complete source body fits the existing 8192-byte Conversation limit.
Changing a tuple or source requires another explicit authority/code review.

## Dispatch and refusal

The existing SCM poll persists PR details, then lifecycle treats the carrier as
an administrative candidate, separate from review findings. Ordinary comments
remain view-only. A missing reader, non-Chat recipient, permission wait,
termination or closed input admission cannot enter a terminal fallback.

Through the existing GitHub client, each candidate re-reads the exact source,
task, owner record and actual envelope without compatibility-cache replay,
then reads the current PR head/base last. Deleted, edited, missing or mismatched
objects refuse enqueue. The observation and durable ownership must both match.
Created/updated timestamps are pinned for the three approved originals and must
be present, parseable and unchanged. Fresh GraphQL metadata must report
`lastEditedAt: null` for all originals and the envelope; this also rejects
edit-and-restore within the timestamp's displayed second. Missing edit metadata
fails closed. The actual three originals were checked through the existing API.
The existing guard rechecks liveness, permission and input admission immediately
before enqueue. No new listener, credential, service or dispatcher is added.
Administrative sends carry the exact controller/provider binding through an
explicit Chat-only messenger capability and the shared input lease. The final
guard, native sender and Chat service recheck it; they cannot enter the generic
terminal send or interface-transition outbox on a late mode/provider change.

The key is `administrative-decision:<PRURL>:<SID>:<canonicalSourceID>` so the
existing PR-scoped durable reaction payload preserves it across restarts.
The client operation is `administrative-decision:<SHA256(key+NUL+contractSHA)>`.
It is distinct from initial SPENT `prod331-7590298014-initial-v1`.
One operation/attempt is permitted. A queued/unknown/unstarted terminal result
is reconciled using that same operation; it never creates another retry ID.
The existing durable PR reaction state and Chat turn store survive restart.
The SCM acknowledgement cursor stays pending until actual Chat start, including
after a permission deferral; existing CI/review reactions run first and self-dedup.
Cancelled without start consumes the operation without being labelled delivered.
Only the durable actual-start fact settles administrative delivery; a recovered
or completed state without that fact is insufficient.
An actual worker receipt remains a separate required E2E observation.

## Checks and installation review gate

Go is pinned by `backend/go.mod` to 1.27.4; modules stay at `go.sum`.
Run the new administrative cases and complete lifecycle/GitHub/sessionguard/SCM
observer suites first. Required CI retains race-enabled backend suites, storage
shards, lint/build/codegen and applicable CLI E2E as defined by the exact workflows.
Non-race local results are functional evidence only. They never substitute for
the race gate when a C compiler is unavailable. Test fixtures never contact the
live provider or create an implementation worker.

Installation is **not assigned before independent ACCEPT of the exact patch,
CI evidence and this procedure**. No live envelope/test before readback.

1. Build/stamp the exact accepted commit with the pinned Go toolchain; record
   source tree, build command, exit, binary SHA256, `version` and Go VCS metadata.
   Preserve the old installed binary and helper/resource directory untouched.
2. Read current supported service/session metadata. Require the existing owned
   `agent-orchestrator-serve.service`, enabled/active, same data directory/port,
   `KillMode=process`, and this same persistent Chat provider with no resume needed.
   Preserve current owner control; never terminate/resume a session.
3. Before mutation independently verify that staging the new binary under
   `~/.ao` preserves existing bundled helper/resource resolution, Cloud/remote
   control configuration and provider adoption. If this or required CI cannot be
   demonstrated, checkpoint **before mutation** with the exact gap.
4. The supported repeat `ao service install --port 3001 --timeout 2m --json`,
   invoked from the reviewed staged executable, can replace the existing owned
   unit. Its implementation saves/restores the prior definition on failure and
   uses `KillMode=process`. This is a replacement, never a second daemon.
   No manual service stop, kill, new launcher, root install or experimental
   restart is assigned by this document.
5. After replacement, verify `/proc/<actual daemon PID>/exe` SHA256 equals the
   accepted candidate, current version/source, ready/health, unchanged native
   session/provider/conversation binding, feedback flags and PR332 head/base.
   A changed provider or unknown adoption is failure, not successful delivery.
6. On supported reinstall failure use its built-in rollback; if an accepted
   replacement later fails readback, the reviewed recovery path is the original
   `/usr/lib/agent-orchestrator/resources/daemon/ao service install` with the same
   port/data binding. Do not retry unknown install state; reconcile unit/PID first.
   Keep both binaries, public evidence, sessions and worktrees. Never touch auth.

## One live test and closure

Only after accepted installation/readback does Sol publish the real template
comment. Record its durable returned ID and exact readback. The worker must
receive the administrative message through native INC, verify source/task/hash/
SID/operation/PR head/base and record actual UTC/monotonic receipt via the accepted
writer. Useful action is safe binding validation and a durable diagnostic receipt;
product task7590298014 remains NOT_RESUMED. GitHub pull is not native push receipt.
Report dispatch, queue, start and receipt separately; <=5s is no PASS criterion.

The original technical allowance is 5400 seconds total across implementation,
tests, reviewed installation/readback/live test and cleanup, plus publication
300 seconds and one separate bounded pending review episode of at least3600
seconds. Record phase costs and remaining allowance, not a fresh90min per phase.
On deadline, STOP or a concrete missing gate preserve a truthful checkpoint,
reap owned children and stop owned readers; preserve the service/owner controls.

Статус: текущая сессия в Orchestrator и receipts в #271. Pause/stop — штатным
управлением текущей сессии, без нового executor; resume — только того же
сохранённого контекста и остатка бюджета. Ни публикация, ни queued не означают START.
