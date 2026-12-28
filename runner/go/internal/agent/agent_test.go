package agent

import (
	"os"
	"testing"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

func TestAgentCleansUpAfterItself(t *testing.T) {
	repo, err := gitrepo.ParseName("octo/demo")
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	// The clone fails, which is when cleanup is easiest to forget.
	if err := (Agent{gitrepo.Cloner{BaseURL: "file:///nowhere"}}).Run(t.Context(), repo); err == nil {
		t.Error("want an error")
	}
	if left, _ := os.ReadDir(temp); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
