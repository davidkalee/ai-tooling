package agent

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadInstructions(t *testing.T) {
	files := fstest.MapFS{
		"CLAUDE.md":                        {Data: []byte("shared rules")},
		"context/services.md":              {Data: []byte("our services")},
		".claude/skills/my-skill/SKILL.md": {Data: []byte("do the thing")},
		"secret/SKILL.md":                  {Data: []byte("not a skill")},
	}
	got, err := LoadInstructions(files, "my-skill")
	if err != nil {
		t.Fatal(err)
	}
	position := 0
	for _, want := range []string{"Where you are running", "shared rules", "our services", "do the thing"} {
		next := strings.Index(got, want)
		if next < position {
			t.Errorf("%q is missing or out of order", want)
		}
		position = next
	}

	for _, skill := range []string{"", "missing", "../../secret", "my-skill/..", "My-Skill"} {
		if _, err := LoadInstructions(files, skill); err == nil {
			t.Errorf("%q: want an error", skill)
		}
	}
}

func TestLoadInstructionsFindsTheRealSkill(t *testing.T) {
	got, err := LoadInstructions(os.DirFS("../../../.."), "weekly-code-digest")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "# Weekly code digest") || !strings.Contains(got, "## Rules for every agent") {
		t.Error("the skill or the shared rules are missing")
	}
}
