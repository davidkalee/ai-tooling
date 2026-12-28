package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

var testRepo = Repo{owner: "octo", name: "demo"}

// source is a small repo for tests to clone.
type source struct {
	t   *testing.T
	dir string
}

func (s source) git(date string, args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com", "GIT_AUTHOR_DATE="+date,
		"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com", "GIT_COMMITTER_DATE="+date,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func (s source) commit(date, message string, files map[string]string) string {
	s.t.Helper()
	for name, content := range files {
		path := filepath.Join(s.dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
	s.git(date, "add", "-A")
	s.git(date, "commit", "-q", "-m", message)
	return s.git(date, "rev-parse", "HEAD")
}

const (
	day1 = "2026-01-01T12:00:00Z"
	day2 = "2026-01-10T12:00:00Z"
	day3 = "2026-01-11T12:00:00Z"
	day4 = "2026-01-12T12:00:00Z"
)

// commits holds the IDs of the test repo's commits.
type commits struct{ first, second, merge string }

// cloneDemo builds this history and clones it:
//
//	first (day1) -- second (day2) -- merge (day4)   main
//	                      \-- side (day3) --/
//	                      \-- wip (day3)            wip, not merged
func cloneDemo(t *testing.T) (gitRepo, commits) {
	t.Helper()
	root := t.TempDir()
	s := source{t, filepath.Join(root, "octo", "demo.git")}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s.git(day1, "init", "-q", "-b", "main")

	var ids commits
	ids.first = s.commit(day1, "Add app", map[string]string{
		"src/app.txt": "one\ntwo\nthree\n",
		"logo.bin":    "\x00\x01",
		"empty.txt":   "",
		"latin1.txt":  "caf\xe9\n",
	})
	ids.second = s.commit(day2, "Change two\n\nThe reason is in the body.", map[string]string{
		"src/app.txt": "one\n2\nthree\n",
		"big.txt":     strings.Repeat("0123456789abcde\n", 10_000),
	})
	s.git(day3, "switch", "-q", "-c", "wip")
	s.commit(day3, "Start wip", map[string]string{"wip.txt": "wip\n"})
	s.git(day3, "switch", "-q", "-c", "side", "main")
	s.commit(day3, "Add side", map[string]string{"side.txt": "side\n"})
	s.git(day4, "switch", "-q", "main")
	s.git(day4, "merge", "-q", "--no-ff", "-m", "Merge side", "side")
	ids.merge = s.git(day4, "rev-parse", "HEAD")

	clone, err := cloner{baseURL: "file://" + root}.clone(t.Context(), testRepo, filepath.Join(t.TempDir(), "clone"))
	if err != nil {
		t.Fatal(err)
	}
	return clone, ids
}

func TestCloneReportsAMissingRepo(t *testing.T) {
	_, err := cloner{baseURL: "file://" + t.TempDir()}.clone(t.Context(), testRepo, filepath.Join(t.TempDir(), "clone"))
	if err == nil || !strings.Contains(err.Error(), "clone octo/demo") {
		t.Fatalf("got %v", err)
	}
}

func TestCloneStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (cloner{baseURL: "file://" + t.TempDir()}).clone(ctx, testRepo, t.TempDir()); err == nil {
		t.Fatal("want an error")
	}
}

func TestCloneSendsTheTokenAndKeepsItOutOfErrors(t *testing.T) {
	const token = "test-token"
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
	var authorized atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == want && r.URL.Path == "/octo/demo.git/info/refs" {
			authorized.Store(true)
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	_, err := cloner{baseURL: server.URL, token: token}.clone(t.Context(), testRepo, filepath.Join(t.TempDir(), "clone"))
	if !authorized.Load() {
		t.Error("the server didn't get the token")
	}
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), want) {
		t.Errorf("the error shows the token: %v", err)
	}
}

func TestCloneExplainsARefusedLogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	for _, token := range []string{"", "expired"} {
		_, err := cloner{baseURL: server.URL, token: token}.clone(t.Context(), testRepo, filepath.Join(t.TempDir(), "clone"))
		if err == nil || !strings.Contains(err.Error(), "GITHUB_TOKEN") {
			t.Errorf("with token %q: %v", token, err)
		}
	}
}

func TestAgentCleansUpAfterItself(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	// The clone fails, which is when cleanup is easiest to forget.
	if err := (agent{cloner{baseURL: "file:///nowhere"}}).run(t.Context(), testRepo); err == nil {
		t.Error("want an error")
	}
	if left, _ := os.ReadDir(temp); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func call(t *testing.T, repo gitRepo, name string, args map[string]any) (string, error) {
	t.Helper()
	input, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range repo.tools() {
		if tool.name == name {
			return tool.run(t.Context(), input)
		}
	}
	t.Fatalf("no tool called %s", name)
	return "", nil
}
