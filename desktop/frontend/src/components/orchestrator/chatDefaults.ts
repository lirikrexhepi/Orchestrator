export interface ChatDefaultsSnapshot {
  projectPath: string;
  driver: string;
  accounts: Record<string, string>;
}

export interface SessionAccount {
  providerId: string;
  account: string;
}

export interface DefaultsPlan {
  resetChosen: boolean;
  switchProvider: string;
}

export interface SettlePlan {
  switchProvider: string;
  reapplyAccount: boolean;
}

export const EMPTY_CHAT_DEFAULTS: ChatDefaultsSnapshot = { projectPath: '', driver: '', accounts: {} };

export const DEFAULT_ACCOUNT = 'default';

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export function normalizePath(path: string): string {
  return path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();
}

export function samePath(a: string, b: string): boolean {
  return normalizePath(a) === normalizePath(b);
}

export function toChatDefaults(raw: unknown): ChatDefaultsSnapshot {
  const value = (raw ?? {}) as { project?: { path?: unknown } | null; resolved?: { driver?: unknown; accounts?: unknown } };
  const accounts: Record<string, string> = {};
  const rawAccounts = value.resolved?.accounts;
  if (rawAccounts && typeof rawAccounts === 'object') {
    for (const [driver, account] of Object.entries(rawAccounts as Record<string, unknown>)) {
      const id = text(account);
      if (text(driver) && id) accounts[text(driver)] = id;
    }
  }
  return {
    projectPath: text(value.project?.path),
    driver: text(value.resolved?.driver),
    accounts,
  };
}

export function sameChatDefaults(a: ChatDefaultsSnapshot, b: ChatDefaultsSnapshot): boolean {
  if (!samePath(a.projectPath, b.projectPath) || a.driver !== b.driver) return false;
  const keys = new Set([...Object.keys(a.accounts), ...Object.keys(b.accounts)]);
  for (const key of keys) {
    if (a.accounts[key] !== b.accounts[key]) return false;
  }
  return true;
}

export function pickShownAccount(input: {
  providerId: string;
  available: string[];
  pending?: SessionAccount;
  focused?: SessionAccount | null;
  chosen?: string;
  defaults: ChatDefaultsSnapshot;
}): string {
  const { providerId, available, pending, focused, chosen, defaults } = input;
  const wanted =
    (pending?.providerId === providerId && pending.account) ||
    (focused?.providerId === providerId && (focused.account || DEFAULT_ACCOUNT)) ||
    chosen ||
    defaults.accounts[providerId] ||
    DEFAULT_ACCOUNT;
  return available.includes(wanted) ? wanted : DEFAULT_ACCOUNT;
}

export function pickStartingProvider(input: {
  providers: string[];
  defaultDriver: string;
  pinnedProvider?: string;
}): string {
  const { providers, defaultDriver, pinnedProvider } = input;
  if (defaultDriver && providers.includes(defaultDriver)) return defaultDriver;
  if (pinnedProvider && providers.includes(pinnedProvider)) return pinnedProvider;
  if (providers.includes('claude')) return 'claude';
  return providers[0] ?? '';
}

export function planDefaultsChange(input: {
  previous: ChatDefaultsSnapshot;
  next: ChatDefaultsSnapshot;
  selectedProviderId: string;
  providers: string[];
  focused: boolean;
}): DefaultsPlan {
  const { previous, next, selectedProviderId, providers, focused } = input;
  const projectChanged = !samePath(previous.projectPath, next.projectPath);
  const driverChanged = previous.driver !== next.driver;
  const wantsSwitch =
    !focused &&
    (projectChanged || driverChanged) &&
    next.driver !== '' &&
    next.driver !== selectedProviderId &&
    providers.includes(next.driver);
  return { resetChosen: projectChanged, switchProvider: wantsSwitch ? next.driver : '' };
}

export function planDeferredSettle(input: {
  from: ChatDefaultsSnapshot;
  now: ChatDefaultsSnapshot;
  selectedProviderId: string;
  providers: string[];
}): SettlePlan {
  const { from, now, selectedProviderId, providers } = input;
  if (sameChatDefaults(from, now)) return { switchProvider: '', reapplyAccount: false };
  const { switchProvider } = planDefaultsChange({ previous: from, next: now, selectedProviderId, providers, focused: false });
  if (switchProvider) return { switchProvider, reapplyAccount: false };
  const reapplyAccount =
    selectedProviderId !== '' &&
    (!samePath(from.projectPath, now.projectPath) || from.accounts[selectedProviderId] !== now.accounts[selectedProviderId]);
  return { switchProvider: '', reapplyAccount };
}

export function pickSpawnAccount(input: {
  explicit?: string;
  chosen?: string;
  shown: string;
  defaultsProject: string;
  spawnProject: string;
}): string {
  if (input.explicit) return input.explicit;
  if (!samePath(input.defaultsProject, input.spawnProject)) return '';
  return input.chosen || input.shown;
}

export type DefaultScope = 'global' | 'project';

interface DefaultsLayer {
  driver?: string;
  accounts?: Record<string, string> | null;
}

export interface DefaultsPayload {
  global?: DefaultsLayer | null;
  project?: DefaultsLayer | null;
  resolved?: DefaultsLayer | null;
}

export function scopedDriver(payload: DefaultsPayload | null | undefined, scope: DefaultScope): { driver: string; overridden: boolean } {
  if (scope === 'global' || !payload?.project) return { driver: text(payload?.global?.driver), overridden: false };
  return { driver: text(payload.resolved?.driver), overridden: text(payload.project.driver) !== '' };
}

export function scopedAccount(
  payload: DefaultsPayload | null | undefined,
  scope: DefaultScope,
  driver: string,
  available: string[],
): { account: string; overridden: boolean } {
  const useGlobal = scope === 'global' || !payload?.project;
  const id = text((useGlobal ? payload?.global : payload?.resolved)?.accounts?.[driver]);
  return {
    account: available.includes(id) ? id : DEFAULT_ACCOUNT,
    overridden: !useGlobal && text(payload?.project?.accounts?.[driver]) !== '',
  };
}
