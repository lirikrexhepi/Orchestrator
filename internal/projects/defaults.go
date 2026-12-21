package projects

import (
	"strings"
)

const (
	SourceProject = "project"
	SourceGlobal  = "global"
)

type Defaults struct {
	Driver   string            `json:"driver,omitempty"`
	Accounts map[string]string `json:"accounts,omitempty"`
}

type Resolved struct {
	ProjectID      string            `json:"projectId,omitempty"`
	ProjectPath    string            `json:"projectPath,omitempty"`
	Driver         string            `json:"driver,omitempty"`
	DriverSource   string            `json:"driverSource,omitempty"`
	Accounts       map[string]string `json:"accounts"`
	AccountSources map[string]string `json:"accountSources"`
}

func cloneAccounts(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			out[key] = value
		}
	}
	return out
}

func (d Defaults) clone() Defaults {
	out := Defaults{Driver: strings.TrimSpace(d.Driver)}
	if accounts := cloneAccounts(d.Accounts); len(accounts) > 0 {
		out.Accounts = accounts
	}
	return out
}

func (s *Store) GlobalDefaults() Defaults {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saved.Defaults.clone()
}

func (s *Store) SetGlobalDriver(driver string) (Defaults, error) {
	s.mu.Lock()
	next := s.saved.Defaults.clone()
	next.Driver = strings.TrimSpace(driver)
	s.saved.Defaults = next
	out := next.clone()
	s.mu.Unlock()
	return out, s.persist()
}

func (s *Store) SetGlobalAccount(driver, account string) (Defaults, error) {
	driver = strings.TrimSpace(driver)
	account = strings.TrimSpace(account)
	s.mu.Lock()
	next := s.saved.Defaults.clone()
	accounts := cloneAccounts(next.Accounts)
	if account == "" {
		delete(accounts, driver)
	} else if driver != "" {
		accounts[driver] = account
	}
	next.Accounts = nil
	if len(accounts) > 0 {
		next.Accounts = accounts
	}
	s.saved.Defaults = next
	out := next.clone()
	s.mu.Unlock()
	return out, s.persist()
}

func (s *Store) SetDriver(id, driver string) (Project, error) {
	driver = strings.TrimSpace(driver)
	s.mu.Lock()
	var updated Project
	found := false
	for i := range s.saved.Projects {
		if s.saved.Projects[i].ID != id {
			continue
		}
		s.saved.Projects[i].Driver = driver
		updated = s.saved.Projects[i]
		found = true
		break
	}
	s.mu.Unlock()
	if !found {
		return Project{}, ErrNotFound
	}
	if err := s.persist(); err != nil {
		return Project{}, err
	}
	updated.Missing = !isDir(updated.Path)
	return updated, nil
}

func (s *Store) ForgetAccount(driver, account string) (bool, error) {
	driver = strings.TrimSpace(driver)
	account = strings.TrimSpace(account)
	if driver == "" || account == "" {
		return false, nil
	}
	changed := false
	s.mu.Lock()
	if s.saved.Defaults.Accounts[driver] == account {
		next := s.saved.Defaults.clone()
		delete(next.Accounts, driver)
		if len(next.Accounts) == 0 {
			next.Accounts = nil
		}
		s.saved.Defaults = next
		changed = true
	}
	for i := range s.saved.Projects {
		if s.saved.Projects[i].Accounts[driver] != account {
			continue
		}
		accounts := cloneAccounts(s.saved.Projects[i].Accounts)
		delete(accounts, driver)
		if len(accounts) == 0 {
			accounts = nil
		}
		s.saved.Projects[i].Accounts = accounts
		changed = true
	}
	s.mu.Unlock()
	if !changed {
		return false, nil
	}
	return true, s.persist()
}

func (s *Store) projectsContaining(dir string) []Project {
	var out []Project
	if strings.TrimSpace(dir) == "" {
		return out
	}
	for _, project := range s.saved.Projects {
		if within(dir, project.Path) {
			out = append(out, project)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && len(out[j].Path) > len(out[j-1].Path); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (s *Store) Resolve(dir string) Resolved {
	s.mu.Lock()
	defer s.mu.Unlock()
	containing := s.projectsContaining(dir)
	out := Resolved{
		Accounts:       map[string]string{},
		AccountSources: map[string]string{},
	}
	if len(containing) > 0 {
		out.ProjectID = containing[0].ID
		out.ProjectPath = containing[0].Path
	}
	for _, project := range containing {
		if driver := strings.TrimSpace(project.Driver); driver != "" && out.Driver == "" {
			out.Driver = driver
			out.DriverSource = SourceProject
		}
		for driver, account := range cloneAccounts(project.Accounts) {
			if _, taken := out.Accounts[driver]; !taken {
				out.Accounts[driver] = account
				out.AccountSources[driver] = SourceProject
			}
		}
	}
	global := s.saved.Defaults.clone()
	if out.Driver == "" && global.Driver != "" {
		out.Driver = global.Driver
		out.DriverSource = SourceGlobal
	}
	for driver, account := range global.Accounts {
		if _, taken := out.Accounts[driver]; !taken {
			out.Accounts[driver] = account
			out.AccountSources[driver] = SourceGlobal
		}
	}
	return out
}

type Candidate struct {
	Value  string
	Source string
}

func (s *Store) DriverCandidates(dir string) []Candidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Candidate
	for _, project := range s.projectsContaining(dir) {
		if driver := strings.TrimSpace(project.Driver); driver != "" {
			out = append(out, Candidate{Value: driver, Source: SourceProject})
		}
	}
	if driver := strings.TrimSpace(s.saved.Defaults.Driver); driver != "" {
		out = append(out, Candidate{Value: driver, Source: SourceGlobal})
	}
	return out
}

func (s *Store) AccountChain(dir, driver string) []Candidate {
	driver = strings.TrimSpace(driver)
	if driver == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Candidate
	for _, project := range s.projectsContaining(dir) {
		if account := strings.TrimSpace(project.Accounts[driver]); account != "" {
			out = append(out, Candidate{Value: account, Source: SourceProject})
		}
	}
	if account := strings.TrimSpace(s.saved.Defaults.Accounts[driver]); account != "" {
		out = append(out, Candidate{Value: account, Source: SourceGlobal})
	}
	return out
}

func (s *Store) AccountCandidates(dir, driver string) []string {
	var out []string
	for _, candidate := range s.AccountChain(dir, driver) {
		out = append(out, candidate.Value)
	}
	return out
}
