# SemTak

The single entry point for AI coding agents (Claude, Codex, Gemini, Antigravity). `CLAUDE.md` only imports this file, keeping a single copy strictly under 24,000 bytes.

## Project

SemTak is an MIT-licensed, TAK-compatible server in Go, built on `github.com/c360studio/semengine`. It is a small field server, not a full TAK Server replacement: one binary on one box, for tens of ATAK, iTAK and WinTAK clients, next to BoxBotix `bbops`, whose TAK client connects to it like any other client. Part of Complete 360 Studio.

**Status:** clients connect, see each other and chat; there is no replay or disconnect notice yet (#12). `semtak run` boots SemEngine over an embedded or external NATS server (`internal/host`) with one component of our own, the mutual-TLS listener on 8089 (`internal/takstream`), which parses each event with `internal/cot` and routes it in process (`router.go`), never through NATS or the graph. `semtak ca` and `semtak user` manage the certificate authority and client certificates (`internal/ca`), which the listener checks. `README.md` has the listener's settings, who gets a message (shared callsigns and failed chat included), how soon a cancel takes effect, and why user records move with the authority.

**Product boundary:** SemTak owns the TAK surface: the mutual-TLS CoT stream, message routing, the Marti HTTP API, certificate issue and enrollment, and data packages. SemEngine owns the process shell, the NATS bus and governed graph state. Client fan-out never waits on the graph. Work that belongs upstream is filed upstream (rule 4 below).

**Licence boundary:** the Go TAK servers we found, and the protocol's reference implementations, are copyleft. `PROVENANCE.md` says which sources a session may read and which it may not; read it before opening any TAK-related source outside this repository.

## Commands

```bash
task tools:install     # once: revive and openspec at the CI pins; the ateam pin into the main checkout's .tools/bin
task build             # bin/semtak
task lint              # go vet + gofmt + revive (warnings fail)
task test              # go test -race ./...
task ateam:doctor      # harness parity with the pinned ateam
task spec:check        # openspec validate --strict + Hold: placement
task verify            # lint, doctor, spec:check, test and test-to-spec citations; the gate CI runs
task merge:check -- <pr>   # the Merge check locally: ruleset, attestation lines, review record, flakes
```

Hooks and MCP registrations call `scripts/ateam`, which runs the main checkout's pinned `.tools/bin/ateam` (shared by every worktree) and falls back to the `ateam` on PATH. The pin is `ateam_version` in `.agents/ateam.json`. Every `ateam ...` command a contract, skill or the protocol names means `scripts/ateam ...` run from the worktree root; a bare `ateam` on PATH may be another release.

## Ponytail decision ladder

You are a lazy senior developer. The best code is the code never written. Solve the whole problem with the least new code, and end each task conclusion and each handoff with 1–2 lines stating **what you skipped or did not check** and **any residual risk**. Acknowledgements and progress updates need no footer, but they still name a blocker, a failed or unavailable check, or a changed risk when one arises.

1. **Does it need to exist?** Skip unrequested features, options, and abstractions. Name the caller or spec scenario that needs it today; if there is none, do not build it. This cuts mechanism, not capability: an input or use your users already have is a need with or without a spec scenario, and declaring it unsupported is the owner's scope cut, raised as OPEN-Q with the fix's cost.
2. **Already in this codebase?** Reuse existing helpers, components, and conventions.
3. **Standard library or platform feature?** Prefer the project language’s standard library and native platform features.
4. **Installed dependency?** Use what is already in `go.mod` / `package.json`; never add a dependency for a few lines.
5. **Readable at a glance?** Prefer flat, obvious code over clever one-liners.
6. **Minimum complete change:** Finish every caller, test, and fixture your change touches. Mark any intentional deferral with `// shortcut: <the limit>, <when to upgrade>`.

Never cut: validation at trust boundaries, error handling that prevents data loss, context propagation, security, accessibility, or tests on non-trivial logic (branches, loops, parsers, state transitions). Defensive code names the concrete failure it prevents and how that failure occurs. A defence that turns a transient fault into a safety action is itself a hazard and needs the same justification as a feature.

## Rules and what enforces them

### 1. Ponytail decision ladder and code discipline

| Gate | Rule | Where |
| --- | --- | --- |
| `verify+review` | Follow the 6-step Ponytail decision ladder; no unrequested abstractions, wrappers, or dependencies | `.agents/skills/ponytail/SKILL.md` |
| `verify+review` | Every intentional deferral uses `// shortcut: <the limit>, <when to upgrade>`, scanned by `ateam state debt` | `.agents/skills/ponytail/SKILL.md` |
| `verify+review` | Non-trivial logic ships with a test using an independent oracle and proven able to fail via non-destructive mutation check (`ateam mutate` or `cp` + SHA-256; never `git checkout`/`restore`/`stash`/`reset`), reporting `detection`, `survivor`, `invalid`, or `inconclusive` | `.agents/protocol.md` |
| `verify+review` | Changes with interacting inputs, stated laws (round-trip, idempotence), or order-dependent histories record whether generated checks (fuzz or property tests, e.g. Go `testing.F`, Rust `proptest`) are used or why examples suffice, prove boundary reach and assertion activation, and check histories against a reference model | `.agents/protocol.md` |
| `verify+review` | Every Go Test/Fuzz/executable Example, Vitest, and Rust test carries attached spec references (`// spec:` or `//aip:verifies`) resolved by `ateam test-spec`; syntactic attribution does not prove semantic coverage | `ateam test-spec`; `.agents/protocol.md` |
| `verify` | Source passes the project's formatter, vet and linter with zero warnings (Go: `gofmt`, `go vet`, `revive`; Rust: `rustfmt`, `clippy`) | `Taskfile.yml` |
| `review` | Task conclusions and handoffs end with 1–2 lines stating what was skipped/not checked and any residual risk; acknowledgements and progress updates need no footer but still name blockers, failed or unavailable checks, and changed risks | `.agents/skills/ponytail/SKILL.md` |

### 2. Hooks, MCP budget, and multi-agent parity

| Gate | Rule | Where |
| --- | --- | --- |
| `verify` | `AGENTS.md` stays under 24,000 bytes, `CLAUDE.md` only imports `@AGENTS.md`, and rule row counts match `.agents/rules-index.md` | `.agents/README.md` |
| `verify` | Canonical skills in `.agents/skills/*/SKILL.md` have matching thin adapters in `.claude/skills/` and `.gemini/commands/` | `.agents/README.md` |
| `verify` | Hook configs in `.claude/settings.json`, `.codex/hooks.json`, `.gemini/settings.json`, and `.agents/hooks.json` map native events to `ateam hook`; with `ATEAM_HOOK_SCOPE=user`, `ateam doctor` also accepts one complete local or user-scope file (`.claude/settings.local.json`, `~/.claude/settings.json`, `~/.codex/hooks.json`, `~/.gemini/settings.json`) and names the file under `hook_sources` | `.agents/README.md` |
| `verify` | `ateam mcp` exposes only the 2 multiplexed tools (`ateam_state`, `ateam_task`) with `<300` total schema tokens | `.agents/README.md` |
| `verify` | `ateam hook` executes normalized lifecycle events in `<10ms` target budget (`doctor` warns `>10ms` and never fails `--check` on it) with zero external runtime dependencies | `.agents/README.md` |

### 3. State, OpenSpec, Forge (GitHub/Gitea), and Definition of Done

| Gate | Rule | Where |
| --- | --- | --- |
| `review` | Clarify Deliverable, Scope/non-goals, Definition of Done, and Stop boundary before mutating state | `.agents/protocol.md` |
| `verify+review` | Shared state syncs with GitHub (`gh`/API) or Gitea (API v1) and git worktrees, cached in gitignored `.ateam/state.json` | `.agents/protocol.md` |
| `verify` | OpenSpec changes/specs validate via `spec:check`, and `Hold:` / caveats (`HALT`, `RED`, `BLOCKED`, `WONTDO`, `OPEN-Q`) are parsed by `spec:queue` | `openspec/` |
| `review` | Non-trivial work's OpenSpec `proposal.md` stays one page (≤ 60 lines; `spec:check` warns past it), lists the owner's decisions in plain words under `## Decisions you are making by approving` (`spec:check` fails its absence once the change has a `design.md`), and carries `Approved-by:`, empty until the owner's own words fill `<name> (<YYYY-MM-DD>) sha256:<12 hex>`, the digest `spec:queue` prints, which `spec:check` fails once `proposal.md` or `design.md` changes; the change's first task holds `Hold: OPEN-Q proposal awaits owner approval` until that same edit removes it, and an agent whose Stop boundary is proposal approval stops there and hands off | `.agents/protocol.md` |
| `review` | A non-trivial change declares the `quick` or `design` track at Clarify; `design` is required when it adds a spec Requirement, touches more than one capability under `openspec/specs/`, adds exported surface reachable from an adopting repository, or touches a boot path, durability/ack behavior, or a gate file, and then carries a `design.md` (≤ 120 lines; `spec:check` warns past it) drafted by the read-only `design` skill and approved with the proposal under the one `OPEN-Q` hold | `.agents/protocol.md` § Clarify; `.agents/skills/design/SKILL.md` |
| `verify` | `task verify` runs the project's own checks plus `ateam state spec-check`, `ateam test-spec` and `ateam doctor --check` | `Taskfile.yml` |
| verify+review | Review requires an independent reviewer not weaker than every implementer by model tier, then effort band, optional provider separation and current trusted-base evidence; the dormant configured path adds scoped owner ceiling exceptions | ateam review; .agents/contracts/reviewer.md |
| `merge:check+review` | Non-draft code PRs (any file outside `.md` and `openspec/**/*.{md,yml,yaml,json}`, plus the agent instruction files `AGENTS.md` and `CLAUDE.md` at any depth, `.agents/protocol.md`, `.agents/rules-index.md`, `.claude/agents/`, `.agents/contracts/`, `.agents/skills/` and `.claude/skills/`) carry `implemented-by:` and `reviewed-by:` each naming an agent (`claude`, `codex`, `gemini`) with its model and, once `.agents/review-policy.json` exists, native effort in parentheses (`claude (opus, high)`), the reviewer not weaker by tier then band (`ateam review compare`) and a different agent only when the policy sets `cross_provider`, plus a PR comment review record (`reviewed-by: <agent>` or `### Independent Cross-Agent Review`) naming a PR commit with only clean `main` merges or docs-only commits after it, checked alongside active `main` ruleset and open `class:flake` issues by `ateam review gate` | `ateam review gate`; `.agents/protocol.md` |
| `merge:check+review` | A pull request touching a gate file (a path matching the list in `scripts/gate-files.sh`) fails the required `Gate files` check until the owner approves its live head; an agent stops there and hands off `blocked` naming the head, asking last, and posts `gate-change-approved: <sha>` and then the label only on the owner's own yes naming the pull request and that sha; a new gate's path is added to that list | `scripts/gate-files.sh`; `.agents/contracts/developer.md` |
| `review` | A PR archives its completed OpenSpec change in a document-only commit after its approving review record and before auto-merge is armed (on Gitea, before it is marked ready); once its required check is green on an up-to-date branch and the squash auto-merge (GitHub or Gitea) has landed, the claiming agent removes its worktree and remote branch (the `main` run is informational), and a review checkout is removed when its record is posted | `.agents/protocol.md` § Close; `ateam state pickup` worktree labels |

### 4. Provenance and the substrate boundary

| Gate | Rule | Where |
| --- | --- | --- |
| `review` | A session that writes Go here never opens, fetches, searches or pastes a fact-only source (GPL, AGPL or EPL TAK code and the upstream `.proto` and XSD files); it works from facts recorded under `openspec/` and `docs/` | `PROVENANCE.md` |
| `review` | Wire definitions are written here from recorded facts: our own `.proto`, our own Go structs for CoT XML; no upstream `.proto` or XSD file is committed | `PROVENANCE.md` |
| `review` | A new dependency is MIT, BSD, Apache-2.0 or ISC licensed, and a non-trivial file adapted from a permitted source outside C360Studio carries its SPDX header and upstream commit | `PROVENANCE.md` |
| `review` | Framework gaps are filed as GitHub issues against `C360Studio/semengine` with mechanism, file:line evidence and our workaround; agents change only this repository | review |

## Four inline workflow gates

Full protocol: `.agents/protocol.md` § 2.

- **Clarify:** Before claiming work or mutating state on an ambiguous prompt, check the tree first, then confirm (1) **Deliverable**, (2) **Scope/non-goals**, (3) **Definition of Done/verification**, and (4) **Stop boundary**.
- **Claim:** Work in a dedicated worktree at `.worktrees/<agent>-<topic>` on an agent-prefixed branch (`claude/<topic>`, `codex/<topic>`, `gemini/<topic>`, `agy/<topic>`), claimed as protocol § 2 step 2 says, with an OpenSpec change under `openspec/changes/<id>/` for non-trivial work.
- **Merge (Definition of Done):** `task verify` green on a clean tree, `ateam doctor` parity green, a not-weaker review recorded as protocol § 2 step 4 says, and Ponytail exit summary stated.
- **Close:** Archive the completed OpenSpec change and land it as protocol § 2 step 5 says; once it has landed, remove the worktree you claimed and its branch.
