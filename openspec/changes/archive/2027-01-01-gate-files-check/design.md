# Design: gate-files-check

Drafted by claude (opus, medium) in the developer run, under the design skill. The owner rules; every decision is open with a recommendation.

## Context

Read this session at `f217833`:

- `.github/workflows/merge-check.yml:10-14`: the workflow is read from the pull request's merge ref because the repository is public; "review is the control until a Gate files check exists".
- `merge-check.yml:51,99` check out the base commit, and `:67,115` install ateam at the base's pin, so the merge judge never comes from the pull request. `:121` pins `ATEAM_REQUIRED_CHECKS: Required,Merge check`.
- `Taskfile.yml:119` repeats that default for a local `task merge:check`. `Taskfile.yml:13-14` reads the ateam pin from `.agents/ateam.json`.
- `.github/workflows/ci.yml:69-72` runs `task verify` from the pull request's `Taskfile.yml`.
- `.agents/protocol.md:60` defines a gate file as a path `scripts/gate-files.sh` matches. `.agents/contracts/developer.md:17` has the run post the comment first and then the label, on the owner's yes naming the head.
- `scripts/` holds only `ateam`; no `*.go` file there. `openspec/specs/` is empty, so `harness` is a new capability.
- Live ruleset 31036051 (`main-required-checks`) requires `Required` and `Merge check`, strict, with no bypass actor. The label `gate-change-approved` does not exist.
- The repository is public. To an unauthenticated reader, the owner's comment on #14 has `author_association: CONTRIBUTOR`, because the organization membership is private.
- Upstream at ateam `bac23a4`: `scripts/gate-files.sh` (169 lines, about 30 for Gitea) and `.github/workflows/gate-files.yml`, which runs the script from the pull request's tree and accepts an approval comment from any account.

## Goals / Non-Goals

**Goals:** a gate-file change cannot merge without an owner approval of its live head; the list lives in one place; dropping the check from the ruleset is noticed.
**Non-Goals:** stopping a pull request that rewrites `gate-files.yml` itself (GitHub runs the pull request's copy on `pull_request`, and `pull_request_target` is blocked by default in public repositories); proving who typed an approval on a shared login; Gitea.

## Decisions

### D1. The list

- **A (recommended): the issue's five plus `.agents/ateam.json`**: `.github/workflows/`, `Taskfile.yml`, `scripts/`, `.agents/review-policy.json`, `.agents/hosts/`. `.agents/ateam.json` picks the binary that runs `review gate`, `spec-check`, `test-spec` and `doctor`; upstream gates the equivalent source (`internal/review/`). Cost: one owner approval per ateam upgrade.
- **B: the issue's five only.** Upgrades need review alone, but a pin to a weaker release passes without the owner and judges every later pull request.
- **Adopter seam:** the list is one regex in the script. `AGENTS.md` and the spec point to it. A developer who adds a new gate elsewhere and does nothing leaves it ungated, so the `AGENTS.md` row says to extend the list.

### D2. Which copy of the script judges

- **A (recommended): the base commit's**, as `merge-check.yml` does. A mistaken edit to the regex is judged by the old regex. The base has no script until this lands, so the job falls back to the pull request's copy only when the base has none. Cost: one conditional checkout step, unused after landing.
- **B: the pull request's** (upstream). One step fewer, but a pull request that narrows the list passes itself.
- **Adopter seam:** a change to the script takes effect after it merges, not on its own pull request.

### D3. Whose comment counts

- **A (recommended): a login constant in the script (`cglusky`).** Comments from other accounts are ignored, for approving and for revoking. Cost: a new approver is a gate-file change.
- **B: any account** (upstream). The label needs triage rights, but it stays on after a push, so on a public repository an outside contributor whose pull request was approved once could push again and approve the new head with a comment.
- **C: filter by `author_association`.** Does not work here: the owner reads as `CONTRIBUTOR`, the same as an outsider with one merged pull request.
- **Adopter seam:** the failure line names the login, so a comment from another account fails with the reason.

### D4. Turning the check on

- **A (recommended): one pull request; the developer run creates the label and adds `Gate files` to ruleset 31036051 just before marking ready.** The new `ATEAM_REQUIRED_CHECKS` fails `Merge check` until the ruleset requires it, so the ruleset must change before the review record lands. Until this merges, every other pull request lacks the check and is blocked. If the host refuses the change, the run hands off `blocked` and the owner makes it. Undo: remove the context from the ruleset.
- **B: two pull requests**, the workflow first and the requirement second. Nothing else is blocked, but it needs two reviews and two owner approvals, and the check is advisory in between.
- **C: the owner edits the ruleset by hand** at the same moment. Same effect, one more owner action.
- **Adopter seam:** if the check is later dropped from the ruleset, `Merge check` fails and names it.

## Risks / Trade-offs

- A skipped job named `Gate files` counts as passing on GitHub. On a draft the job is renamed, so a draft head carries no pass; a hand-edited skip is review's to catch.
- Only label, push, ready and edit events rerun the check, not comments. The contract's order (comment, then label) covers it.
- Forge reads can fail. Each gets four attempts and then exits 2; an incomplete file list also exits 2, never "no gate file".
- Generated tests: not used. The path list is a short regex with no stated law and no history; named cases at each path's boundary are enough.

## Migration Plan

D4's order: push, create the label, update the ruleset, mark ready. `Gate files` stays red until the owner approves the final head, asked last.

## Open Questions

None beyond D1 to D4, each with its recommended option above.
