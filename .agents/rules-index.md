# Rules Enforcement Index

## 1. Ponytail decision ladder and code discipline

| Gate | Rule | Enforcement & Test |
| --- | --- | --- |
| `verify+review` | Follow the 6-step Ponytail decision ladder; no unrequested abstractions, wrappers, or dependencies | `ateam hook` |
| `verify+review` | Every intentional deferral uses `// shortcut: <the limit>, <when to upgrade>`, scanned by `ateam state debt` | `ateam state debt` |
| `verify+review` | Non-trivial logic ships with a test using an independent oracle and proven able to fail via non-destructive mutation check (`ateam mutate` or `cp` + SHA-256; never `git checkout`/`restore`/`stash`/`reset`), reporting `detection`, `survivor`, `invalid`, or `inconclusive` | `ateam mutate` |
| `verify+review` | Changes with interacting inputs, stated laws (round-trip, idempotence), or order-dependent histories record whether generated checks (fuzz or property tests, e.g. Go `testing.F`, Rust `proptest`) are used or why examples suffice, prove boundary reach and assertion activation, and check histories against a reference model | `task verify`; review |
| `verify+review` | Every Go Test/Fuzz/executable Example, Vitest, and Rust test carries attached spec references (`// spec:` or `//aip:verifies`) resolved by `ateam test-spec`; syntactic attribution does not prove semantic coverage | `ateam test-spec`; `.agents/protocol.md` |
| `verify` | Source passes the project's formatter, vet and linter with zero warnings (Go: `gofmt`, `go vet`, `revive`; Rust: `rustfmt`, `clippy`) | `Taskfile.yml` |
| `review` | Task conclusions and handoffs end with 1–2 lines stating what was skipped/not checked and any residual risk; acknowledgements and progress updates need no footer but still name blockers, failed or unavailable checks, and changed risks | review |

## 2. Hooks, MCP budget, and multi-agent parity

| Gate | Rule | Enforcement & Test |
| --- | --- | --- |
| `verify` | `AGENTS.md` stays under 24,000 bytes, `CLAUDE.md` only imports `@AGENTS.md`, and rule row counts match `.agents/rules-index.md` | `ateam doctor` |
| `verify` | Canonical skills in `.agents/skills/*/SKILL.md` have matching thin adapters in `.claude/skills/` and `.gemini/commands/` | `ateam doctor` |
| `verify` | Hook configs in `.claude/settings.json`, `.codex/hooks.json`, `.gemini/settings.json`, and `.agents/hooks.json` map native events to `ateam hook`; with `ATEAM_HOOK_SCOPE=user`, `ateam doctor` also accepts one complete local or user-scope file (`.claude/settings.local.json`, `~/.claude/settings.json`, `~/.codex/hooks.json`, `~/.gemini/settings.json`) and names the file under `hook_sources` | `ateam doctor` |
| `verify` | `ateam mcp` exposes only the 2 multiplexed tools (`ateam_state`, `ateam_task`) with `<300` total schema tokens | `ateam doctor` |
| `verify` | `ateam hook` executes normalized lifecycle events in `<10ms` target budget (`doctor` warns `>10ms` and never fails `--check` on it) with zero external runtime dependencies | `ateam doctor` |

## 3. State, OpenSpec, Forge (GitHub/Gitea), and Definition of Done

