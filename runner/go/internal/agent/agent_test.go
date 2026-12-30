package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

func demoName(t *testing.T) gitrepo.Name {
	t.Helper()
	name, err := gitrepo.ParseName("octo/demo")
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// useTempDir makes the agent clone into a folder that the test can check.
func useTempDir(t *testing.T) (check func()) {
	t.Helper()
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	return func() {
		t.Helper()
		if left, _ := os.ReadDir(temp); len(left) != 0 {
			t.Errorf("left behind: %v", left)
		}
	}
}

// demoRepos makes a folder of repos holding octo/demo, with one commit.
func demoRepos(t *testing.T) (root string) {
	t.Helper()
	root = t.TempDir()
	repo := filepath.Join(root, "octo", "demo.git")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "user.name=Ada", "-c", "user.email=ada@example.com",
			"commit", "-q", "--allow-empty", "-m", "Add checkout"},
	} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	return root
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestAgentReportsOnARealClone(t *testing.T) {
	root := demoRepos(t)
	checkClean := useTempDir(t)
	logs := captureLogs(t)

	fake := newFakeBedrock(t,
		reply("tool_use", toolUse("a", "git_log", `{"limit":5}`)),
		reply("end_turn", text("The digest.")))
	agent := Agent{
		Cloner:       gitrepo.Cloner{Host: gitrepo.Host{URL: "file://" + root}},
		Client:       fake.client,
		ModelID:      claude,
		Skill:        "weekly-code-digest",
		Instructions: "Be brief.",
	}
	if err := agent.Run(t.Context(), demoName(t)); err != nil {
		t.Fatal(err)
	}

	prompt := fmt.Sprint(fake.requests[0].Messages[0])
	if !strings.Contains(prompt, "weekly-code-digest") || !strings.Contains(prompt, root+"/octo/demo") {
		t.Errorf("prompt = %s", prompt)
	}
	if result := fmt.Sprint(fake.requests[1].Messages[2]); !strings.Contains(result, "Add checkout") {
		t.Errorf("the model didn't get the commits: %s", result)
	}
	if !strings.Contains(logs.String(), `"report":"The digest."`) {
		t.Errorf("no report in the logs:\n%s", logs.String())
	}
	checkClean()
}

func TestAgentSendsTheReport(t *testing.T) {
	root := demoRepos(t)
	for name, failure := range map[string]error{"sent": nil, "not sent": errors.New("SES said no")} {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)
			var subject, sent string
			agent := Agent{
				Cloner:  gitrepo.Cloner{Host: gitrepo.Host{URL: "file://" + root}},
				Client:  newFakeBedrock(t, reply("end_turn", text("The digest."))).client,
				ModelID: claude,
				Skill:   "weekly-code-digest",
				Send: func(_ context.Context, s, report string) error {
					subject, sent = s, report
					return failure
				},
			}
			if err := agent.Run(t.Context(), demoName(t)); !errors.Is(err, failure) {
				t.Errorf("err = %v, want %v", err, failure)
			}
			if !strings.HasPrefix(subject, "weekly-code-digest: octo/demo, 20") {
				t.Errorf("subject = %q", subject)
			}
			if !strings.HasPrefix(sent, "The digest.\n") || !strings.Contains(sent, claude) {
				t.Errorf("sent = %q", sent)
			}
			// The logs hold the report only if the email didn't go out.
			if logged := strings.Contains(logs.String(), "The digest."); logged != (failure != nil) {
				t.Errorf("report in the logs = %v:\n%s", logged, logs.String())
			}
		})
	}
}

func TestAgentCleansUpAfterAFailure(t *testing.T) {
	checkClean := useTempDir(t)
	// The clone fails, which is when cleanup is easiest to forget.
	agent := Agent{Cloner: gitrepo.Cloner{Host: gitrepo.Host{URL: "file:///nowhere"}}}
	if err := agent.Run(t.Context(), demoName(t)); err == nil {
		t.Error("want an error")
	}
	checkClean()
}
