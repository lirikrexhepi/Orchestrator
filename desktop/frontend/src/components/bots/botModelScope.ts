import type { ProviderOption } from './types';

export interface ScopedModelOption {
  value: string;
  label: string;
}

export interface ScopedModelsResult {
  models: Array<{ id: string; label: string }>;
  supportedIds: Set<string>;
  known: boolean;
}

function dedupeModels(list: ReadonlyArray<{ id: string; label?: string }>): Array<{ id: string; label: string }> {
  const seen = new Set<string>();
  const out: Array<{ id: string; label: string }> = [];
  for (const m of list) {
    const id = (m.id || '').trim();
    if (!id) continue;
    const key = id.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ id, label: m.label || id });
  }
  return out;
}

function toResult(models: ReadonlyArray<{ id: string; label?: string }>, known: boolean): ScopedModelsResult {
  const deduped = dedupeModels(models);
  const supportedIds = new Set<string>();
  for (const m of deduped) {
    supportedIds.add(m.id.toLowerCase());
  }
  return { models: deduped, supportedIds, known };
}

export function resolveScopedModels(
  provider: ProviderOption | undefined,
  selectedAccountIds: readonly string[],
): ScopedModelsResult {
  if (!provider) {
    return { models: [], supportedIds: new Set(), known: false };
  }
  const driverLow = (provider.driver || '').toLowerCase();
  const accounts = provider.accounts || [];
  const providerModels = provider.models || [];

  let targets: typeof accounts = [];
  if (selectedAccountIds.length > 0) {
    for (const id of selectedAccountIds) {
      const match = accounts.find((a) => a.id === id);
      if (match) targets.push(match);
    }
  } else if (accounts.length > 0) {
    const defAcc = accounts.find((a) => a.id === 'default');
    if (defAcc) {
      targets = [defAcc];
    } else {
      return toResult(providerModels, providerModels.length > 0);
    }
  } else {
    return toResult(providerModels, providerModels.length > 0);
  }

  if (targets.length === 0) {
    if (driverLow === 'antigravity' && selectedAccountIds.some((id) => id !== 'default')) {
      return { models: [], supportedIds: new Set(), known: false };
    }
    return toResult(providerModels, providerModels.length > 0);
  }

  if (targets.length === 1) {
    const acc = targets[0];
    if (Array.isArray(acc.models) && acc.models.length > 0) {
      return toResult(acc.models, true);
    }
    if (driverLow === 'antigravity' && acc.id !== 'default') {
      return { models: [], supportedIds: new Set(), known: false };
    }
    return toResult(providerModels, providerModels.length > 0);
  }

  const loaded = targets.filter((a) => Array.isArray(a.models) && a.models.length > 0);
  if (loaded.length === 0) {
    if (driverLow === 'antigravity') {
      return { models: [], supportedIds: new Set(), known: false };
    }
    return toResult(providerModels, providerModels.length > 0);
  }

  const restSets = loaded.slice(1).map((a) => {
    const set = new Set<string>();
    for (const m of a.models || []) {
      const id = (m.id || '').trim().toLowerCase();
      if (id) set.add(id);
    }
    return set;
  });

  const shared = (loaded[0].models || []).filter((m) => {
    const key = (m.id || '').trim().toLowerCase();
    return Boolean(key) && restSets.every((s) => s.has(key));
  });
  return toResult(shared, true);
}

export function isModelUnsupportedOnAccounts(
  provider: ProviderOption | undefined,
  selectedAccountIds: readonly string[],
  modelId: string,
): boolean {
  const trimmed = (modelId || '').trim();
  if (!trimmed) return false;
  const scoped = resolveScopedModels(provider, selectedAccountIds);
  return scoped.known && !scoped.supportedIds.has(trimmed.toLowerCase());
}

export function reconcileModelForAccounts(
  provider: ProviderOption | undefined,
  nextAccountIds: readonly string[],
  currentModel: string,
): string {
  return isModelUnsupportedOnAccounts(provider, nextAccountIds, currentModel) ? '' : currentModel;
}

export function buildScopedModelOptions(
  provider: ProviderOption | undefined,
  selectedAccountIds: readonly string[],
  currentModel: string,
  defaultLabel = 'Default',
): ScopedModelOption[] {
  const scoped = resolveScopedModels(provider, selectedAccountIds);
  const options: ScopedModelOption[] = [{ value: '', label: defaultLabel }];
  const seen = new Set<string>();
  for (const m of scoped.models) {
    const key = m.id.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    options.push({ value: m.id, label: m.label || m.id });
  }
  const trimmedCurrent = (currentModel || '').trim();
  if (trimmedCurrent && !seen.has(trimmedCurrent.toLowerCase())) {
    const unsupported = isModelUnsupportedOnAccounts(provider, selectedAccountIds, trimmedCurrent);
    options.push({
      value: trimmedCurrent,
      label: unsupported ? `${trimmedCurrent} (unavailable)` : trimmedCurrent,
    });
  }
  return options;
}
