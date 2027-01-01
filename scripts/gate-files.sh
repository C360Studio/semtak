#!/usr/bin/env bash
# Gate files check. .github/workflows/gate-files.yml runs the base commit's copy
# on every pull request, so an edit here takes effect once it has merged.
# Adapted from C360Studio/ateam scripts/gate-files.sh at bac23a4, GitHub only.
#
# A pull request whose changed files (or a rename's previous path) match the
# list below fails until it carries the approval label and the owner account's
# newest comment starting "gate-change-approved: <sha>" names the live head, so
# a later push fails until the owner approves again. Agents here share the
# owner's login: the approval is an attestation, not proof of who typed it.
#
# Usage: gate-files.sh <pr-number> [<head-sha>]
# With a head, the check judges only once GitHub reports that head: right after
# a push it can still serve the previous head and its file list.
# Exit 0 passes, 1 waits for the owner, 2 means it could not tell; an unreadable
# or incomplete answer never counts as "no gate file". Needs gh and jq.
set -uo pipefail

# The one list of gate files. Add a path here when you add a gate. jq matches it
# against each whole path: \A and \z, because a path may contain a newline.
readonly gate='\A(\.github/workflows/|Taskfile\.yml\z|scripts/|\.agents/review-policy\.json\z|\.agents/hosts/|\.agents/ateam\.json\z)'
# The only account whose comments count: anyone can comment on a public
# repository, and the owner's author_association reads CONTRIBUTOR there.
readonly owner=cglusky
readonly approval=gate-change-approved

pr=${1:-}
want=${2:-}
case "$pr" in
  '' | *[!0-9]*) echo "gate-files: usage: gate-files.sh <pr-number> [<head-sha>]" >&2; exit 2 ;;
esac
if [ -n "$want" ] && ! printf '%s' "$want" | grep -qxE '[0-9a-f]{40}'; then
  echo "gate-files: usage: the head '$want' is not a full lowercase 40-hex commit sha" >&2
  exit 2
fi

unavailable() {
  echo "gate-files: unavailable: $*" >&2
  exit 2
}

# ATEAM_GATE_RETRY_WAITS replaces the waits for tests; the workflow never sets it.
readonly waits=${ATEAM_GATE_RETRY_WAITS-5 15 40}

# retry runs one read up to four times, so one transient GitHub error does not
# decide the check. Each attempt's output is kept apart, so pages a failed
# --paginate attempt printed never reach the next.
retry() {
  local wait out
  for wait in $waits ''; do
    if out=$("$@"); then
      printf '%s\n' "$out"
      return 0
    fi
    [ -z "$wait" ] && break
    echo "gate-files: a read of pull request #$pr failed; trying again in ${wait}s" >&2
    sleep "$wait"
  done
  return 1
}

read_head() {
  pull=$(retry gh api "repos/{owner}/{repo}/pulls/$pr") || unavailable "could not read pull request #$pr"
  head=$(printf '%s' "$pull" | jq -er '.head.sha | select(type == "string" and test("\\A[0-9a-f]{40}\\z"))') ||
    unavailable "pull request #$pr has no head sha"
}
read_head
if [ -n "$want" ]; then
  for wait in $waits ''; do
    [ "$head" = "$want" ] && break
    [ -z "$wait" ] && unavailable "pull request #$pr is at head $head, not $want, the head this check was started for"
    echo "gate-files: pull request #$pr is at head $head, not $want; reading it again in ${wait}s" >&2
    sleep "$wait"
    read_head
  done
fi

pages=$(retry gh api --paginate "repos/{owner}/{repo}/pulls/$pr/files?per_page=100") ||
  unavailable "could not read the changed files of pull request #$pr"
# No page at all, an empty path, or a rename without its source is not a list
# the check can judge.
list=$(printf '%s' "$pages" | jq -c -s '
  def path: type == "string" and . != "";
  if length > 0 and all(.[]; type == "array" and all(.[]; type == "object" and (.filename | path) and (.status | path)
    and (if .status == "renamed" or .previous_filename != null then .previous_filename | path else true end)))
  then add else error("not pages of files") end') ||
  unavailable "the changed files of pull request #$pr are not a list of files"
# GitHub stops the listing at 3,000 files, and a gate file past the cut would
# read as "no gate file", so the list must be as long as changed_files says.
count=$(printf '%s' "$list" | jq length)
printf '%s' "$pull" | jq -e --argjson n "$count" '.changed_files == $n' >/dev/null ||
  unavailable "the file list of pull request #$pr is incomplete or its changed_files is missing"

# One line per path, escaped as in JSON.
touched=$(printf '%s' "$list" | jq -r --arg gate "$gate" '[.[] | .filename, (.previous_filename // empty) | select(test($gate))] | unique[] | "  " + tojson[1:-1]') ||
  unavailable "could not match the changed files of pull request #$pr"
if [ -z "$touched" ]; then
  echo "gate-files: ok: pull request #$pr touches no gate file at $head"
  exit 0
fi
echo "gate-files: pull request #$pr touches gate files at $head:"
printf '%s\n' "$touched"

labelled=$(printf '%s' "$pull" | jq -r --arg a "$approval" '.labels | if type == "array" then any(.[]; .name == $a) else error("no labels") end') ||
  unavailable "could not read the labels of pull request #$pr"
if [ "$labelled" != true ]; then
  echo "gate-files: FAIL: a gate-file change waits for $owner to approve it with a comment and the label $approval" >&2
  exit 1
fi

comments=$(retry gh api --paginate "repos/{owner}/{repo}/issues/$pr/comments?per_page=100") ||
  unavailable "could not read the comments of pull request #$pr"
# The owner's newest approval comment wins, so a later one for an older sha revokes.
approved=$(printf '%s' "$comments" | jq -r -s --arg a "$approval" --arg o "$owner" 'if length > 0 and all(.[]; type == "array" and all(.[]; type == "object")) then [.[][] | select(.user.login == $o) | (.body // "") | sub("\\A\\s+"; "") | capture("\\A" + $a + ": (?<sha>[0-9a-fA-F]{7,40})(?![0-9a-zA-Z])")? | .sha | ascii_downcase] | last // "" else error("not pages of comments") end') ||
  unavailable "the comments of pull request #$pr are not a list of comments"
again="$owner posts '$approval: $head' and then re-applies the label $approval"
if [ -z "$approved" ]; then
  echo "gate-files: FAIL: labelled $approval, but no '$approval: <sha>' comment from $owner names a commit; $again" >&2
  exit 1
fi
case "$head" in
  "$approved"*) echo "gate-files: ok: labelled $approval and approved by $owner at $head" ;;
  *)
    echo "gate-files: FAIL: the approval covers $approved, not head $head; $again" >&2
    exit 1
    ;;
esac
