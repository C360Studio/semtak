# Tasks: gate-files-check

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 `scripts/gate-files.sh`, adapted from ateam `bac23a4` without its Gitea branch, with the D1 list and the D3 login (premise: `scripts/` holds only `ateam`; `.agents/protocol.md:60` names this path). Accept: each listed path fails without the label, and near-miss names (`Taskfile.yml.bak`, `ui/Taskfile.yml`, `.agents/hosts.md`) do not match.
- [ ] 2.2 `.github/workflows/gate-files.yml`: `pull_request` on `main` with `labeled`, `unlabeled` and `edited`, read-only permissions, the base commit's script with the D2 fallback, and a renamed job on drafts (premise: `merge-check.yml:51,99` check out the base). Accept: a test pins each of these.
- [ ] 2.3 Add `Gate files` at `merge-check.yml:121` and `Taskfile.yml:119`, and correct the comment at `merge-check.yml:10-14`. Accept: a test fails when either list lacks it.
- [ ] 2.4 `scripts/gatefiles_test.go` runs the script against a fake `gh`: approval, older head, other account, renamed path, later page, short list, failed read, head mismatch. Accept: copy-and-checksum mutations of the regex, login, head comparison and file count are reported as `detection`.
- [ ] 2.5 One row in `AGENTS.md` § 3 and its twin in `.agents/rules-index.md` (premise: `ateam doctor` compares the row counts). Accept: `task ateam:doctor` green and `AGENTS.md` under 24,000 bytes.
- [ ] 2.6 `task verify` green on a clean tree; results recorded on the pull request.

## 3. Turn on and close

- [ ] 3.1 Create the label `gate-change-approved`, add `Gate files` to ruleset 31036051 and mark the pull request ready (D4). Accept: reading the ruleset back shows three required checks, still strict, and nothing else changed.
- [ ] 3.2 After the approving review record, archive this change in a document-only commit with its spec synced, hand off `holding`, and ask the owner for `gate-change-approved` on the live head last.
