# Tasks: gate-files-check

## 1. Approval

- [x] 1.1 Owner approves the proposal and design.

## 2. Implementation

- [x] 2.1 `scripts/gate-files.sh`, adapted from ateam `bac23a4` without its Gitea branch, with the D1 list and the D3 login (premise: `scripts/` holds only `ateam`; `.agents/protocol.md:60` names this path). Accept: each listed path fails without the label, and near-miss names (`Taskfile.yml.bak`, `ui/Taskfile.yml`, `.agents/hosts.md`) do not match.
- [x] 2.2 `.github/workflows/gate-files.yml`: `pull_request` on `main` with `labeled`, `unlabeled` and `edited`, read-only permissions, the base commit's script with the D2 fallback, and a renamed job on drafts (premise: `merge-check.yml:51,99` check out the base). Accept: a test pins each of these.
- [x] 2.3 Add `Gate files` at `merge-check.yml:121` and `Taskfile.yml:119`, and correct the comment at `merge-check.yml:10-14`. Accept: a test fails when either list lacks it.
- [x] 2.4 `scripts/gatefiles_test.go` runs the script against a fake `gh`: approval, older head, other account, renamed path, later page, short list, failed read, head mismatch. Accept: copy-and-checksum mutations of the regex, login, head comparison and file count are reported as `detection`.
- [x] 2.5 One row in `AGENTS.md` § 3 and its twin in `.agents/rules-index.md` (premise: `ateam doctor` compares the row counts). Accept: `task ateam:doctor` green and `AGENTS.md` under 24,000 bytes.
- [x] 2.6 `task verify` green on a clean tree; results recorded on the pull request.

- [x] 2.7 Review round 1 (premise: the record at https://github.com/C360Studio/semtak/pull/15#issuecomment-8290979695): an absent page, an empty path or a rename without its source exits 2; paths and label names are matched whole, so a newline never splits one; a failed match exits 2. Accept: `TestGateFileMalformedAnswers` and `TestGateFileMatchFailure` fail on the previous script.

## 3. Turn on and close

- [x] 3.1 Create the label `gate-change-approved`, add `Gate files` to ruleset 31036051 and mark the pull request ready (D4). Accept: reading the ruleset back shows three required checks, still strict, and nothing else changed.
- [x] 3.2 After the approving review record, archive this change in a document-only commit with its spec synced, hand off `holding`, and ask the owner for `gate-change-approved` on the live head last.