| Gate | Rule | Enforcement & Test |
| --- | --- | --- |
| `review` | Clarify Deliverable, Scope/non-goals, Definition of Done, and Stop boundary before mutating state | `.agents/protocol.md` |
| `verify+review` | Shared state syncs with GitHub (`gh`/API) or Gitea (API v1) and git worktrees, cached in gitignored `.ateam/state.json` | `ateam state pickup` |
| `verify` | OpenSpec changes/specs validate via `spec:check`, and `Hold:` / caveats (`HALT`, `RED`, `BLOCKED`, `WONTDO`, `OPEN-Q`) are parsed by `spec:queue` | `ateam state spec-check` |
| `review` | Non-trivial work's OpenSpec `proposal.md` stays one page (≤ 60 lines; `spec:check` warns past it), lists the owner's decisions in plain words under `## Decisions you are making by approving` (`spec:check` fails its absence once the change has a `design.md`), and carries `Approved-by:`, empty until the owner's own words fill `<name> (<YYYY-MM-DD>) sha256:<12 hex>`, the digest `spec:queue` prints, which `spec:check` fails once `proposal.md` or `design.md` changes; the change's first task holds `Hold: OPEN-Q proposal awaits owner approval` until that same edit removes it, and an agent whose Stop boundary is proposal approval stops there and hands off | `ateam state spec-check`; review |
| `review` | A non-trivial change declares the `quick` or `design` track at Clarify; `design` is required when it adds a spec Requirement, touches more than one capability under `openspec/specs/`, adds exported surface reachable from an adopting repository, or touches a boot path, durability/ack behavior, or a gate file, and then carries a `design.md` (≤ 120 lines; `spec:check` warns past it) drafted by the read-only `design` skill and approved with the proposal under the one `OPEN-Q` hold | `ateam state spec-check`; review |
| `verify` | `task verify` runs the project's own checks plus `ateam state spec-check`, `ateam test-spec` and `ateam doctor --check` | `task verify` |
| verify+review | Review requires an independent reviewer not weaker than every implementer by model tier, then effort band, optional provider separation and current trusted-base evidence; the dormant configured path adds scoped owner ceiling exceptions | ateam review; .agents/contracts/reviewer.md |
| `merge:check+review` | Non-draft code PRs (any file outside `.md` and `openspec/**/*.{md,yml,yaml,json}`, plus the agent instruction files `AGENTS.md` and `CLAUDE.md` at any depth, `.agents/protocol.md`, `.agents/rules-index.md`, `.claude/agents/`, `.agents/contracts/`, `.agents/skills/` and `.claude/skills/`) carry `implemented-by:` and `reviewed-by:` each naming an agent (`claude`, `codex`, `gemini`) with its model and, once `.agents/review-policy.json` exists, native effort in parentheses (`claude (opus, high)`), the reviewer not weaker by tier then band (`ateam review compare`) and a different agent only when the policy sets `cross_provider`, plus a PR comment review record (`reviewed-by: <agent>` or `### Independent Cross-Agent Review`) naming a PR commit with only clean `main` merges or docs-only commits after it, checked alongside active `main` ruleset and open `class:flake` issues by `ateam review gate` | `ateam review gate` |
| `merge:check+review` | A pull request touching a gate file (a path `scripts/gate-files.sh` lists; run it to see) fails the required `Gate files` check until the owner approves its live head; an agent stops there and hands off `blocked` naming the head, asking last, and posts `gate-change-approved: <sha>` and then the label only on the owner's own yes naming the pull request and that sha; a new gate's path is added to that list | `Gate files` check; `scripts/gate-files.sh` |
| `review` | A PR archives its completed OpenSpec change in a document-only commit after its approving review record and before auto-merge is armed (on Gitea, before it is marked ready); once its required check is green on an up-to-date branch and the squash auto-merge (GitHub or Gitea) has landed, the claiming agent removes its worktree and remote branch (the `main` run is informational), and a review checkout is removed when its record is posted | `.agents/protocol.md` § Close; `ateam state pickup` worktree labels |

## 4. Provenance and the substrate boundary

| Gate | Rule | Enforcement & Test |
| --- | --- | --- |
| `review` | A session that writes Go here never opens, fetches, searches or pastes a fact-only source (GPL, AGPL or EPL TAK code and the upstream `.proto` and XSD files); it works from facts recorded under `openspec/` and `docs/` | review; `PROVENANCE.md` |
| `review` | Wire definitions are written here from recorded facts: our own `.proto`, our own Go structs for CoT XML; no upstream `.proto` or XSD file is committed | review; `PROVENANCE.md` |
| `review` | A new dependency is MIT, BSD, Apache-2.0 or ISC licensed, and a non-trivial file adapted from a permitted source outside C360Studio carries its SPDX header and upstream commit | review; `PROVENANCE.md` |
| `review` | Framework gaps are filed as GitHub issues against `C360Studio/semengine` with mechanism, file:line evidence and our workaround; agents change only this repository | review |
