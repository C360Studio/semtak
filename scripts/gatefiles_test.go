// Package scripts holds the tests for this directory's shell scripts.
package scripts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	liveHead = "0123456789abcdef0123456789abcdef01234567"
	oldHead  = "fedcba9876543210fedcba9876543210fedcba98"
	label    = "gate-change-approved"
)

type file struct {
	Status           string `json:"status"`
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename,omitempty"`
}

func files(paths ...string) []file {
	out := make([]file, len(paths))
	for i, p := range paths {
		out[i] = file{Status: "modified", Filename: p}
	}
	return out
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// comments renders one page of issue comments from login, body pairs.
func comments(t *testing.T, pairs ...string) string {
	t.Helper()
	page := []map[string]any{}
	for i := 0; i < len(pairs); i += 2 {
		page = append(page, map[string]any{"user": map[string]string{"login": pairs[i]}, "body": pairs[i+1]})
	}
	return marshal(t, page)
}

func pull(t *testing.T, head string, changed int, labels ...string) string {
	t.Helper()
	ls := []map[string]string{}
	for _, l := range labels {
		ls = append(ls, map[string]string{"name": l})
	}
	return marshal(t, map[string]any{"head": map[string]string{"sha": head}, "changed_files": changed, "labels": ls})
}

// runGate runs the script for pull request 7 against answers, a map of testdata/gh
// file names to contents, and returns its exit code and combined output.
func runGate(t *testing.T, answers map[string]string, args ...string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range answers {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("./gate-files.sh", append([]string{"7"}, args...)...)
	cmd.Env = append(os.Environ(), "PATH="+fake+":"+os.Getenv("PATH"), "FAKE_GH_DIR="+dir, "ATEAM_GATE_RETRY_WAITS=0 0 0")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

func check(t *testing.T, code int, out string, wantCode int, wantOut string) {
	t.Helper()
	if code != wantCode || !strings.Contains(out, wantOut) {
		t.Errorf("exit %d, want %d with %q; output:\n%s", code, wantCode, wantOut, out)
	}
	if wantCode != 0 && strings.Contains(out, "gate-files: ok:") {
		t.Errorf("a failing check printed an ok line:\n%s", out)
	}
}

// spec: harness / Gate-file changes wait for the owner
func TestGateFileList(t *testing.T) {
	for path, gated := range map[string]bool{
		".github/workflows/ci.yml":     true,
		".github/workflows/new.yml":    true,
		"Taskfile.yml":                 true,
		"scripts/ateam":                true,
		"scripts/gate-files.sh":        true,
		".agents/review-policy.json":   true,
		".agents/hosts/herdr.toml":     true,
		".agents/ateam.json":           true,
		"Taskfile.yml.bak":             false,
		"ui/Taskfile.yml":              false,
		"docs/scripts/x.sh":            false,
		".agents/hosts.md":             false,
		".agents/ateam.json.md":        false,
		".agents/review-policy.json.x": false,
		".github/dependabot.yml":       false,
		"AGENTS.md":                    false,
		"xgithub/workflows/ci.yml":     false,
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			code, out := runGate(t, map[string]string{
				"pull": pull(t, liveHead, 2, "bug"), "files": marshal(t, files("README.md", path)),
			})
			if gated {
				check(t, code, out, 1, "  "+path+"\n")
				check(t, code, out, 1, "waits for cglusky")
			} else {
				check(t, code, out, 0, "touches no gate file at "+liveHead)
			}
		})
	}
}

// spec: harness / Gate-file changes wait for the owner
func TestGateFileApproval(t *testing.T) {
	approve := func(sha string) string { return label + ": " + sha }
	for _, tc := range []struct {
		name     string
		labels   []string
		comments string
		wantCode int
		wantOut  string
	}{
		{"label and comment", []string{"bug", label}, comments(t, "cglusky", approve(liveHead)+"\nPosted on the owner's yes."), 0, "approved by cglusky at " + liveHead},
		{"short uppercase sha", []string{label}, comments(t, "cglusky", " "+approve("0123456789ABCDEF")), 0, "approved by cglusky"},
		{"comment on a later page", []string{label}, comments(t, "cglusky", "hello") + comments(t, "cglusky", approve(liveHead)), 0, "approved by cglusky"},
		{"comment without label", nil, comments(t, "cglusky", approve(liveHead)), 1, "waits for cglusky"},
		{"label name must match exactly", []string{"not-" + label}, comments(t, "cglusky", approve(liveHead)), 1, "waits for cglusky"},
		{"label without comment", []string{label}, comments(t, "cglusky", "LGTM", "cglusky", "see "+approve(liveHead)), 1, "no 'gate-change-approved: <sha>' comment from cglusky"},
		{"sha too short", []string{label}, comments(t, "cglusky", approve(liveHead[:6])), 1, "no 'gate-change-approved: <sha>' comment from cglusky"},
		{"approval of an older head", []string{label}, comments(t, "cglusky", approve(oldHead)), 1, "covers " + oldHead + ", not head " + liveHead},
		{"newest owner comment wins", []string{label}, comments(t, "cglusky", approve(liveHead), "cglusky", approve(oldHead)), 1, "covers " + oldHead},
		{"another account cannot approve", []string{label}, comments(t, "cglusky", approve(oldHead), "stranger", approve(liveHead)), 1, "covers " + oldHead},
		{"another account cannot revoke", []string{label}, comments(t, "cglusky", approve(liveHead), "stranger", approve(oldHead)), 0, "approved by cglusky"},
		{"deleted account is ignored", []string{label}, `[{"user":null,"body":"` + approve(liveHead) + `"}]`, 1, "no 'gate-change-approved: <sha>' comment from cglusky"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, out := runGate(t, map[string]string{
				"pull": pull(t, liveHead, 1, tc.labels...), "files": marshal(t, files("Taskfile.yml")), "comments": tc.comments,
			}, liveHead)
			check(t, code, out, tc.wantCode, tc.wantOut)
		})
	}
}

