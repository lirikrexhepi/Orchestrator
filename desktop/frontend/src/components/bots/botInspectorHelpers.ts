import type { BotModel } from './types';

export type InspectorTab = 'identity' | 'abilities' | 'schedule' | 'memory';

export const INSPECTOR_TABS: ReadonlyArray<{ id: InspectorTab; label: string }> = [
  { id: 'identity', label: 'Identity' },
  { id: 'abilities', label: 'Abilities' },
  { id: 'schedule', label: 'Schedule' },
  { id: 'memory', label: 'Memory' },
];

export function patchBotDraft(draft: BotModel, patch: Partial<BotModel>): BotModel {
  return {
    ...draft,
    ...patch,
    schedule: patch.schedule ? { ...draft.schedule, ...patch.schedule } : draft.schedule,
  };
}

export function buildBotSavePayload(draft: BotModel, fallback?: BotModel | null): BotModel {
  if (!fallback) {
    return {
      ...draft,
      accountIds: draft.accountIds ? [...draft.accountIds] : undefined,
      subagentAccounts: draft.subagentAccounts ? [...draft.subagentAccounts] : undefined,
      allowedSecrets: draft.allowedSecrets ? [...draft.allowedSecrets] : undefined,
      scopePaths: draft.scopePaths ? [...draft.scopePaths] : undefined,
      mcpServers: [...(draft.mcpServers || [])],
      approvalRules: draft.approvalRules ? [...draft.approvalRules] : undefined,
      schedule: { ...draft.schedule },
    };
  }
  return {
    ...fallback,
    ...draft,
    accountIds: draft.accountIds ? [...draft.accountIds] : fallback.accountIds ? [...fallback.accountIds] : undefined,
    subagentAccounts: draft.subagentAccounts
      ? [...draft.subagentAccounts]
      : fallback.subagentAccounts
        ? [...fallback.subagentAccounts]
        : undefined,
    allowedSecrets: draft.allowedSecrets
      ? [...draft.allowedSecrets]
      : fallback.allowedSecrets
        ? [...fallback.allowedSecrets]
        : undefined,
    scopePaths: draft.scopePaths ? [...draft.scopePaths] : fallback.scopePaths ? [...fallback.scopePaths] : undefined,
    mcpServers: Array.isArray(draft.mcpServers) ? [...draft.mcpServers] : [...(fallback.mcpServers || [])],
    approvalRules: draft.approvalRules
      ? [...draft.approvalRules]
      : fallback.approvalRules
        ? [...fallback.approvalRules]
        : undefined,
    schedule: { ...fallback.schedule, ...draft.schedule },
  };
}
