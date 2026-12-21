package main

import (
	"errors"
	"testing"

	"composer/internal/domain"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/session"
)

type defaultsFixture struct {
	app      *App
	manager  *session.Manager
	store    *projects.Store
	work     projects.Project
	hobby    projects.Project
	personal domain.Account
	office   domain.Account
	neon     domain.Account
	emitted  []string
}

func newDefaultsFixture(t *testing.T) *defaultsFixture {
	t.Helper()
	reg := provider.NewRegistry(
		&fakeIsolationDriver{kind: domain.DriverClaude, adapter: &fakeIsolationAdapter{driver: domain.DriverClaude}},
		&fakeIsolationDriver{kind: domain.DriverOpenCode, adapter: &fakeIsolationAdapter{driver: domain.DriverOpenCode}},
	)
	accounts := provider.NewAccounts(t.TempDir())
	reg.UseAccounts(accounts)
	f := &defaultsFixture{}
	var err error
	if f.personal, err = accounts.Add(domain.DriverClaude, "personal"); err != nil {
		t.Fatal(err)
	}
	if f.office, err = accounts.Add(domain.DriverClaude, "office"); err != nil {
		t.Fatal(err)
	}
	if f.neon, err = accounts.Add(domain.DriverOpenCode, "neon"); err != nil {
		t.Fatal(err)
	}
	f.store = projects.New(t.TempDir())
	if f.work, err = f.store.Add(t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	if f.hobby, err = f.store.Add(t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	f.manager = session.NewManager(reg)
	f.manager.SetAccountResolver(defaultAccountResolver(reg, f.store))
	f.app = &App{
		registry: reg,
		manager:  f.manager,
		projects: f.store,
		usage:    session.NewUsageTracker(),
		headless: true,
	}
	f.app.emitHook = func(name string, _ ...interface{}) { f.emitted = append(f.emitted, name) }
	return f
}

func (f *defaultsFixture) resolve(t *testing.T, kind domain.DriverKind, cwd string) string {
	t.Helper()
	got, err := f.manager.ResolveAccount(kind, cwd, "")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f *defaultsFixture) activate(t *testing.T, id string) {
	t.Helper()
	if _, err := f.store.Activate(id); err != nil {
		t.Fatal(err)
	}
}

func TestChatDefaultsGlobalAndProjectStaySeparate(t *testing.T) {
	f := newDefaultsFixture(t)
	if _, err := f.app.SetGlobalDefaultDriver("opencode"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SetGlobalDefaultAccount("opencode", f.neon.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SetGlobalDefaultAccount("claude", f.personal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SetProjectDefaultDriver(f.work.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SetProjectAccount(f.work.ID, "claude", f.office.ID); err != nil {
		t.Fatal(err)
	}

	f.activate(t, f.work.ID)
	got := f.app.GetChatDefaults()
	if got.Project == nil || got.Project.ID != f.work.ID {
		t.Fatalf("active project missing: %+v", got.Project)
	}
	if got.Resolved.Driver != "claude" || got.Resolved.DriverSource != projects.SourceProject {
		t.Fatalf("work project CLI: %+v", got.Resolved)
	}
	if got.Resolved.Accounts["claude"] != f.office.ID || got.Resolved.AccountSources["claude"] != projects.SourceProject {
		t.Fatalf("work project account: %+v", got.Resolved)
	}
	if got.Resolved.Accounts["opencode"] != f.neon.ID || got.Resolved.AccountSources["opencode"] != projects.SourceGlobal {
		t.Fatalf("work project should inherit other CLIs: %+v", got.Resolved)
	}
	if got.Global.Driver != "opencode" || got.Global.Accounts["claude"] != f.personal.ID {
		t.Fatalf("global must be untouched by project changes: %+v", got.Global)
	}

	f.activate(t, f.hobby.ID)
	got = f.app.GetChatDefaults()
	if got.Resolved.Driver != "opencode" || got.Resolved.DriverSource != projects.SourceGlobal {
		t.Fatalf("hobby project should use the global CLI: %+v", got.Resolved)
	}
	if got.Resolved.Accounts["claude"] != f.personal.ID || got.Resolved.AccountSources["claude"] != projects.SourceGlobal {
		t.Fatalf("hobby project should use the global account: %+v", got.Resolved)
	}

	if err := f.store.ClearActive(); err != nil {
		t.Fatal(err)
	}
	got = f.app.GetChatDefaults()
	if got.Project != nil || got.Resolved.Driver != "opencode" || got.Resolved.Accounts["claude"] != f.personal.ID {
		t.Fatalf("no project should use the global defaults: %+v", got)
	}
}

func TestBackendSpawnsUseTheSameDefaults(t *testing.T) {
	f := newDefaultsFixture(t)
	elsewhere := t.TempDir()

	if got := f.resolve(t, domain.DriverClaude, f.work.Path); got != domain.DefaultAccountID {
		t.Fatalf("nothing set should use the main account, got %q", got)
	}

	if _, err := f.app.SetGlobalDefaultAccount("claude", f.personal.ID); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{"", elsewhere, f.work.Path, f.hobby.Path} {
		if got := f.resolve(t, domain.DriverClaude, cwd); got != f.personal.ID {
			t.Fatalf("global account should apply in %q, got %q", cwd, got)
		}
	}

	if _, err := f.app.SetProjectAccount(f.work.ID, "claude", f.office.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.resolve(t, domain.DriverClaude, f.work.Path); got != f.office.ID {
		t.Fatalf("work project override, got %q", got)
	}
	for _, cwd := range []string{"", elsewhere, f.hobby.Path} {
		if got := f.resolve(t, domain.DriverClaude, cwd); got != f.personal.ID {
			t.Fatalf("project override leaked into %q, got %q", cwd, got)
		}
	}

	if _, err := f.app.SetProjectAccount(f.hobby.ID, "claude", "default"); err != nil {
		t.Fatal(err)
	}
	if got := f.resolve(t, domain.DriverClaude, f.hobby.Path); got != domain.DefaultAccountID {
		t.Fatalf("explicit main account in a project must beat the global one, got %q", got)
	}

	if _, err := f.app.SetProjectAccount(f.work.ID, "claude", ""); err != nil {
		t.Fatal(err)
	}
	if got := f.resolve(t, domain.DriverClaude, f.work.Path); got != f.personal.ID {
		t.Fatalf("resetting the project should inherit the global account, got %q", got)
	}

	if got, err := f.manager.ResolveAccount(domain.DriverClaude, f.work.Path, f.office.ID); err != nil || got != f.office.ID {
		t.Fatalf("an explicit pick always wins, got %q %v", got, err)
	}
	if got := f.resolve(t, domain.DriverOpenCode, f.work.Path); got != domain.DefaultAccountID {
		t.Fatalf("defaults are per CLI, got %q", got)
	}
}

func TestRemovedAccountFallsBackInsteadOfBreakingChats(t *testing.T) {
	f := newDefaultsFixture(t)
	if _, err := f.app.SetGlobalDefaultAccount("claude", f.personal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SetProjectAccount(f.work.ID, "claude", f.office.ID); err != nil {
		t.Fatal(err)
	}
	f.activate(t, f.work.ID)

	if err := f.app.registry.AccountStore().Remove(domain.DriverClaude, f.office.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.resolve(t, domain.DriverClaude, f.work.Path); got != f.personal.ID {
		t.Fatalf("a removed project account should fall through to the global one, got %q", got)
	}
	got := f.app.GetChatDefaults()
	if got.Resolved.Accounts["claude"] != f.personal.ID || got.Resolved.AccountSources["claude"] != projects.SourceGlobal {
		t.Fatalf("the chat box must fall through to the global account like new chats do: %+v", got.Resolved)
	}

	f.emitted = nil
	if err := f.app.RemoveAccount("claude", f.personal.ID); err != nil {
		t.Fatal(err)
	}
	if !containsString(f.emitted, projectsChangedChannel) {
		t.Fatalf("removing an account should refresh defaults, emitted %v", f.emitted)
	}
	if _, ok := f.store.GlobalDefaults().Accounts["claude"]; ok {
		t.Fatalf("removing an account should clear the global default: %+v", f.store.GlobalDefaults())
	}
	if got := f.resolve(t, domain.DriverClaude, f.work.Path); got != domain.DefaultAccountID {
		t.Fatalf("with every default gone the main account is used, got %q", got)
	}
}

func TestChatDefaultsSkipUnknownProjectCLI(t *testing.T) {
	f := newDefaultsFixture(t)
	if _, err := f.app.SetGlobalDefaultDriver("opencode"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.SetDriver(f.work.ID, "retired-cli"); err != nil {
		t.Fatal(err)
	}
	f.activate(t, f.work.ID)
	got := f.app.GetChatDefaults()
	if got.Resolved.Driver != "opencode" || got.Resolved.DriverSource != projects.SourceGlobal {
		t.Fatalf("an unknown project CLI should fall through to the global one: %+v", got.Resolved)
	}
}

func TestRemovingUnusedAccountDoesNotRefreshDefaults(t *testing.T) {
	f := newDefaultsFixture(t)
	f.emitted = nil
	if err := f.app.RemoveAccount("claude", f.office.ID); err != nil {
		t.Fatal(err)
	}
	if containsString(f.emitted, projectsChangedChannel) {
		t.Fatalf("nothing used the account, emitted %v", f.emitted)
	}
}

func TestChatDefaultsDropUnknownCLI(t *testing.T) {
	f := newDefaultsFixture(t)
	if _, err := f.store.SetGlobalDriver("retired-cli"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.SetGlobalAccount("retired-cli", "x"); err != nil {
		t.Fatal(err)
	}
	got := f.app.GetChatDefaults()
	if got.Resolved.Driver != "" || got.Resolved.DriverSource != "" {
		t.Fatalf("unknown CLI must not be offered: %+v", got.Resolved)
	}
	if _, ok := got.Resolved.Accounts["retired-cli"]; ok {
		t.Fatalf("unknown CLI accounts must not be offered: %+v", got.Resolved)
	}
}

func TestChatDefaultSettersValidate(t *testing.T) {
	f := newDefaultsFixture(t)
	if _, err := f.app.SetGlobalDefaultDriver("nope"); !errors.Is(err, ErrUnknownDriver) {
		t.Fatalf("unknown global CLI: %v", err)
	}
	if _, err := f.app.SetProjectDefaultDriver(f.work.ID, "nope"); !errors.Is(err, ErrUnknownDriver) {
		t.Fatalf("unknown project CLI: %v", err)
	}
	if _, err := f.app.SetProjectDefaultDriver("missing", "claude"); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
	if _, err := f.app.SetGlobalDefaultAccount("", f.personal.ID); !errors.Is(err, ErrUnknownDriver) {
		t.Fatalf("blank CLI: %v", err)
	}
	if _, err := f.app.SetGlobalDefaultAccount("claude", f.neon.ID); !errors.Is(err, provider.ErrAccountNotFound) {
		t.Fatalf("account from another CLI: %v", err)
	}
	if _, err := f.app.SetProjectAccount(f.work.ID, "claude", "ghost"); !errors.Is(err, provider.ErrAccountNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
	if _, err := f.app.SetProjectAccount("missing", "claude", f.personal.ID); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("unknown project for account: %v", err)
	}

	if got := f.store.GlobalDefaults(); got.Driver != "" || len(got.Accounts) != 0 {
		t.Fatalf("rejected changes must not be saved: %+v", got)
	}
	if project, _ := f.store.ByID(f.work.ID); project.Driver != "" || len(project.Accounts) != 0 {
		t.Fatalf("rejected changes must not be saved: %+v", project)
	}

	got, err := f.app.SetGlobalDefaultDriver(" claude ")
	if err != nil || got.Global.Driver != "claude" {
		t.Fatalf("trimmed CLI: %+v %v", got.Global, err)
	}
	if got, err = f.app.SetGlobalDefaultDriver(""); err != nil || got.Global.Driver != "" {
		t.Fatalf("clearing the global CLI: %+v %v", got.Global, err)
	}
}

func TestChatDefaultsWithoutProjectStore(t *testing.T) {
	app := &App{headless: true}
	got := app.GetChatDefaults()
	if got.Resolved.Accounts == nil || got.Resolved.AccountSources == nil {
		t.Fatalf("maps must be non-nil for the UI: %+v", got)
	}
	if _, err := app.SetGlobalDefaultDriver("claude"); err == nil {
		t.Fatal("expected an error without a project store")
	}
	if _, err := app.SetProjectAccount("p", "claude", ""); err == nil {
		t.Fatal("expected an error without a project store")
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
