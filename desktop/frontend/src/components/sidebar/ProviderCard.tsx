import { Button, Switch, TextField } from '../../kit';
import React from 'react';
import { ChevronDown, Plus } from '../common/icons';
import { providerIcon } from '../orchestrator/providerIcons';
import { DefaultModels, ProviderDefault } from './useDefaultModels';
import { COPYABLE, emailFromDetail, ProviderAccounts, statusKey } from './useProviderAccounts';
import { ClaudeUpdateState, ProviderUpdateStatus } from '../orchestrator/useClaudeUpdate';
import { compactTokens, isStale, QuotaBar, since, until, UsageRing } from './usageBars';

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
  const link = `text-[11.5px] font-medium tracking-tight transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-default ${
    isLight ? 'text-black/55 hover:text-black' : 'text-white/55 hover:text-white'
  }`;
  const input = `h-[28px] flex-1 min-w-0 px-2.5 rounded-[8px] text-[12px] outline-none border ${
    isLight ? 'bg-white/70 border-black/10 text-black' : 'bg-white/[0.06] border-white/10 text-white'
  }`;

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
            tone="muted"
            className="text-[11.5px] font-medium tracking-tight disabled:opacity-40 opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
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
            className="text-[11.5px] font-medium tracking-tight disabled:opacity-40"
            title="Use the default from everywhere"
          >
            Reset
          </Button>
        )}
        {updateAvailable ? (
          <Button
            disabled={updatingNow}
            onClick={triggerUpdate}
            variant="solid"
            className="h-[22px] px-2.5 rounded-full text-[11px] font-medium"
            title={latestVer ? `${installedVer} → ${latestVer}` : 'Update CLI'}
          >
            {updatingNow ? 'Updating…' : latestVer ? `Update to ${latestVer}` : 'Update'}
          </Button>
        ) : canManualUpdate && (provider.id === 'antigravity' || updatingNow) ? (
          <Button
            disabled={updatingNow}
            onClick={triggerUpdate}
            tone="muted"
            className="text-[11.5px] font-medium tracking-tight"
            title={`Run ${provider.name} CLI update`}
          >
            {updatingNow ? 'Updating…' : 'Update CLI'}
          </Button>
        ) : null}
        <span className="flex-1" />
        <Switch checked={enabled} onChange={() => void defaultModels.toggle(provider.id, !enabled)} label={`Enable ${provider.name}`} />
      </div>

      {(updateOutput || updateError) && (
        <span className={`px-3.5 pb-2.5 text-[11px] leading-snug ${updateError ? 'text-red-300/90' : sub}`}>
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
            const label = email
              ? row.name.toLowerCase() === email.toLowerCase()
                ? 'Signed in'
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
            return (
              <div key={row.key} className="flex flex-col">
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
                      <TextField autoFocus value={accounts.renameText} onChange={(event) => accounts.setRenameText(event.target.value)} className="h-[28px] flex-1 min-w-0 px-2.5 rounded-[8px] text-[12px]" />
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
                        <div className="flex items-center gap-1.5 min-w-0">
                          <span className={`text-[12.5px] font-medium tracking-tight truncate ${fg}`} title={status?.detail}>
                            {title}
                          </span>
                          {authMode && (
                            <span
                              className={`text-[9.5px] font-medium px-1.5 py-0.5 rounded-full uppercase tracking-wider shrink-0 ${
                                isLight ? 'bg-black/[0.06] text-black/70' : 'bg-white/10 text-white/75'
                              }`}
                            >
                              {authMode === 'api_key' ? 'API Key' : 'Sub'}
                            </span>
                          )}
                          {isDefault ? (
                            <span
                              className={`text-[9.5px] font-semibold px-2 py-0.5 rounded-full tracking-tight shrink-0 ${
                                isLight ? 'bg-black/10 text-black/80' : 'bg-white/15 text-white/90'
                              }`}
                            >
                              Default
                            </span>
                          ) : driverAccounts.length > 1 ? (
                            <Button
                              disabled={accounts.busy}
                              onClick={(e) => {
                                e.stopPropagation();
                                void accounts.setDefaultAccount(provider.id, row.accountId || 'default');
                              }}
                              variant="soft"
                              tone="normal"
                              className="text-[9.5px] font-medium px-2 py-0.5 rounded-full tracking-tight shrink-0 opacity-70 hover:opacity-100"
                              title={inProject ? `Make default for ${scopeName}` : 'Make default everywhere'}
                            >
                              Make default
                            </Button>
                          ) : null}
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
                        <span className={`text-[11px] tracking-tight truncate ${sub}`}>
                          {[label, limit?.resetsAt ? until(limit.resetsAt) : ''].filter(Boolean).join(' · ')}
                        </span>
                      </span>
                      <Button onClick={() => setOpen(isOpen ? null : row.key)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40 flex items-center gap-0.5 shrink-0">
                        Details
                        <ChevronDown size={13} strokeWidth={2} className={`transition-transform duration-200 ${isOpen ? 'rotate-180' : ''}`} />
                      </Button>
                    </>
                  )}
                </div>
                {isOpen && !renaming && (
                  <div className="flex flex-col gap-2.5 pl-[62px] pr-3.5 pb-3">
                    {row.usage?.limits?.map((l) => (
                      <QuotaBar key={`${row.key}-${l.window}`} limit={l} />
                    ))}
                    {row.usage && (row.usage.inputTokens ?? 0) + (row.usage.outputTokens ?? 0) > 0 && (
                      <span className={`flex items-center gap-3 text-[10.5px] tabular-nums ${sub}`}>
                        <span title="Input tokens">↓ {compactTokens(row.usage.inputTokens ?? 0)}</span>
                        <span title="Output tokens">↑ {compactTokens(row.usage.outputTokens ?? 0)}</span>
                        {(row.usage.costUsd ?? 0) > 0 && <span>${row.usage.costUsd.toFixed(2)}</span>}
                        {!!row.usage.limitsFetchedAt && (
                          <span className={isStale(row.usage.limitsFetchedAt) ? 'text-amber-300/70' : ''}>Updated {since(row.usage.limitsFetchedAt)}</span>
                        )}
                      </span>
                    )}
                    {row.usage?.limitsError && <span className={`text-[10.5px] leading-relaxed ${sub}`}>{row.usage.limitsError}</span>}
                    {row.accountId && (
                      <div className="flex items-center gap-3">
                        {confirming ? (
                          <>
                            <Button disabled={accounts.busy} onClick={() => void accounts.remove(provider.id, row.accountId!)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40 !text-red-400">
                              Remove
                            </Button>
                            <Button onClick={() => accounts.setConfirmRemove(null)} tone="muted" className="text-[11.5px] font-medium tracking-tight disabled:opacity-40">
                              Keep
                            </Button>
                          </>
                        ) : (
                          <>
                            {isDefault ? (
                              <span className={`text-[11.5px] font-medium tracking-tight ${sub} flex items-center gap-1 shrink-0`}>
                                ✓ Default account
                              </span>
                            ) : (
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
              className="flex flex-col gap-1.5 flex-1"
              onSubmit={(event) => {
                event.preventDefault();
                void accounts.add(provider.id);
              }}
            >
              <div className="flex items-center gap-2">
                <TextField
                  autoFocus
                  placeholder="Account name, e.g. Personal"
                  value={accounts.name}
                  onChange={(event) => accounts.setName(event.target.value)}
                  className="h-[28px] flex-1 min-w-0 px-2.5 rounded-[8px] text-[12px]"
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
                  <div className={`flex items-center gap-3 text-[11px] ${sub}`}>
                    <label className="flex items-center gap-1 cursor-pointer">
                      <input
                        type="radio"
                        name="antigravityAuthMode"
                        checked={accounts.authMode === 'isolated'}
                        onChange={() => accounts.setAuthMode('isolated')}
                      />
                      <span>Google OAuth (Isolated)</span>
                    </label>
                    <label className="flex items-center gap-1 cursor-pointer">
                      <input
                        type="radio"
                        name="antigravityAuthMode"
                        checked={accounts.authMode === 'api_key'}
                        onChange={() => accounts.setAuthMode('api_key')}
                      />
                      <span>API Key</span>
                    </label>
                  </div>
                  {accounts.authMode === 'api_key' && (
                    <TextField
                      placeholder="GEMINI_API_KEY (AIza...)"
                      type="password"
                      value={accounts.apiKey}
                      onChange={(event) => accounts.setApiKey(event.target.value)}
                      className="h-[28px] flex-1 min-w-0 px-2.5 rounded-[8px] text-[12px]"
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
            <>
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
            </>
          )}
        </div>
      )}
    </div>
  );
};
