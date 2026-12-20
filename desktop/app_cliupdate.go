package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"composer/internal/cliupdate"
	"composer/internal/domain"
	"composer/internal/provider"
	"composer/internal/shell"
)

const updateTimeout = 5 * time.Minute

// ClaudeUpdateStatus forces a fresh look at the published Claude Code release.
// A failed lookup is an error rather than a stale answer, so the UI can say
// it could not check instead of claiming everything is current.
func (a *App) ClaudeUpdateStatus() (domain.ProviderUpdate, error) {
	cliupdate.Forget(cliupdate.ClaudePackage)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	snapshot := provider.ProbeVersion(ctx, a.driverBinary(domain.DriverClaude, "claude"), a.driverSettings(domain.DriverClaude))
	if snapshot.Availability != domain.AvailabilityReady || snapshot.Version == "" {
		return domain.ProviderUpdate{}, fmt.Errorf("claude CLI is not available")
	}
	advisory := cliupdate.Check(ctx, cliupdate.ClaudePackage, snapshot.Version)
	if advisory.Latest == "" {
		return domain.ProviderUpdate{}, fmt.Errorf("could not reach the update feed")
	}
	return domain.ProviderUpdate{
		Installed: advisory.Installed,
		Latest:    advisory.Latest,
		Available: advisory.Available,
		CheckedAt: advisory.CheckedAt,
	}, nil
}

// ProviderUpdateStatuses returns cached or current CLI version and update state
// across all supported providers (claude, antigravity, opencode, codex).
func (a *App) ProviderUpdateStatuses() map[string]cliupdate.Status {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	specs := []struct {
		kind        domain.DriverKind
		fallbackBin string
	}{
		{domain.DriverClaude, "claude"},
		{domain.DriverAntigravity, "agy"},
		{domain.DriverOpenCode, "opencode"},
		{domain.DriverCodex, "codex"},
	}

	out := make(map[string]cliupdate.Status, len(specs))
	for _, spec := range specs {
		driverKey := string(spec.kind)
		settings := a.driverSettings(spec.kind)
		snap := provider.ProbeVersion(ctx, a.driverBinary(spec.kind, spec.fallbackBin), settings)
		pkg, hasFeed := cliupdate.PackageForDriver(driverKey)
		st := cliupdate.Status{
			Driver:            driverKey,
			Installed:         snap.Version,
			SupportsSelfCheck: hasFeed,
		}
		if snap.Availability == domain.AvailabilityReady && snap.Version != "" && hasFeed {
			adv := cliupdate.Check(ctx, pkg, snap.Version)
			st.Latest = adv.Latest
			st.Available = adv.Available
			st.CheckedAt = adv.CheckedAt
		}
		out[driverKey] = st
	}
	return out
}

// UpdateClaudeCode runs `claude update` and re-probes providers afterwards.
func (a *App) UpdateClaudeCode() (string, error) {
	res, err := a.UpdateProviderCLI(string(domain.DriverClaude))
	return res.Output, err
}

