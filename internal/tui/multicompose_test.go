package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"vroom/internal/orchestrate"
	"vroom/internal/state"
)

func TestNewLoadsOneComposerPerProject(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()

	writeStr(t, filepath.Join(root, "gym", "api", ".vroom.toml"), "name = \"gym-api\"\nprimary_group = \"gym\"\ncommands.start.run = \"true\"\nport = 8081\n")
	writeStr(t, filepath.Join(root, "gym", ".vroom-compose.toml"), "primary_group = \"gym\"\n\n[[stack]]\nname = \"gym\"\n  [[stack.stage]]\n  name = \"app\"\n  services = [\"gym-api\"]\n")
	writeStr(t, filepath.Join(root, "vsocial", "api", ".vroom.toml"), "name = \"vs-api\"\nprimary_group = \"vsocial\"\ncommands.start.run = \"true\"\nport = 8082\n")
	writeStr(t, filepath.Join(root, "vsocial", "web", ".vroom.toml"), "name = \"vs-web\"\nprimary_group = \"vsocial\"\ncommands.start.run = \"true\"\nport = 8083\n")
	writeStr(t, filepath.Join(root, "vsocial", ".vroom-compose.toml"), "primary_group = \"vsocial\"\n\n[[stack]]\nname = \"vs-back\"\n  [[stack.stage]]\n  name = \"api\"\n  services = [\"vs-api\"]\n\n[[stack]]\nname = \"vs-all\"\n  [[stack.stage]]\n  name = \"app\"\n  services = [\"vs-api\", \"vs-web\"]\n")

	m := New(state.NewStoreAt(t.TempDir()), &stubManager{}, root)
	if len(m.composeFiles) != 2 {
		t.Fatalf("composeFiles = %d, want 2 (gym and vsocial)", len(m.composeFiles))
	}
	if got := m.stacksForPrimary("gym"); len(got) != 1 || got[0].Name != "gym" {
		t.Errorf("gym stacks = %v, want [gym]", namesOfStacks(got))
	}
	if got := m.stacksForPrimary("vsocial"); len(got) != 2 {
		t.Errorf("vsocial stacks = %v, want 2 stacks", namesOfStacks(got))
	}
	if got := m.allStacks(); len(got) != 3 {
		t.Errorf("all stacks = %d, want 3 across both files", len(got))
	}

	m.width, m.height = 100, 30
	m.updateLayout()
	tree, _ := m.treeLines()
	joined := strings.Join(tree, "\n")
	if got := strings.Count(joined, composersGroup); got != 2 {
		t.Errorf("Composers headers = %d, want one per group:\n%s", got, joined)
	}
	if !strings.Contains(joined, "🎵 gym") || !strings.Contains(joined, "🎵 vs-back") {
		t.Errorf("tree is missing a composer from one project:\n%s", joined)
	}
}

func TestComposeStackNames(t *testing.T) {
	cfs := []*orchestrate.ComposeFile{
		{Stacks: []orchestrate.Stack{{Name: "a"}, {Name: "b"}}},
		{Stacks: []orchestrate.Stack{{Name: "c"}}},
	}
	if got := composeStackNames(cfs); strings.Join(got, ",") != "a,b,c" {
		t.Errorf("composeStackNames = %v, want a,b,c", got)
	}
}
