import type { DeviceProject, DeviceView, RemoteThreadSummary } from './deviceRouting';
import type { domain, files, slashcmd, terminal } from '../../../wailsjs/go/models';

export interface PairingBundle {
  code: string;
  uri: string;
  scope: 'full' | 'read_only';
  expiresAt: number;
  qrCodePng?: string;
  routes: Array<{ kind: string; url: string }>;
  tlsFingerprint?: string;
  deviceId: string;
  deviceName: string;
}

export interface DiscoveredTailnetPeer {
  hostName: string;
  dnsName: string;
  ip: string;
  os: string;
  online: boolean;
}

export interface TrustedClientView {
  id: string;
  deviceId?: string;
  name: string;
  os?: string;
  kind: 'phone' | 'desktop' | 'agent';
  scope: 'full' | 'read_only';
  createdAt: number;
  lastSeenAt?: number;
  revoked?: boolean;
}

export interface RemoteThreadLoad {
  hostId: string;
  hostName: string;
  threadId: string;
  events: domain.RuntimeEvent[];
  lastSeq: number;
}

export interface RemoteSpawnResult {
  hostId: string;
  hostName: string;
  threadId: string;
}

export interface RemoteModelChoice {
  driver: string;
  account?: string;
  model: string;
  options?: Record<string, unknown>;
}

export interface RemoteNewAgentRequest {
  prompt: string;
  title?: string;
  cwd: string;
  choice: RemoteModelChoice;
  autoApprove: boolean;
  files?: domain.FileRef[];
}

export interface PeerAppBindings {
  GetLocalDevice?: () => Promise<{ id: string; name: string; os: string }>;
  RenameLocalDevice?: (name: string) => Promise<{ id: string; name: string; os: string }>;
  ListDevices?: () => Promise<DeviceView[]>;
  StartDevicePairing?: (scope: string) => Promise<PairingBundle>;
  PairWithDevice?: (bundleOrCode: string, mutual: boolean) => Promise<DeviceView>;
  DiscoverTailnetDevices?: () => Promise<DiscoveredTailnetPeer[]>;
  UnlinkDevice?: (deviceId: string) => Promise<void>;
  ListTrustedClients?: () => Promise<TrustedClientView[]>;
  RevokeTrustedClient?: (clientId: string) => Promise<void>;
  ListProvidersForHost?: (hostId: string, force: boolean) => Promise<domain.ProviderSnapshot[]>;
  ListProjectsForHost?: (hostId: string) => Promise<DeviceProject[]>;
  BrowseRemoteFolders?: (hostId: string, path: string) => Promise<{
    places?: Array<{ name: string; path: string }>;
    folder?: { path: string; parent?: string; entries: Array<{ name: string; path: string }> };
  }>;
  AddRemoteProject?: (hostId: string, path: string) => Promise<DeviceProject>;
  ListRemoteThreads?: (hostId: string) => Promise<RemoteThreadSummary[]>;
  LoadRemoteThread?: (hostId: string, threadId: string) => Promise<RemoteThreadLoad>;
  DetachRemoteThread?: (hostId: string, threadId: string) => Promise<void>;
  SpawnRemoteAgent?: (hostId: string, req: RemoteNewAgentRequest) => Promise<RemoteSpawnResult>;
  SendRemoteTurn?: (
    hostId: string,
    threadId: string,
    text: string,
    files: domain.FileRef[],
    choice?: RemoteModelChoice | null,
  ) => Promise<void>;
  ListSlashCommandsForHost?: (hostId: string, driver: string, cwd: string) => Promise<slashcmd.Command[]>;
  ResolveRemoteMedia?: (hostId: string, threadId: string, mediaId: string) => Promise<string>;
  GitOverviewForHost?: (hostId: string, root: string) => Promise<domain.WorktreeChanges[]>;
  GitFileDiffForHost?: (hostId: string, checkout: string, file: string, staged: boolean) => Promise<domain.DiffFile>;
  GitCommitDiffForHost?: (hostId: string, checkout: string, sha: string) => Promise<domain.DiffFile[]>;
  GitStageForHost?: (hostId: string, checkout: string, paths: string[]) => Promise<void>;
  GitUnstageForHost?: (hostId: string, checkout: string, paths: string[]) => Promise<void>;
  GitCommitForHost?: (hostId: string, checkout: string, summary: string, description: string) => Promise<void>;
  GitPushForHost?: (hostId: string, checkout: string) => Promise<void>;
  GitPullRequestURLForHost?: (hostId: string, checkout: string) => Promise<string>;
  ResolveFileReposForHost?: (hostId: string, paths: string[]) => Promise<Record<string, { root: string; name: string; branch?: string; isGit: boolean }>>;
  ProjectTreeForHost?: (hostId: string, root: string, dir: string) => Promise<files.Entry[]>;
  ProjectTreeStatusForHost?: (hostId: string, root: string) => Promise<files.TreeStatus>;
  ProjectFileForHost?: (hostId: string, root: string, path: string) => Promise<files.Content>;
  TerminalOpenForHost?: (hostId: string, threadId: string, cwd: string, title: string, cols: number, rows: number) => Promise<terminal.SessionInfo>;
  TerminalListForHost?: (hostId: string, threadId: string) => Promise<terminal.SessionInfo[]>;
  TerminalResizeForHost?: (hostId: string, id: string, cols: number, rows: number) => Promise<void>;
  TerminalCloseForHost?: (hostId: string, id: string) => Promise<void>;
  TerminalRemoteWSURL?: (hostId: string, termId: string) => Promise<{ wsUrl: string; token: string }>;
}

export function peerApp(): PeerAppBindings {
  return ((window as unknown as { go?: { main?: { App?: PeerAppBindings } } })?.go?.main?.App) ?? {};
}
