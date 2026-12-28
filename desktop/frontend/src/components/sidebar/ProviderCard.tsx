import { Button, IconButton, Switch, TextField } from '../../kit';
import React from 'react';
import { ChevronDown, Plus } from '../common/icons';
import { providerIcon } from '../orchestrator/providerIcons';
import { DefaultModels, ProviderDefault } from './useDefaultModels';
import { COPYABLE, emailFromDetail, ProviderAccounts, statusKey } from './useProviderAccounts';
import { ClaudeUpdateState, ProviderUpdateStatus } from '../orchestrator/useClaudeUpdate';
import { isStale, QuotaBar, since, until, UsageRing } from './usageBars';

import { scopedAccount, scopedDriver } from '../orchestrator/chatDefaults';
import { domain, session } from '../../../wailsjs/go/models';

export interface ProviderCardProps {
  entry: ProviderDefault;
  defaultModels: DefaultModels;
  accounts: ProviderAccounts;
  snapshot?: domain.ProviderSnapshot;
  usage: session.DriverUsage[];
  claudeUpdate: ClaudeUpdateState | null;
  cliUpdate?: {
    status?: ProviderUpdateStatus;
    updating: boolean;
    output: string | null;
    error: string | null;
    onUpdate: () => Promise<boolean>;
  };
  isLight: boolean;
}

interface AccountRow {
  key: string;
  accountId?: string;
  name: string;
  usage?: session.DriverUsage;
}

function primaryLimit(entry?: session.DriverUsage) {
  return (
    entry?.limits?.find(
      (l) =>
        (l.window === 'five_hour' || l.window.toLowerCase().includes('5h')) &&
        typeof l.usedPercent === 'number',
    ) ??
    entry?.limits?.find((l) => typeof l.usedPercent === 'number') ??
    entry?.limits?.[0]
  );
}

function capitalize(text: string): string {
  if (!text) return '';
  return text.charAt(0).toUpperCase() + text.slice(1);
}

