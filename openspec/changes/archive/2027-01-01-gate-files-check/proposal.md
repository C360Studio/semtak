# Proposal: gate-files-check
Approved-by: Coby Leuschke (2027-01-01) sha256:3b135e689926

## Track

`design`: it adds and edits gate files (`.github/workflows/`, `Taskfile.yml`, `scripts/`) and adds the first `harness` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Which files need your approval (D1).** Changing a CI workflow, the Taskfile, anything in the scripts folder, the review policy, a reviewer launch manifest, or the pinned ateam version blocks the pull request until you approve it. The issue did not list the pinned version; I added it because that program is the merge judge. The cost is one approval from you for every ateam upgrade.
- **The check uses the rules already on main (D2).** A pull request that loosens the list of protected files is judged by the old list, so it cannot excuse itself by accident. This pull request is the one exception, because main has no such rules yet. A pull request that rewrites the check's own workflow can still get past it; review remains the control there.
- **Only your GitHub account can approve (D3).** This repository is public and anyone can comment on it, so an approval comment counts only when it comes from your account. Agents here use your account too, so this keeps strangers out; it does not prove that you, and not an agent, wrote the comment.
- **The agent changes the protection on main, once (D4).** Just before this pull request is marked ready, the developer run creates the approval label and adds the new check to the rules protecting main, using your admin login. From then until this lands, no other pull request can merge, and one opened earlier must take in main first.

## Why

#14: `ci.yml` and `merge-check.yml` run from the pull request's own copy, so a pull request that weakens a gate is judged by the weakened gate. Review is the only control today (`.github/workflows/merge-check.yml:10-14`).

## What Changes

1. `scripts/gate-files.sh`, adapted from ateam `bac23a4` (MIT, same owner): GitHub only, this repository's list, and the approver's login.
2. `.github/workflows/gate-files.yml`: the `Gate files` job.
3. `Gate files` joins `ATEAM_REQUIRED_CHECKS` in `merge-check.yml` and the `merge:check` default in `Taskfile.yml`; the stale header comment in `merge-check.yml` is corrected.
4. Go tests in `scripts/` that run the script against a fake `gh` and pin the workflow.
5. `AGENTS.md` and `.agents/rules-index.md`: one row saying when an agent stops for approval, pointing at the script for the list.
6. Outside the tree: the `gate-change-approved` label and the `main` ruleset (D4).

## Scope & Non-Goals

- **Non-goals:** proving who typed an approval; Gitea; gating `AGENTS.md`, contracts, skills or lint settings, which stay under review; any change to ateam itself.
- The host manifest comments named in the issue's comment become true as they stand, so they are not edited.

## Definition of Done

- The issue's four points hold, shown by the tests and by this pull request's own runs: `Gate files` red before approval, green after it, and red again on a later push.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
