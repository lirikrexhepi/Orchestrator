export interface DeviceProviderModel {
  id: string;
  displayName?: string;
  name?: string;
  default?: boolean;
  options?: unknown[];
}

export interface DeviceProviderAccount {
  id: string;
  name: string;
  models?: DeviceProviderModel[];
}

export interface DeviceProviderSnapshot {
  driver: string;
  displayName?: string;
  availability?: string;
  models?: DeviceProviderModel[];
  accounts?: DeviceProviderAccount[];
  settings?: { enabled?: boolean; model?: string; accountDefaults?: Record<string, unknown> };
}

export interface DeviceProject {
  id: string;
  name: string;
  path: string;
  isGit?: boolean;
  gitRemote?: string;
  totalAgents?: number;
  runningAgents?: number;
  lastActivity?: number;
}

export interface DeviceView {
  id: string;
  name: string;
  os: string;
  isSelf: boolean;
  online: boolean;
  scope: 'full' | 'read_only';
  acceptingDelegations: boolean;
  activeAgents: number;
  connectedRoute?: string;
  latencyMs?: number;
  protocolVersion?: number;
  capabilities?: string[];
  lastSeenAt?: number;
  lastError?: string;
  providers?: DeviceProviderSnapshot[];
  projects?: DeviceProject[];
}

export interface RemoteThreadSummary {
  workspaceId?: string;
  hostId?: string;
  threadId: string;
  title: string;
  kind: string;
  driver: string;
  account?: string;
  drivers?: string[];
  model?: string;
  state?: string;
  cwd?: string;
  projectCwd?: string;
  projectName?: string;
  branch?: string;
  live: boolean;
  busy: boolean;
  lastActivity?: number;
  preview?: string;
  attention?: string;
}

/** Canonicalizes git remotes identically to Go's peers.NormalizeGitRemote. */
export function normalizeGitRemote(raw?: string): string {
  let s = (raw || '').trim();
  if (!s) return '';
  if (!s.includes('://')) {
    const at = s.indexOf('@');
    if (at >= 0) s = s.slice(at + 1);
    const colon = s.indexOf(':');
    if (colon >= 0) s = `${s.slice(0, colon)}/${s.slice(colon + 1)}`;
  } else {
    try {
      const u = new URL(s);
      const host = u.hostname.toLowerCase();
      const p = u.pathname.replace(/^\/+|\/+$/g, '');
      if (host && p) s = `${host}/${p}`;
    } catch {
      // fall through to generic cleanup
    }
  }
  s = s.toLowerCase().replace(/\\/g, '/').replace(/\/+$/, '').replace(/\.git$/, '').replace(/^www\./, '');
  return s;
}

/** Returns true only when at least one non-self paired peer exists. */
export function hasLinkedPeers(devices: DeviceView[]): boolean {
  return devices.some((d) => !d.isSelf);
}

/** Splits devices for the compact monochrome inline strip in GlassInput.
 *  Shows `This device` + up to 2 peers inline (online first), overflowing the rest. */
export function splitDevicesForStrip(
  devices: DeviceView[],
  selectedHostId: string,
  maxInlinePeers = 2,
): { inline: DeviceView[]; overflow: DeviceView[]; visible: boolean } {
  const peers = devices.filter((d) => !d.isSelf);
  if (peers.length === 0) {
    return { inline: [], overflow: [], visible: false };
  }
  const self = devices.find((d) => d.isSelf);
  const sortedPeers = [...peers].sort((a, b) => {
    if (a.online !== b.online) return a.online ? -1 : 1;
    // Keep the currently selected peer visible inline if possible.
    if (a.id === selectedHostId) return -1;
    if (b.id === selectedHostId) return 1;
    return (b.lastSeenAt || 0) - (a.lastSeenAt || 0);
  });

  const inlinePeers = sortedPeers.slice(0, maxInlinePeers);
  const overflow = sortedPeers.slice(maxInlinePeers);
  const inline = self ? [self, ...inlinePeers] : inlinePeers;
  return { inline, overflow, visible: true };
}

/** Orders devices for the composer dropdown: this device first, then online peers,
 *  then offline peers. */
export function sortDevicesForMenu(devices: DeviceView[]): DeviceView[] {
  const self = devices.filter((d) => d.isSelf);
  const peers = devices
    .filter((d) => !d.isSelf)
    .sort((a, b) => {
      if (a.online !== b.online) return a.online ? -1 : 1;
      return (b.lastSeenAt || 0) - (a.lastSeenAt || 0);
    });
  return [...self, ...peers];
}

/** Only online devices (or self) may be selected as a target host. */
export function isDeviceSelectable(device: DeviceView): boolean {
  return device.isSelf || device.online;
}

/** Resolves effective host target on a thin laptop with zero local CLIs:
 *  only auto-picks an online peer when no explicit host is chosen and local has 0 ready providers. */
export function resolveInitialHostId(
  devices: DeviceView[],
  localReadyProviderCount: number,
  currentSelectedHostId: string,
): string {
  if (currentSelectedHostId) {
    return currentSelectedHostId;
  }
  if (localReadyProviderCount > 0) {
    return '';
  }
  const onlinePeerWithProviders = devices.find(
    (d) => !d.isSelf && d.online && (d.providers?.some((p) => p.availability === 'ready' || !p.availability) ?? false),
  );
  return onlinePeerWithProviders?.id ?? '';
}

/** Detects when a user drafted a message targeting a remote peer that went offline.
 *  Never silently falls back to local. */
export function getSendBlockReason(
  devices: DeviceView[],
  targetHostId: string,
): { blocked: boolean; hostName?: string; reason?: string } {
  if (!targetHostId) return { blocked: false };
  const target = devices.find((d) => d.id === targetHostId);
  if (!target) {
    return { blocked: true, hostName: 'Remote device', reason: 'Selected device is unavailable' };
  }
  if (!target.isSelf && !target.online) {
    return { blocked: true, hostName: target.name, reason: `${target.name} is offline` };
  }
  return { blocked: false, hostName: target.name };
}

/** Matches a local or remote project against another host's project list by normalized Git remote. */
export function findMatchingProject(
  source: { path?: string; gitRemote?: string },
  candidates: DeviceProject[],
): DeviceProject | undefined {
  const key = normalizeGitRemote(source.gitRemote);
  if (!key) return undefined;
  return candidates.find((p) => normalizeGitRemote(p.gitRemote) === key);
}

/** Correlates projects across multiple hosts by git remote key (non-git folders stay host-scoped). */
export function projectCorrelationKey(hostId: string, project: { path: string; gitRemote?: string }): string {
  const remoteKey = normalizeGitRemote(project.gitRemote);
  if (remoteKey) return `git:${remoteKey}`;
  return `path:${hostId}:${project.path.replace(/\\/g, '/').toLowerCase().replace(/\/+$/, '')}`;
}

/** Formats relative offline timestamp for tooltips/subtitles. */
export function formatLastSeen(lastSeenAt?: number): string {
  if (!lastSeenAt) return 'Offline';
  const seconds = Math.max(0, Math.round((Date.now() - lastSeenAt) / 1000));
  if (seconds < 60) return 'Last seen just now';
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `Last seen ${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `Last seen ${hours}h ago`;
  const days = Math.round(hours / 24);
  return `Last seen ${days}d ago`;
}