export const ProviderCard: React.FC<ProviderCardProps> = ({
  entry,
  defaultModels,
  accounts,
  snapshot,
  usage,
  claudeUpdate,
  cliUpdate,
  isLight,
}) => {
  const { provider, enabled } = entry;
  const [open, setOpen] = React.useState<string | null>(null);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const sub = isLight ? 'text-black/45' : 'text-white/40';
  const driverAccounts = snapshot?.accounts ?? [];
  const scopedDefault = scopedAccount(
    accounts.defaults,
    accounts.scope,
    provider.id,
    driverAccounts.map((account) => account.id),
  );
  const projectDefault = scopedDefault.account;
  const defaultCli = scopedDriver(accounts.defaults, accounts.scope);
  const isDefaultCli = defaultCli.driver === provider.id;
  const inProject = accounts.scope === 'project' && Boolean(accounts.project);
  const scopeName = inProject && accounts.project ? accounts.project.name : 'everywhere';

  const rows: AccountRow[] = driverAccounts.map((account) => ({
    key: statusKey(provider.id, account.id),
    accountId: account.id,
    name: account.name,
    usage: usage.find((u) => (u.account || 'default') === account.id),
  }));
  for (const u of usage) {
    if (rows.some((row) => row.usage === u)) continue;
    rows.push({ key: `usage-${u.account || 'run'}`, name: u.accountName || 'This run', usage: u });
  }

  const legacyUpdate = provider.id === 'claude' ? claudeUpdate : null;
  const updateAvailable = Boolean(
    cliUpdate?.status?.available || snapshot?.update?.available || legacyUpdate?.status?.available,
  );
  const updatingNow = Boolean(cliUpdate?.updating || legacyUpdate?.updating);
  const updateOutput = cliUpdate?.output ?? legacyUpdate?.output ?? null;
  const updateError = cliUpdate?.error ?? legacyUpdate?.error ?? null;
  const installedVer = cliUpdate?.status?.installed || snapshot?.version || '';
  const latestVer = cliUpdate?.status?.latest || snapshot?.update?.latest || legacyUpdate?.status?.latest || '';
  const canManualUpdate = Boolean(
    snapshot && snapshot.availability === 'ready' && ['claude', 'antigravity', 'opencode', 'codex'].includes(provider.id),
  );
  const triggerUpdate = () => {
    if (cliUpdate) {
      void cliUpdate.onUpdate();
      return;
    }
    if (legacyUpdate) {
      void legacyUpdate.startUpdate();
    }
  };

  return (
    <div className={`flex flex-col rounded-[16px] font-(family-name:--app-font) ${isLight ? 'bg-black/[0.035]' : 'bg-white/[0.04]'}`}>
      <div className="group flex items-center gap-2.5 px-3.5 pt-3 pb-2.5">
        <img
          src={providerIcon(provider.id, isLight) || provider.icon}
          alt=""
          draggable={false}
          className="w-[18px] h-[18px] object-contain shrink-0 rounded-[3px]"
        />
        <span className={`text-[13.5px] font-semibold tracking-tight truncate ${fg}`}>{provider.name}</span>
        {installedVer && (
          <span className={`text-[10.5px] font-normal tabular-nums ${sub}`}>v{installedVer.replace(/^v/, '')}</span>
        )}
        {isDefaultCli ? (
          <span className={`text-[11px] font-medium tracking-tight ${sub}`}>Default</span>
        ) : enabled ? (
          <Button
            disabled={accounts.busy}
            onClick={() => void accounts.setDefaultDriver(provider.id)}
            variant="plain"
            className={`text-[11px] font-medium tracking-tight disabled:opacity-40 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 transition-opacity ${
              isLight ? 'text-black/45 hover:text-black/80' : 'text-white/40 hover:text-white/80'
            }`}
            title={`Start new chats with ${provider.name} ${inProject ? `in ${scopeName}` : 'everywhere'}`}
          >
            Make default
          </Button>
        ) : null}
        {isDefaultCli && inProject && defaultCli.overridden && (
          <Button
            disabled={accounts.busy}
            onClick={() => void accounts.resetDefaultDriver()}
            tone="muted"
            className="text-[11px] font-medium tracking-tight disabled:opacity-40"
            title="Use the default from everywhere"
          >
            Reset
          </Button>
        )}
        <span className="flex-1" />
        {updateAvailable ? (
          <Button
            disabled={updatingNow}
            onClick={triggerUpdate}
            variant="soft"
            tone="normal"
            className="h-[24px] px-2.5 rounded-full text-[11px] font-medium shrink-0"
            title={latestVer ? `${installedVer} → ${latestVer}` : 'Update'}
          >
            {updatingNow ? 'Updating…' : latestVer ? `Update · ${latestVer}` : 'Update'}
          </Button>
        ) : canManualUpdate && (provider.id === 'antigravity' || updatingNow) ? (
          <Button
            disabled={updatingNow}
            onClick={triggerUpdate}
            tone="muted"
            className="text-[11px] font-medium tracking-tight shrink-0"
            title={`Update ${provider.name}`}
          >
            {updatingNow ? 'Updating…' : 'Update'}
          </Button>
        ) : null}
        <Switch checked={enabled} onChange={() => void defaultModels.toggle(provider.id, !enabled)} label={`Enable ${provider.name}`} />
      </div>

      {(updateOutput || updateError) && (
        <span className={`px-3.5 pb-2.5 text-[11px] leading-snug ${updateError ? 'text-rose-400' : sub}`}>
          {updateError ?? updateOutput}
        </span>
      )}

      {rows.length > 0 && (
        <div className={`flex flex-col border-t ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
          {rows.map((row) => {
            const status = row.accountId ? accounts.statuses[statusKey(provider.id, row.accountId)] : undefined;
            const accountObj = driverAccounts.find((a) => a.id === row.accountId);
            const authMode = accountObj?.authMode;
            const email = emailFromDetail(status?.detail);
            const title = email || row.name;
            const emailLocal = email ? email.split('@')[0].toLowerCase() : '';
            const normalizedName = row.name.trim().toLowerCase();
            const nameMatchesEmail = Boolean(
              email && (normalizedName === email.toLowerCase() || normalizedName === emailLocal),
            );
            const label = email
              ? nameMatchesEmail
                ? ''
                : row.name
              : status?.known
                ? status.signedIn
                  ? 'Signed in'
                  : 'Not signed in'
                : status?.checking
                  ? 'Checking…'
                  : '';
            const limit = primaryLimit(row.usage);
            const used = limit?.usedPercent;
            const known = typeof used === 'number';
            const isOpen = open === row.key;
            const renaming = accounts.renaming === row.key;
            const confirming = accounts.confirmRemove === row.key;
            const isDefault = (row.accountId || 'default') === (projectDefault || 'default');
            const resetText = limit?.resetsAt ? capitalize(until(limit.resetsAt)) : '';
            const subtitle = [label, resetText].filter(Boolean).join(' · ') || (email ? 'Signed in' : '');
            return (
              <div key={row.key} className="group/row flex flex-col">
                <div className="flex items-center gap-3 px-3.5 py-2.5">
                  <UsageRing used={used} size={36} isLight={isLight} label={known ? `${used}%` : '—'} />
                  {renaming && row.accountId ? (
                    <form
                      className="flex items-center gap-2 flex-1 min-w-0"
                      onSubmit={(event) => {
                        event.preventDefault();
                        void accounts.rename(provider.id, row.accountId!);
                      }}
                    >
                      <TextField autoFocus value={accounts.renameText} onChange={(event) => accounts.setRenameText(event.target.value)} className="h-[28px] flex-1 min-w-0 px-3 rounded-full text-[12px]" />
                      <Button type="submit" disabled={accounts.busy || !accounts.renameText.trim()} tone="muted" className="text-[11.5px] font-medium tracking-tight">
                        Save
                      </Button>
                      <Button onClick={() => accounts.setRenaming(null)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                        Cancel
                      </Button>
                    </form>
                  ) : (
                    <>
                      <span className="flex flex-col min-w-0 flex-1">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className={`text-[12.5px] font-medium tracking-tight truncate ${fg}`} title={status?.detail}>
                            {title}
                          </span>
                          {authMode === 'api_key' && (
                            <span className={`text-[10.5px] font-normal tracking-tight shrink-0 ${sub}`}>
                              API key
                            </span>
                          )}
                          {driverAccounts.length > 1 && (
                            isDefault ? (
                              <span className={`text-[10.5px] font-medium tracking-tight shrink-0 ${sub}`}>
                                Default
                              </span>
                            ) : (
                              <Button
                                disabled={accounts.busy}
                                onClick={(e) => {
                                  e.stopPropagation();
                                  void accounts.setDefaultAccount(provider.id, row.accountId || 'default');
                                }}
                                variant="plain"
                                className={`text-[10.5px] font-medium tracking-tight shrink-0 opacity-0 group-hover/row:opacity-100 focus-visible:opacity-100 transition-opacity ${
                                  isLight ? 'text-black/45 hover:text-black/80' : 'text-white/40 hover:text-white/80'
                                }`}
                                title={inProject ? `Make default for ${scopeName}` : 'Make default everywhere'}
                              >
                                Make default
                              </Button>
                            )
                          )}
                          {isDefault && inProject && scopedDefault.overridden && driverAccounts.length > 1 && (
                            <Button
                              disabled={accounts.busy}
                              onClick={(e) => {
                                e.stopPropagation();
                                void accounts.resetDefaultAccount(provider.id);
                              }}
                              tone="faint"
                              className="text-[10.5px] font-medium tracking-tight shrink-0 disabled:opacity-40"
                              title="Use the default from everywhere"
                            >
                              Reset
                            </Button>
                          )}
                        </div>
                        {subtitle && (
                          <span className={`text-[11px] tracking-tight truncate ${sub}`}>
                            {subtitle}
                          </span>
                        )}
                      </span>
                      <IconButton
                        title="Account options"
                        aria-label="Account options"
                        onClick={() => setOpen(isOpen ? null : row.key)}
                        size={26}
                        variant="ghost"
                        tone="muted"
                        className="shrink-0"
                      >
                        <ChevronDown size={14} strokeWidth={2} className={`transition-transform duration-200 ${isOpen ? 'rotate-180' : ''}`} />
                      </IconButton>
                    </>
                  )}
                </div>
                {isOpen && !renaming && (
                  <div className="flex flex-col gap-2.5 pl-[62px] pr-3.5 pb-3">
                    {row.usage?.limits?.map((l) => (
                      <QuotaBar key={`${row.key}-${l.window}`} limit={l} isLight={isLight} />
                    ))}
                    {!!row.usage?.limitsFetchedAt && isStale(row.usage.limitsFetchedAt) && (
                      <span className={`text-[10.5px] ${isLight ? 'text-amber-700' : 'text-amber-300/80'}`}>
                        Updated {since(row.usage.limitsFetchedAt)}
                      </span>
                    )}
                    {row.usage?.limitsError && <span className={`text-[10.5px] leading-relaxed ${sub}`}>{row.usage.limitsError}</span>}
                    {row.accountId && (
                      <div className="flex items-center gap-3">
                        {confirming ? (
                          <>
                            <Button disabled={accounts.busy} onClick={() => void accounts.remove(provider.id, row.accountId!)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40 !text-rose-400">
                              Remove
                            </Button>
                            <Button onClick={() => accounts.setConfirmRemove(null)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                              Keep
                            </Button>
                          </>
                        ) : (
                          <>
                            {driverAccounts.length > 1 && !isDefault && (
                              <Button
                                disabled={accounts.busy}
                                onClick={() => void accounts.setDefaultAccount(provider.id, row.accountId || 'default')}
                                tone="muted"
                                className="text-[11.5px] font-medium tracking-tight disabled:opacity-40"
                                title={inProject ? `Set as default account for ${scopeName}` : 'Set as default account everywhere'}
                              >
                                Set as default
                              </Button>
                            )}
                            {!(provider.id === 'antigravity' && authMode === 'api_key') && (
                              <Button disabled={accounts.busy} onClick={() => void accounts.signIn(provider.id, row.accountId!)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                                {status?.signedIn ? 'Sign in again' : 'Sign in'}
                              </Button>
                            )}
                            <Button
                              onClick={() => {
                                accounts.setRenaming(row.key);
                                accounts.setRenameText(row.name);
                              }}
                              tone="muted"
                              className="text-[11.5px] font-medium tracking-tight disabled:opacity-40"
                            >
                              Rename
                            </Button>
                            {row.accountId !== 'default' && (
                              <Button onClick={() => accounts.setConfirmRemove(row.key)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                                Remove
                              </Button>
                            )}
                          </>
                        )}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {snapshot && (
        <div className={`flex items-center gap-3 px-3.5 py-2.5 border-t ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
          {accounts.adding === provider.id ? (
            <form
              className="flex flex-col gap-2 flex-1"
              onSubmit={(event) => {
                event.preventDefault();
                void accounts.add(provider.id);
              }}
            >
              <div className="flex items-center gap-2">
                <TextField
                  autoFocus
                  placeholder="Account name"
                  value={accounts.name}
                  onChange={(event) => accounts.setName(event.target.value)}
                  className="h-[28px] flex-1 min-w-0 px-3 rounded-full text-[12px]"
                />
                <Button
                  type="submit"
                  disabled={
                    accounts.busy ||
                    !accounts.name.trim() ||
                    (provider.id === 'antigravity' && accounts.authMode === 'api_key' && !accounts.apiKey.trim())
                  }
                  tone="muted"
                  className="text-[11.5px] font-medium tracking-tight"
                >
                  Add
                </Button>
                <Button onClick={() => accounts.setAdding(null)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                  Cancel
                </Button>
              </div>
              {provider.id === 'antigravity' && (
                <div className="flex flex-col gap-1.5 pt-0.5">
                  <div className="flex items-center gap-3.5 px-0.5 text-[11px]">
                    {([
                      { id: 'isolated', label: 'Google sign-in' },
                      { id: 'api_key', label: 'API key' },
                    ] as const).map((mode) => {
                      const activeMode = accounts.authMode === mode.id;
                      return (
                        <Button
                          key={mode.id}
                          type="button"
                          variant="plain"
                          onClick={() => accounts.setAuthMode(mode.id)}
                          className={`text-[11.5px] tracking-tight transition-colors ${
                            activeMode
                              ? isLight
                                ? 'text-black font-medium'
                                : 'text-white font-medium'
                              : isLight
                                ? 'text-black/45 hover:text-black/75'
                                : 'text-white/40 hover:text-white/70'
                          }`}
                        >
                          {mode.label}
                        </Button>
                      );
                    })}
                  </div>
                  {accounts.authMode === 'api_key' && (
                    <TextField
                      placeholder="Paste API key"
                      type="password"
                      value={accounts.apiKey}
                      onChange={(event) => accounts.setApiKey(event.target.value)}
                      className="h-[28px] flex-1 min-w-0 px-3 rounded-full text-[12px]"
                    />
                  )}
                </div>
              )}
              {COPYABLE.has(provider.id) && (
                <label className={`flex items-center gap-1.5 text-[11px] cursor-pointer ${sub}`}>
                  <input type="checkbox" checked={accounts.copySettings} onChange={(event) => accounts.setCopySettings(event.target.checked)} />
                  Copy settings from {driverAccounts[0]?.name || 'Default'}
                </label>
              )}
            </form>
          ) : (
            <Button
              onClick={() => {
                accounts.setAdding(provider.id);
                accounts.setName('');
              }}
              tone="muted"
              className="text-[11.5px] font-medium tracking-tight disabled:opacity-40 flex items-center gap-1"
            >
              <Plus size={13} strokeWidth={2} />
              Add account
            </Button>
          )}
        </div>
      )}
    </div>
  );
};
