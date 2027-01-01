# harness Specification

## Purpose
The gates around a merge to `main` that this repository adds to ateam: which changes wait for the owner, and how that is enforced.
## Requirements
### Requirement: Gate-file changes wait for the owner

The `Gate files` check SHALL fail a pull request that touches a gate file until the pull request carries the label `gate-change-approved` and the owner account's newest approval comment names its live head. `scripts/gate-files.sh` SHALL be the only place the gate files are listed.

#### Scenario: Gate file without approval

- **GIVEN** a pull request whose changed files, or a rename's previous path, match the list in `scripts/gate-files.sh`
- **WHEN** the check runs and the label or the owner's comment is missing
- **THEN** it fails and names the gate files and what is missing

#### Scenario: Approval covers one head

- **GIVEN** a gate-file pull request with the label and an owner comment `gate-change-approved: <sha>` naming its live head
- **WHEN** the check runs
- **THEN** it passes
- **AND** after a new push it fails, naming the approved commit and the new head

#### Scenario: Comment from another account

- **WHEN** an account other than the owner's posts `gate-change-approved: <sha>`
- **THEN** the comment neither approves the pull request nor revokes an approval

#### Scenario: No gate file

- **WHEN** a pull request touches no gate file
- **THEN** the check passes without a label or a comment

#### Scenario: Incomplete evidence

- **WHEN** a forge read keeps failing, the file list is malformed or shorter than the pull request's file count, or the forge does not report the head the check was started for
- **THEN** the check fails as unavailable and never reports that no gate file was touched

### Requirement: Gate files is enforced on main

The `main` ruleset SHALL require `Gate files`, and the `Merge check` SHALL fail when it does not. The `Gate files` workflow SHALL judge with the base commit's script whenever the base has one.

#### Scenario: Check dropped from the ruleset

- **WHEN** the `main` ruleset stops requiring `Gate files`
- **THEN** `Merge check` fails and names `Gate files`

#### Scenario: Pull request edits the list

- **GIVEN** a base commit that has `scripts/gate-files.sh`
- **WHEN** a pull request removes a path from the list
- **THEN** the base commit's list judges that pull request

#### Scenario: Draft pull request

- **WHEN** the workflow runs for a draft and the event is not a label removal
- **THEN** the job is skipped under a name other than `Gate files`, so the draft's head carries no passing check