// spec: harness / Gate-file changes wait for the owner
func TestGateFileEvidence(t *testing.T) {
	var docs []string
	for i := range 100 {
		docs = append(docs, fmt.Sprintf("docs/%03d.md", i))
	}
	firstPage := marshal(t, files(docs...))
	gatePR := pull(t, liveHead, 1, label)
	gateFiles := marshal(t, files("Taskfile.yml"))
	for _, tc := range []struct {
		name     string
		answers  map[string]string
		head     string
		wantCode int
		wantOut  string
	}{
		{"renamed away from a gate path", map[string]string{"pull": pull(t, liveHead, 1), "files": marshal(t, []file{{"renamed", "docs/old.sh", "scripts/old.sh"}})}, "", 1, "  scripts/old.sh\n"},
		{"gate file on a later page", map[string]string{"pull": pull(t, liveHead, 101), "files": firstPage + gateFiles}, "", 1, "  Taskfile.yml\n"},
		{"list cut short", map[string]string{"pull": pull(t, liveHead, 101), "files": firstPage}, "", 2, "incomplete"},
		{"changed_files missing", map[string]string{"pull": `{"head":{"sha":"` + liveHead + `"},"labels":[]}`, "files": "[]"}, "", 2, "incomplete"},
		{"files not a list", map[string]string{"pull": pull(t, liveHead, 1), "files": `{"message":"oops"}`}, "", 2, "not a list of files"},
		{"no head sha", map[string]string{"pull": `{"message":"oops"}`}, "", 2, "no head sha"},
		{"labels missing", map[string]string{"pull": `{"head":{"sha":"` + liveHead + `"},"changed_files":1}`, "files": gateFiles}, "", 2, "could not read the labels"},
		{"comments not a list", map[string]string{"pull": gatePR, "files": gateFiles, "comments": `{"message":"oops"}`}, "", 2, "not a list of comments"},
		{"pull read fails", map[string]string{"pull.fail": "4"}, "", 2, "could not read pull request"},
		{"files read fails", map[string]string{"pull": gatePR, "files.fail": "4"}, "", 2, "could not read the changed files"},
		{"comments read fails", map[string]string{"pull": gatePR, "files": gateFiles, "comments.fail": "4"}, "", 2, "could not read the comments"},
		{"a retried read drops the partial page", map[string]string{"pull": pull(t, liveHead, 1), "files": marshal(t, files("README.md")), "files.fail": "3"}, "", 0, "touches no gate file"},
		{"GitHub catches up with the head", map[string]string{"pull": pull(t, oldHead, 0), "pull.then": pull(t, liveHead, 1), "files": gateFiles}, liveHead, 1, "touches gate files at " + liveHead},
		{"GitHub never reports the head", map[string]string{"pull": pull(t, oldHead, 0), "files": "[]"}, liveHead, 2, "is at head " + oldHead + ", not " + liveHead + ", the head"},
		{"short head argument", map[string]string{"pull": gatePR, "files": "[]"}, liveHead[:7], 2, "not a full lowercase 40-hex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var args []string
			if tc.head != "" {
				args = []string{tc.head}
			}
			code, out := runGate(t, tc.answers, args...)
			check(t, code, out, tc.wantCode, tc.wantOut)
		})
	}
}

