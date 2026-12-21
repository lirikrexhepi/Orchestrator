package main

import (
	"errors"
	"strings"

	"composer/internal/domain"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/session"
)

var ErrUnknownDriver = errors.New("unknown agent CLI")

type ChatDefaults struct {
	Global   projects.Defaults `json:"global"`
	Project  *projects.Project `json:"project,omitempty"`
	Resolved projects.Resolved `json:"resolved"`
}

type accountLookup interface {
	Account(kind domain.DriverKind, id string) (domain.Account, bool)
}

func firstKnownAccount(registry accountLookup, kind domain.DriverKind, candidates []string) string {
	for _, id := range candidates {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := registry.Account(kind, id); ok {
			return domain.NormalizeAccount(id)
		}
	}
	return ""
}

func defaultAccountResolver(registry accountLookup, store *projects.Store) session.AccountResolver {
	return func(kind domain.DriverKind, cwd string) string {
		return firstKnownAccount(registry, kind, store.AccountCandidates(cwd, string(kind)))
	}
}

var errNoProjects = errors.New("projects are not available")

func (a *App) GetChatDefaults() ChatDefaults {
	if a.projects == nil {
		return ChatDefaults{Resolved: projects.Resolved{Accounts: map[string]string{}, AccountSources: map[string]string{}}}
	}
	out := ChatDefaults{Global: a.projects.GlobalDefaults()}
	dir := ""
	if project, ok := a.projects.Active(); ok {
		out.Project = &project
		dir = project.Path
	}
	layered := a.projects.Resolve(dir)
	out.Resolved = projects.Resolved{
		ProjectID:      layered.ProjectID,
		ProjectPath:    layered.ProjectPath,
		Accounts:       map[string]string{},
		AccountSources: map[string]string{},
	}
	for _, candidate := range a.projects.DriverCandidates(dir) {
		if _, ok := a.registry.Driver(domain.DriverKind(candidate.Value)); ok {
			out.Resolved.Driver = candidate.Value
			out.Resolved.DriverSource = candidate.Source
			break
		}
	}
	for driver := range layered.Accounts {
		kind := domain.DriverKind(driver)
		for _, candidate := range a.projects.AccountChain(dir, driver) {
			if _, ok := a.registry.Account(kind, candidate.Value); ok {
				out.Resolved.Accounts[driver] = domain.NormalizeAccount(candidate.Value)
				out.Resolved.AccountSources[driver] = candidate.Source
				break
			}
		}
	}
	return out
}

func (a *App) validateDefaultDriver(driver string) (string, error) {
	driver = strings.TrimSpace(driver)
	if driver == "" {
		return "", nil
	}
	if _, ok := a.registry.Driver(domain.DriverKind(driver)); !ok {
		return "", ErrUnknownDriver
	}
	return driver, nil
}

func (a *App) validateDefaultAccount(driver, account string) (string, string, error) {
	driver, err := a.validateDefaultDriver(driver)
	if err != nil {
		return "", "", err
	}
	if driver == "" {
		return "", "", ErrUnknownDriver
	}
	account = strings.TrimSpace(account)
	if account == "" {
		return driver, "", nil
	}
	if _, ok := a.registry.Account(domain.DriverKind(driver), account); !ok {
		return "", "", provider.ErrAccountNotFound
	}
	return driver, domain.NormalizeAccount(account), nil
}

func (a *App) SetGlobalDefaultDriver(driver string) (ChatDefaults, error) {
	if a.projects == nil {
		return ChatDefaults{}, errNoProjects
	}
	driver, err := a.validateDefaultDriver(driver)
	if err != nil {
		return ChatDefaults{}, err
	}
	if _, err := a.projects.SetGlobalDriver(driver); err != nil {
		return ChatDefaults{}, err
	}
	a.emit(projectsChangedChannel)
	return a.GetChatDefaults(), nil
}

func (a *App) SetGlobalDefaultAccount(driver, account string) (ChatDefaults, error) {
	if a.projects == nil {
		return ChatDefaults{}, errNoProjects
	}
	driver, account, err := a.validateDefaultAccount(driver, account)
	if err != nil {
		return ChatDefaults{}, err
	}
	if _, err := a.projects.SetGlobalAccount(driver, account); err != nil {
		return ChatDefaults{}, err
	}
	a.emit(projectsChangedChannel)
	return a.GetChatDefaults(), nil
}

func (a *App) SetProjectDefaultDriver(projectID, driver string) (ChatDefaults, error) {
	if a.projects == nil {
		return ChatDefaults{}, errNoProjects
	}
	driver, err := a.validateDefaultDriver(driver)
	if err != nil {
		return ChatDefaults{}, err
	}
	if _, err := a.projects.SetDriver(projectID, driver); err != nil {
		return ChatDefaults{}, err
	}
	a.emit(projectsChangedChannel)
	return a.GetChatDefaults(), nil
}

func (a *App) SetProjectAccount(projectID, driver, account string) (*projects.Project, error) {
	if a.projects == nil {
		return nil, errNoProjects
	}
	driver, account, err := a.validateDefaultAccount(driver, account)
	if err != nil {
		return nil, err
	}
	project, err := a.projects.SetAccount(projectID, driver, account)
	if err != nil {
		return nil, err
	}
	a.emit(projectsChangedChannel)
	return &project, nil
}
