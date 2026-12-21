package projects

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func addProject(t *testing.T, store *Store, path string) Project {
	t.Helper()
	project, err := store.Add(path, true)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func TestGlobalAndProjectDefaultsDoNotInterfere(t *testing.T) {
	dir := t.TempDir()
	work := t.TempDir()
	hobby := t.TempDir()
	loose := t.TempDir()

	store := New(dir)
	workProject := addProject(t, store, work)
	addProject(t, store, hobby)

	if _, err := store.SetGlobalDriver("antigravity"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGlobalAccount("antigravity", "neon"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetDriver(workProject.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(workProject.ID, "claude", "work"); err != nil {
		t.Fatal(err)
	}

	reopened := New(dir)

	got := reopened.Resolve(work)
	if got.ProjectID != workProject.ID || got.Driver != "claude" || got.DriverSource != SourceProject {
		t.Fatalf("work project should use its own CLI: %+v", got)
	}
	if got.Accounts["claude"] != "work" || got.AccountSources["claude"] != SourceProject {
		t.Fatalf("work project account: %+v", got)
	}
	if got.Accounts["antigravity"] != "neon" || got.AccountSources["antigravity"] != SourceGlobal {
		t.Fatalf("work project should still inherit the global account for other CLIs: %+v", got)
	}

	for _, path := range []string{hobby, loose, ""} {
		got := reopened.Resolve(path)
		if got.Driver != "antigravity" || got.DriverSource != SourceGlobal {
			t.Fatalf("%q should use the global CLI: %+v", path, got)
		}
		if got.Accounts["antigravity"] != "neon" || got.AccountSources["antigravity"] != SourceGlobal {
			t.Fatalf("%q should use the global account: %+v", path, got)
		}
		if _, ok := got.Accounts["claude"]; ok {
			t.Fatalf("%q must not see the work project's account: %+v", path, got)
		}
	}

	if global := reopened.GlobalDefaults(); global.Driver != "antigravity" || global.Accounts["antigravity"] != "neon" || len(global.Accounts) != 1 {
		t.Fatalf("project changes leaked into the global defaults: %+v", global)
	}
}

func TestProjectInheritsGlobalUntilItOverrides(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	store := New(dir)
	project := addProject(t, store, root)

	if got := store.Resolve(root); got.Driver != "" || got.DriverSource != "" || len(got.Accounts) != 0 || got.ProjectID != project.ID {
		t.Fatalf("nothing set yet: %+v", got)
	}

	if _, err := store.SetGlobalDriver("opencode"); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(root); got.Driver != "opencode" || got.DriverSource != SourceGlobal {
		t.Fatalf("project should inherit the global CLI: %+v", got)
	}

	if _, err := store.SetDriver(project.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGlobalDriver("antigravity"); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(root); got.Driver != "claude" || got.DriverSource != SourceProject {
		t.Fatalf("changing the global CLI must not change a project override: %+v", got)
	}

	if _, err := store.SetDriver(project.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(root); got.Driver != "antigravity" || got.DriverSource != SourceGlobal {
		t.Fatalf("resetting the project should fall back to the global CLI: %+v", got)
	}

	if _, err := store.SetGlobalAccount("claude", "personal"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(project.ID, "claude", "default"); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(root); got.Accounts["claude"] != "default" || got.AccountSources["claude"] != SourceProject {
		t.Fatalf("an explicit default account in the project must beat the global one: %+v", got)
	}
	if _, err := store.SetAccount(project.ID, "claude", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(root); got.Accounts["claude"] != "personal" || got.AccountSources["claude"] != SourceGlobal {
		t.Fatalf("resetting the project account should inherit the global one: %+v", got)
	}
}

func TestNestedProjectsResolveDeepestFirst(t *testing.T) {
	dir := t.TempDir()
	outer := t.TempDir()
	inner := filepath.Join(outer, "service")
	deeper := filepath.Join(inner, "pkg")
	if err := os.MkdirAll(deeper, 0o755); err != nil {
		t.Fatal(err)
	}
	store := New(dir)
	outerProject := addProject(t, store, outer)
	innerProject := addProject(t, store, inner)

	if _, err := store.SetDriver(outerProject.ID, "opencode"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(outerProject.ID, "claude", "outer"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(outerProject.ID, "opencode", "outer-oc"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(innerProject.ID, "claude", "inner"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGlobalAccount("claude", "global"); err != nil {
		t.Fatal(err)
	}

	got := store.Resolve(deeper)
	if got.ProjectID != innerProject.ID {
		t.Fatalf("deepest project should be the one reported: %+v", got)
	}
	if got.Driver != "opencode" || got.DriverSource != SourceProject {
		t.Fatalf("inner project without a CLI should inherit the outer one: %+v", got)
	}
	if got.Accounts["claude"] != "inner" || got.Accounts["opencode"] != "outer-oc" {
		t.Fatalf("accounts should come from the deepest project that sets them: %+v", got)
	}
	if want := []string{"inner", "outer", "global"}; !reflect.DeepEqual(store.AccountCandidates(deeper, "claude"), want) {
		t.Fatalf("candidates: got %v want %v", store.AccountCandidates(deeper, "claude"), want)
	}
	if want := []string{"outer", "global"}; !reflect.DeepEqual(store.AccountCandidates(outer, "claude"), want) {
		t.Fatalf("outer candidates: got %v want %v", store.AccountCandidates(outer, "claude"), want)
	}
	if want := []string{"global"}; !reflect.DeepEqual(store.AccountCandidates(t.TempDir(), "claude"), want) {
		t.Fatalf("outside candidates: got %v", store.AccountCandidates(t.TempDir(), "claude"))
	}
	if got := store.AccountCandidates(deeper, ""); got != nil {
		t.Fatalf("no CLI means no candidates: %v", got)
	}
	if got := store.AccountCandidates(deeper, "antigravity"); len(got) != 0 {
		t.Fatalf("unset CLI should have no candidates: %v", got)
	}
}

func TestSiblingFolderWithSharedPrefixIsNotInsideProject(t *testing.T) {
	dir := t.TempDir()
	base := t.TempDir()
	work := filepath.Join(base, "work")
	sibling := filepath.Join(base, "work-notes")
	for _, path := range []string{work, sibling} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	store := New(dir)
	project := addProject(t, store, work)
	if _, err := store.SetDriver(project.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(project.ID, "claude", "work"); err != nil {
		t.Fatal(err)
	}
	if got := store.Resolve(sibling); got.Driver != "" || len(got.Accounts) != 0 || got.ProjectID != "" {
		t.Fatalf("sibling folder must not pick up the project defaults: %+v", got)
	}
	if got := store.AccountCandidates(sibling, "claude"); len(got) != 0 {
		t.Fatalf("sibling candidates: %v", got)
	}
}

func TestForgetAccountClearsEveryDefaultThatUsedIt(t *testing.T) {
	dir := t.TempDir()
	first := t.TempDir()
	second := t.TempDir()
	store := New(dir)
	a := addProject(t, store, first)
	b := addProject(t, store, second)

	if _, err := store.SetGlobalAccount("antigravity", "neon"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGlobalAccount("claude", "personal"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(a.ID, "antigravity", "neon"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(a.ID, "claude", "work"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAccount(b.ID, "antigravity", "other"); err != nil {
		t.Fatal(err)
	}

	if changed, err := store.ForgetAccount("antigravity", "neon"); err != nil || !changed {
		t.Fatalf("forget: %v %v", changed, err)
	}
	if changed, err := store.ForgetAccount("antigravity", "neon"); err != nil || changed {
		t.Fatalf("forgetting twice should change nothing: %v %v", changed, err)
	}
	reopened := New(dir)
	global := reopened.GlobalDefaults()
	if _, ok := global.Accounts["antigravity"]; ok || global.Accounts["claude"] != "personal" {
		t.Fatalf("global: %+v", global)
	}
	projectA, _ := reopened.ByID(a.ID)
	if _, ok := projectA.Accounts["antigravity"]; ok || projectA.Accounts["claude"] != "work" {
		t.Fatalf("project a: %+v", projectA.Accounts)
	}
	projectB, _ := reopened.ByID(b.ID)
	if projectB.Accounts["antigravity"] != "other" {
		t.Fatalf("project b should keep a different account: %+v", projectB.Accounts)
	}

	if changed, err := reopened.ForgetAccount("", "neon"); err != nil || changed {
		t.Fatalf("blank CLI: %v %v", changed, err)
	}
	if changed, err := reopened.ForgetAccount("claude", ""); err != nil || changed {
		t.Fatalf("blank account: %v %v", changed, err)
	}
	if reopened.GlobalDefaults().Accounts["claude"] != "personal" {
		t.Fatal("blank forget must not clear anything")
	}
}

func TestGlobalAccountClearing(t *testing.T) {
	store := New(t.TempDir())
	if _, err := store.SetGlobalAccount("claude", "personal"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGlobalAccount("", "x"); err != nil {
		t.Fatal(err)
	}
	if got := store.GlobalDefaults(); len(got.Accounts) != 1 {
		t.Fatalf("blank CLI must be ignored: %+v", got)
	}
	got, err := store.SetGlobalAccount("claude", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Accounts != nil {
		t.Fatalf("clearing the last account should leave no map: %+v", got)
	}
}

func TestGlobalDefaultsAreCopies(t *testing.T) {
	store := New(t.TempDir())
	if _, err := store.SetGlobalAccount("claude", "personal"); err != nil {
		t.Fatal(err)
	}
	snapshot := store.GlobalDefaults()
	snapshot.Accounts["claude"] = "tampered"
	resolved := store.Resolve("")
	resolved.Accounts["claude"] = "tampered"
	if got := store.GlobalDefaults().Accounts["claude"]; got != "personal" {
		t.Fatalf("callers must not be able to change stored defaults: %q", got)
	}
}

func TestSetDriverUnknownProject(t *testing.T) {
	store := New(t.TempDir())
	if _, err := store.SetDriver("missing", "claude"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestOldProjectFileWithoutDefaultsStillLoads(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	legacy := `{"projects":[{"id":"p1","name":"p","path":` + quote(root) + `,"isGit":true,"addedAt":1,"accounts":{"claude":"work"}}],"activeId":"p1","seq":1}`
	if err := os.WriteFile(filepath.Join(dir, storeFile), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	store := New(dir)
	got := store.Resolve(root)
	if got.ProjectID != "p1" || got.Accounts["claude"] != "work" || got.Driver != "" {
		t.Fatalf("legacy file: %+v", got)
	}
	if global := store.GlobalDefaults(); global.Driver != "" || len(global.Accounts) != 0 {
		t.Fatalf("legacy file should have empty global defaults: %+v", global)
	}
	if _, err := store.SetGlobalDriver("claude"); err != nil {
		t.Fatal(err)
	}
	if active, ok := New(dir).Active(); !ok || active.ID != "p1" || active.Accounts["claude"] != "work" {
		t.Fatalf("saving defaults must keep the existing projects: %+v %v", active, ok)
	}
}