// UpdateProviderCLI upgrades a provider CLI on explicit user action and re-probes
// the provider registry afterwards so the new version and model catalog update immediately.
func (a *App) UpdateProviderCLI(driver string) (cliupdate.UpdateResult, error) {
	done := a.beginActiveOp()
	defer done()
	kind := domain.DriverKind(strings.ToLower(strings.TrimSpace(driver)))
	env := shell.BaseEnvironment()

	var cmdBin string
	var cmdArgs []string
	var displayName string

	switch kind {
	case domain.DriverClaude:
		displayName = "claude"
		cmdBin = a.driverBinary(kind, "claude")
		cmdArgs = []string{"update"}
	case domain.DriverAntigravity:
		displayName = "agy"
		cmdBin = a.driverBinary(kind, "agy")
		cmdArgs = []string{"update"}
	case domain.DriverOpenCode:
		displayName = "opencode"
		cmdBin = a.driverBinary(kind, "opencode")
		cmdArgs = []string{"upgrade"}
	case domain.DriverCodex:
		displayName = "npm"
		cmdBin = "npm"
		cmdArgs = []string{"install", "-g", cliupdate.CodexPackage + "@latest"}
	default:
		return cliupdate.UpdateResult{Driver: string(kind)}, fmt.Errorf("unsupported CLI updater for provider %q", driver)
	}

	if _, found := shell.LookPath(cmdBin, env); !found {
		return cliupdate.UpdateResult{Driver: string(kind)}, fmt.Errorf("%s was not found on PATH", displayName)
	}

	beforeVer := provider.ProbeVersion(context.Background(), a.defaultBinaryForUpdate(kind), a.driverSettings(kind)).Version

	ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
	defer cancel()

	resolved := shell.SpawnCommand(cmdBin, cmdArgs, env)
	cmd := updateExec(ctx, resolved.Command, resolved.Args...)
	cmd.Env = shell.Slice(env)

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	runErr := cmd.Run()
	tail := tailLines(output.String(), 8)
	if runErr != nil {
		return cliupdate.UpdateResult{
			Driver:    string(kind),
			Installed: beforeVer,
			Output:    tail,
		}, fmt.Errorf("%s update failed: %w", kind, runErr)
	}

	if pkg, ok := cliupdate.PackageForDriver(string(kind)); ok {
		cliupdate.Forget(pkg)
	}

	probeCtx, probeCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer probeCancel()
	if a.registry != nil {
		a.registry.Probe(probeCtx, true)
	}

	afterVer := provider.ProbeVersion(probeCtx, a.defaultBinaryForUpdate(kind), a.driverSettings(kind)).Version
	latest := ""
	if pkg, ok := cliupdate.PackageForDriver(string(kind)); ok && afterVer != "" {
		latest = cliupdate.Check(probeCtx, pkg, afterVer).Latest
	}

	a.emit(providersChangedChannel)
	return cliupdate.UpdateResult{
		Driver:    string(kind),
		Updated:   afterVer != "" && afterVer != beforeVer,
		Installed: afterVer,
		Latest:    latest,
		Output:    tail,
	}, nil
}

func (a *App) driverSettings(kind domain.DriverKind) domain.ProviderSettings {
	if a.registry == nil {
		return domain.ProviderSettings{}
	}
	return a.registry.Settings(kind)
}

func (a *App) driverBinary(kind domain.DriverKind, fallback string) string {
	settings := a.driverSettings(kind)
	if strings.TrimSpace(settings.BinaryPath) != "" {
		return strings.TrimSpace(settings.BinaryPath)
	}
	return fallback
}

func (a *App) defaultBinaryForUpdate(kind domain.DriverKind) string {
	switch kind {
	case domain.DriverClaude:
		return a.driverBinary(kind, "claude")
	case domain.DriverAntigravity:
		return a.driverBinary(kind, "agy")
	case domain.DriverOpenCode:
		return a.driverBinary(kind, "opencode")
	case domain.DriverCodex:
		return a.driverBinary(kind, "codex")
	default:
		return string(kind)
	}
}

// watchClaudeUpdates checks for a newer Claude Code release after startup
// settles and every few hours after. When one is found the window gets an
// event and offers the update; nothing installs on its own.
func (a *App) watchClaudeUpdates(ctx context.Context) {
	check := func() {
		probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		snapshot := provider.ProbeVersion(probeCtx, "claude", domain.ProviderSettings{})
		if snapshot.Availability != domain.AvailabilityReady || snapshot.Version == "" {
			return
		}
		advisory := cliupdate.Check(probeCtx, cliupdate.ClaudePackage, snapshot.Version)
		if advisory.Available {
			a.emit(cliUpdateChannel, map[string]string{
				"installed": advisory.Installed,
				"latest":    advisory.Latest,
			})
		}
	}

	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			check()
		case <-ticker.C:
			check()
		}
	}
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) <= count {
		return strings.TrimSpace(text)
	}
	return strings.Join(lines[len(lines)-count:], "\n")
}