// A count that matches must not hide a file row, a page or a name the script
// could not judge.
//
// spec: harness / Gate-file changes wait for the owner
func TestGateFileMalformedAnswers(t *testing.T) {
	const notFiles, notComments = "not a list of files", "not a list of comments"
	gateFiles := marshal(t, files("Taskfile.yml"))
	for _, tc := range []struct {
		name     string
		answers  map[string]string
		wantCode int
		wantOut  string
	}{
		{"rename without a source", map[string]string{"files": `[{"status":"renamed","filename":"docs/old.sh"}]`}, 2, notFiles},
		{"rename with a null source", map[string]string{"files": `[{"status":"renamed","filename":"docs/old.sh","previous_filename":null}]`}, 2, notFiles},
		{"rename with an empty source", map[string]string{"files": `[{"status":"renamed","filename":"docs/old.sh","previous_filename":""}]`}, 2, notFiles},
		{"empty source on another status", map[string]string{"files": `[{"status":"modified","filename":"docs/a.md","previous_filename":""}]`}, 2, notFiles},
		{"empty filename", map[string]string{"files": `[{"status":"modified","filename":""}]`}, 2, notFiles},
		{"status missing, so a rename cannot be told", map[string]string{"files": `[{"filename":"docs/old.sh"}]`}, 2, notFiles},
		{"no files page", map[string]string{"pull": pull(t, liveHead, 0), "files": ""}, 2, notFiles},
		{"an empty files page is an answer", map[string]string{"pull": pull(t, liveHead, 0), "files": "[]"}, 0, "touches no gate file"},
		{"ordinary rename", map[string]string{"files": marshal(t, []file{{"renamed", "docs/b.md", "docs/a.md"}})}, 0, "touches no gate file"},
		{"newline in a docs path", map[string]string{"files": marshal(t, files("docs/example\nTaskfile.yml"))}, 0, "touches no gate file"},
		{"newline in a docs rename source", map[string]string{"files": marshal(t, []file{{"renamed", "docs/b.md", "docs/example\nTaskfile.yml"}})}, 0, "touches no gate file"},
		{"name that only ends in a newline", map[string]string{"files": marshal(t, files("Taskfile.yml\n"))}, 0, "touches no gate file"},
		{"newline in a gate path", map[string]string{"files": marshal(t, files("scripts/a\nb.sh"))}, 1, "  scripts/a\\nb.sh\n"},
		{"newline in a label name", map[string]string{"pull": pull(t, liveHead, 1, "x\n"+label), "files": gateFiles, "comments": comments(t, "cglusky", label+": "+liveHead)}, 1, "waits for cglusky"},
		{"label not an object", map[string]string{"pull": `{"head":{"sha":"` + liveHead + `"},"changed_files":1,"labels":["` + label + `"]}`, "files": gateFiles}, 2, "could not read the labels"},
		{"no comments page", map[string]string{"pull": pull(t, liveHead, 1, label), "files": gateFiles, "comments": ""}, 2, notComments},
		{"approval below the first line", map[string]string{"pull": pull(t, liveHead, 1, label), "files": gateFiles, "comments": comments(t, "cglusky", "No.\n"+label+": "+liveHead)}, 1, "no 'gate-change-approved: <sha>' comment from cglusky"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := tc.answers["pull"]; !ok {
				tc.answers["pull"] = pull(t, liveHead, 1)
			}
			code, out := runGate(t, tc.answers)
			check(t, code, out, tc.wantCode, tc.wantOut)
		})
	}
}

// A jq that fails must never read as "no gate file".
//
// spec: harness / Gate-file changes wait for the owner
func TestGateFileMatchFailure(t *testing.T) {
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Fatal(err)
	}
	// Fails only the call that matches paths, told by its use of $gate.
	shim := "#!/bin/sh\ncase \"$*\" in *'test($gate)'*) exit 5 ;; esac\nexec '" + jq + "' \"$@\"\n"
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "jq"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	code, out := runGate(t, map[string]string{"pull": pull(t, liveHead, 1), "files": marshal(t, files("Taskfile.yml"))})
	check(t, code, out, 2, "could not match the changed files")
}

// spec: harness / Gate files is enforced on main
func TestGateFilesWorkflow(t *testing.T) {
	for path, wants := range map[string][]string{
		"../.github/workflows/gate-files.yml": {
			"\non:\n  pull_request:\n",
			"\n    branches: [main]\n",
			"\n    types: [opened, synchronize, reopened, ready_for_review, labeled, unlabeled, edited]\n",
			"\npermissions:\n  contents: read\n  pull-requests: read\n\njobs:\n",
			"    name: ${{ github.event.pull_request.draft && github.event.action != 'unlabeled' && 'Gate files (draft, skipped)' || 'Gate files' }}\n    if: ${{ !github.event.pull_request.draft || github.event.action == 'unlabeled' }}\n",
			"        with:\n          ref: ${{ github.event.pull_request.base.sha }}\n          persist-credentials: false\n",
			"        if: ${{ hashFiles('scripts/gate-files.sh') == '' }}\n",
			"          HEAD_SHA: ${{ github.event.pull_request.head.sha }}\n        run: scripts/gate-files.sh \"$PR_NUMBER\" \"$HEAD_SHA\"\n",
		},
		"../.github/workflows/merge-check.yml": {"ATEAM_REQUIRED_CHECKS: Required,Merge check,Gate files\n"},
		"../Taskfile.yml":                      {"ATEAM_REQUIRED_CHECKS:-Required,Merge check,Gate files}"},
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
	}
}
