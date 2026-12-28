package gitrepo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type args = map[string]any

func TestToolResults(t *testing.T) {
	repo, ids := cloneDemo(t)

	for _, test := range []struct {
		name    string
		tool    string
		args    args
		want    []string
		without []string
	}{
		{"branches", "git_branches", args{},
			[]string{"Default branch: main", "wip | last commit 2026-01-11T12:00:00", "ahead, behind: 1 2", "ahead, behind: 0 1"}, nil},

		{"log lists everything", "git_log", args{},
			[]string{"4 commits match", "Merge side", "Add side", "Change two", "Add app", "| Ada |", "2 files changed"},
			[]string{"Start wip", "ada@example.com"}},
		{"log by time", "git_log", args{"since": "2026-01-10T00:00:00Z", "until": "2026-01-11T00:00:00Z"},
			[]string{"1 commits match", "Change two"}, []string{"Add app", "Add side"}},
		{"log time zones", "git_log", args{"since": "2026-01-10T14:00:00+02:00", "until": "2026-01-10T14:00:00+02:00"},
			[]string{"1 commits match", "Change two"}, nil},
		{"log without merges", "git_log", args{"no_merges": true},
			[]string{"3 commits match"}, []string{"Merge side"}},
		{"log first parent", "git_log", args{"first_parent": true},
			[]string{"3 commits match", "Merge side"}, []string{"Add side"}},
		{"log of a branch's own commits", "git_log", args{"ref": "wip", "exclude_ref": "main"},
			[]string{"1 commits match", "Start wip"}, []string{"Change two"}},
		{"log by path", "git_log", args{"path": "src"},
			[]string{"2 commits match"}, []string{"Add side"}},
		{"log limit", "git_log", args{"limit": 1},
			[]string{"4 commits match", "At most 1"}, []string{"Add app"}},

		{"show", "git_show", args{"commit": ids.second, "path": "src"},
			[]string{"The reason is in the body.", "src/app.txt", "-two", "+2"}, []string{"big.txt", "ada@example.com"}},
		{"show a merge", "git_show", args{"commit": ids.merge},
			[]string{"Merge side", "+side"}, nil},
		{"show stat only", "git_show", args{"commit": ids.second, "stat_only": true},
			[]string{"src/app.txt", "big.txt"}, []string{"+2"}},

		{"diff", "git_diff", args{"from": ids.first, "path": "src/app.txt"},
			[]string{"-two", "+2"}, []string{"side.txt"}},
		{"diff from nothing", "git_diff", args{"to": ids.first, "stat_only": true},
			[]string{"src/app.txt", "4 files changed"}, nil},
		{"diff with no change", "git_diff", args{"from": "main"},
			[]string{"No differences."}, nil},

		{"read file", "read_file", args{"path": "src/app.txt"},
			[]string{"Lines 1-3 of 3:\none\n2\nthree\n"}, nil},
		{"read old version", "read_file", args{"path": "src/app.txt", "ref": ids.first},
			[]string{"two"}, nil},
		{"read some lines", "read_file", args{"path": "src/app.txt", "start_line": 2, "line_count": 1},
			[]string{"Lines 2-2 of 3:\n2\n"}, []string{"one", "three"}},
		{"read past the end", "read_file", args{"path": "src/app.txt", "start_line": 3, "line_count": 99},
			[]string{"Lines 3-3 of 3:\nthree\n"}, nil},
		{"read root", "read_file", args{},
			[]string{"tree src", "blob side.txt"}, nil},
		{"read directory", "read_file", args{"path": "src/"},
			[]string{"blob app.txt"}, nil},
		{"read binary", "read_file", args{"path": "logo.bin"},
			[]string{"binary"}, []string{"\x00"}},
		{"read empty", "read_file", args{"path": "empty.txt"},
			[]string{"empty"}, nil},
		{"read other encodings", "read_file", args{"path": "latin1.txt"},
			[]string{"caf\uFFFD"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := call(t, repo, test.tool, test.args)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range test.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in:\n%s", want, got)
				}
			}
			for _, without := range test.without {
				if strings.Contains(got, without) {
					t.Errorf("unexpected %q in:\n%s", without, got)
				}
			}
		})
	}
}

func TestToolsCutOffLongOutput(t *testing.T) {
	repo, ids := cloneDemo(t)
	for name, args := range map[string]args{
		"git_show":  {"commit": ids.second},
		"git_diff":  {"from": ids.first},
		"read_file": {"path": "big.txt"},
	} {
		got, err := call(t, repo, name, args)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.Contains(got, "[Output cut off here.") || len(got) > maxToolOutput+500 || !utf8.ValidString(got) {
			t.Errorf("%s returned %d bytes, ending %q", name, len(got), got[max(0, len(got)-100):])
		}
	}
}

func TestToolsRejectBadArguments(t *testing.T) {
	repo, _ := cloneDemo(t)
	planted := filepath.Join(t.TempDir(), "planted")

	for _, test := range []struct {
		tool string
		args args
	}{
		{"git_log", args{"ref": "nope"}},
		{"git_log", args{"ref": "main..wip"}},
		{"git_log", args{"ref": "^main"}},
		{"git_log", args{"ref": "--all"}},
		{"git_log", args{"ref": "--output=" + planted}},
		{"git_log", args{"exclude_ref": "--all"}},
		{"git_log", args{"since": "yesterday"}},
		{"git_log", args{"since": "--all"}},
		{"git_log", args{"command": "status"}},
		{"git_show", args{}},
		{"git_show", args{"commit": "--output=" + planted}},
		{"git_show", args{"commit": "main:src/app.txt"}},
		{"git_diff", args{"from": "--output=" + planted}},
		{"git_diff", args{"to": "--no-index"}},
		{"read_file", args{"path": "missing.txt"}},
		{"read_file", args{"path": "../../../../etc/passwd"}},
		{"read_file", args{"path": "/etc/passwd"}},
		{"read_file", args{"path": "src/app.txt", "ref": "--batch"}},
		{"read_file", args{"path": "src/app.txt", "start_line": 4}},
	} {
		if got, err := call(t, repo, test.tool, test.args); err == nil {
			t.Errorf("%s %v returned:\n%s", test.tool, test.args, got)
		}
	}

	// After "--", an option is only the name of a file that doesn't exist.
	for _, name := range []string{"git_log", "git_diff"} {
		if _, err := call(t, repo, name, args{"path": "--output=" + planted}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(planted); err == nil {
		t.Error("a tool wrote a file")
	}
}

// Guards against a schema that offers an argument the code doesn't accept.
func TestSchemasMatchTheCode(t *testing.T) {
	repo, _ := cloneDemo(t)
	for _, tool := range repo.Tools() {
		if _, err := json.Marshal(tool.Schema); err != nil {
			t.Errorf("%s: %v", tool.Name, err)
		}
		for property := range tool.Schema["properties"].(map[string]any) {
			_, err := call(t, repo, tool.Name, args{property: nil})
			if err != nil && strings.Contains(err.Error(), "invalid arguments") {
				t.Errorf("%s.%s: %v", tool.Name, property, err)
			}
		}
	}
}
