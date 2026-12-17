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

func TestComposersStayInsideOwnGroupAndReopenAfterCollapse(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	writeStr(t, filepath.Join(root, "gym", "api", ".vroom.toml"), "name = \"gym-api\"\nprimary_group = \"gym\"\ncommands.start.run = \"true\"\nport = 8081\n")
	writeStr(t, filepath.Join(root, "gym", ".vroom-compose.toml"), "primary_group = \"gym\"\n\n[[stack]]\nname = \"gym\"\n  [[stack.stage]]\n  name = \"app\"\n  services = [\"gym-api\"]\n\n[[stack]]\nname = \"backend-only\"\n  [[stack.stage]]\n  name = \"api\"\n  services = [\"gym-api\"]\n")
	writeStr(t, filepath.Join(root, "vsocial", "api", ".vroom.toml"), "name = \"vs-api\"\nprimary_group = \"vsocial\"\ncommands.start.run = \"true\"\nport = 8082\n")
	writeStr(t, filepath.Join(root, "vsocial", ".vroom-compose.toml"), "primary_group = \"vsocial\"\n\n[[stack]]\nname = \"vsocial\"\n  [[stack.stage]]\n  name = \"api\"\n  services = [\"vs-api\"]\n")

	m := New(state.NewStoreAt(t.TempDir()), &stubManager{}, root)
	m.width, m.height = 100, 30
	m.updateLayout()

	indexOf := func(tree []treeItem, pred func(treeItem) bool) int {
		for i, it := range tree {
			if pred(it) {
				return i
			}
		}
		return -1
	}
	isComposers := func(prim string) func(treeItem) bool {
		return func(it treeItem) bool {
			return it.kind == itemSecondary && it.primary == prim && it.secondary == composersGroup
		}
	}
	isPrimary := func(prim string) func(treeItem) bool {
		return func(it treeItem) bool { return it.kind == itemPrimary && it.primary == prim }
	}

	tree := m.buildTree()
	for _, prim := range []string{"gym", "vsocial"} {
		start := indexOf(tree, isPrimary(prim))
		composers := indexOf(tree, isComposers(prim))
		if start < 0 || composers < 0 {
			t.Fatalf("%s rows missing: primary=%d composers=%d tree=%+v", prim, start, composers, tree)
		}
		if composers < start {
			t.Errorf("%s Composers at %d appears before its group starts at %d", prim, composers, start)
		}
		nextPrimary := len(tree)
		for i := start + 1; i < len(tree); i++ {
			if tree[i].kind == itemPrimary {
				nextPrimary = i
				break
			}
		}
		if composers > nextPrimary {
			t.Errorf("%s Composers at %d escapes its group ending at %d: every group must own its composer", prim, composers, nextPrimary)
		}
	}

	cursor := indexOf(m.tree, isComposers("gym"))
	m.cursor = cursor
	collapsed, _ := m.enterSelection()
	m = collapsed.(Model)
	if indexOf(m.tree, isComposers("gym")) < 0 {
		t.Fatal("after Enter the Composers header disappeared and cannot be reopened")
	}
	collapsedRow := m.secondaryRow("gym", composersGroup)
	if !strings.Contains(collapsedRow, "(0/2)") {
		t.Errorf("collapsed gym Composers row = %q, want it to count its 2 stacks as (0/2)", collapsedRow)
	}
	if indexOf(m.tree, func(it treeItem) bool { return it.kind == itemStack && it.primary == "gym" }) >= 0 {
		t.Fatal("collapsed Composers still shows its stack rows")
	}

	m.cursor = indexOf(m.tree, isComposers("gym"))
	expanded, _ := m.enterSelection()
	m = expanded.(Model)
	if indexOf(m.tree, func(it treeItem) bool { return it.kind == itemStack && it.primary == "gym" }) < 0 {
		t.Fatal("after a second Enter the gym stacks did not come back")
	}
}
