import { Button, IconButton, Segmented, Segments, Steps, Switch } from '../../kit';
import { ChevronLeft, MaterialIcon } from '../common/icons';
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { useOrchestratorStore } from './useOrchestratorStore';
import { ScrollArea } from '../common/ScrollArea';
import { AIModel } from './types';
import { providerIcon } from './providerIcons';
import { useTheme } from '../../themes';
import { GetProviderSettings, UpdateProviderSettings } from '../../../wailsjs/go/main/App';
import { domain } from '../../../wailsjs/go/models';
import { hasConfigurableOptions, toModelOptions } from './orchestratorData';

const ROW = 36;
const ROW_GAP = 2;
const MAX_HEIGHT = 184;
const ACCOUNT_HEIGHT = 128;
const SLIDE = { type: 'spring', bounce: 0, duration: 0.36 } as const;
const PAGES = {
  enter: (deep: boolean) => ({ x: deep ? '100%' : '-28%', opacity: 0 }),
  rest: { x: 0, opacity: 1 },
  leave: (deep: boolean) => ({ x: deep ? '-28%' : '100%', opacity: 0 }),
};

export interface ModelPickerProps {
  selectedModelId?: string;
  onSelectModel?: (modelId: string, providerId: string) => void;
}

export const ModelPicker: React.FC<ModelPickerProps> = ({ selectedModelId: givenModelId, onSelectModel }) => {
  const store = useOrchestratorStore();
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const [optionsFor, setOptionsFor] = useState<string | null>(null);
  const [nextAccount, setNextAccount] = useState<string | null>(null);

  useEffect(() => {
    if (store.activeHostId === '' && store.providers.length === 0) void store.loadProviders();
  }, [store.activeHostId, store.providers.length]);

  const visibleProviders = store.providers.filter((entry) => {
    const activeAcc = store.shownAccount(entry.id);
    if (store.getModelsForProvider(entry.id, activeAcc).length > 0) return true;
    if (
      entry.accounts?.some(
        (acc) =>
          (acc.models?.length ?? 0) > 0 ||
          (store.accountModels[`${entry.id}:${acc.id}`]?.length ?? 0) > 0,
      )
    ) {
      return true;
    }
    return store.models.some((m) => m.providerId === entry.id);
  });

  const selectedModelId = givenModelId ?? store.selectedModelId;
  const rawProviderId =
    store.selectedProviderId || store.findModel(selectedModelId)?.providerId || visibleProviders[0]?.id || store.providers[0]?.id || 'antigravity';
  const providerId =
    visibleProviders.length > 0 && !visibleProviders.some((entry) => entry.id === rawProviderId)
      ? visibleProviders[0].id
      : rawProviderId;
  const provider = store.providers.find((entry) => entry.id === providerId);
  const account = store.shownAccount(providerId);
  const models = store.getModelsForProvider(providerId, account);
  const accounts = provider?.accounts?.length ? provider.accounts : [{ id: account || 'default', name: 'Default' }];
  const accountName = (id: string) => accounts.find((entry) => entry.id === id)?.name || id;
  const session = store.focusedSession;
  const sessionAccount = session && session.providerId === providerId ? session.account || 'default' : null;
  const configured = optionsFor ? models.find((model) => model.id === optionsFor) : undefined;
  const page = nextAccount ? 'account' : configured ? 'options' : 'models';

  const [optionsHeight, setOptionsHeight] = useState(96);
  const height =
    page === 'account'
      ? ACCOUNT_HEIGHT
      : page === 'options'
        ? Math.min(MAX_HEIGHT, optionsHeight)
        : Math.min(MAX_HEIGHT, Math.max(1, models.length) * (ROW + ROW_GAP) - ROW_GAP);

  useEffect(() => {
    if (store.activeHostId !== '') return;
    const cached = (store.accountModels[`${providerId}:${account}`]?.length ?? 0) > 0;
    if (providerId && account && !cached) void store.loadAccountModels(providerId, account);
  }, [store.activeHostId, providerId, account]);

  const defaultModelId =
    store.preferredAccountModels[`${providerId}:${account}`] ??
    (account === 'default' ? store.preferredModels[providerId] : '');

  const pickModel = (model: AIModel) => {
    if (onSelectModel) onSelectModel(model.id, model.providerId);
    else store.selectModel(model.id, model.providerId);
  };

  const pickProvider = (id: string) => {
    setOptionsFor(null);
    setNextAccount(null);
    store.selectProvider(id);
  };

  const pickAccount = (id: string) => {
    if (sessionAccount && id !== sessionAccount && id !== account) {
      setNextAccount(id);
      return;
    }
    setNextAccount(null);
    setOptionsFor(null);
    store.selectAccount(providerId, id);
  };

  const toggleDefault = async (model: AIModel) => {
    const nextModelId = defaultModelId === model.id ? '' : model.id;
    const options = nextModelId ? toModelOptions(model, store.getCurrentModelSettings(model.id, providerId)) : {};
    store.setPreferredAccountModel(providerId, account, nextModelId, typeof options.effort === 'string' ? options.effort : '');
    if (account === 'default') store.setPreferredModel(providerId, nextModelId);
    try {
      const current = await GetProviderSettings(providerId);
      const patch: Record<string, unknown> = {
        ...current,
        accountDefaults: {
          ...(current.accountDefaults ?? {}),
          [account]: domain.AccountModelDefault.createFrom({ model: nextModelId, options }),
        },
      };
      if (account === 'default') {
        patch.model = nextModelId;
        patch.options = options;
      }
      await UpdateProviderSettings(providerId, domain.ProviderSettings.createFrom(patch));
    } catch (err) {
      console.warn('Failed to save default model for account:', err);
    }
  };

  return (
    <div className="w-[300px] p-[6px] flex flex-col gap-[6px] font-(family-name:--app-font)" onClick={(event) => event.stopPropagation()}>
      <motion.div className="relative overflow-hidden rounded-[18px]" initial={false} animate={{ height }} transition={SLIDE}>
        <AnimatePresence initial={false} custom={page !== 'models'}>
          <motion.div
            key={page}
            custom={page !== 'models'}
            variants={PAGES}
            initial="enter"
            animate="rest"
            exit="leave"
            transition={SLIDE}
            className="absolute inset-0"
          >
            {page === 'account' && nextAccount ? (
              <AccountPage
                name={accountName(nextAccount)}
                onCancel={() => setNextAccount(null)}
                onConfirm={() => {
                  store.selectAccount(providerId, nextAccount);
                  setNextAccount(null);
                }}
              />
            ) : page === 'options' && configured ? (
              <OptionsPage
                model={configured}
                icon={providerIcon(configured.providerId, isLight) || configured.icon || provider?.icon}
                onHeight={setOptionsHeight}
                onBack={() => setOptionsFor(null)} />
            ) : (
              <ScrollArea key={`${providerId}:${account}`} className={`no-scrollbar h-full ${models.length > 5 ? 'k-fade' : ''}`}>
                {models.length === 0 ? (
                  <div className="h-full flex items-center justify-center text-[12px]" style={{ color: 'rgba(var(--ink), 0.45)' }}>
                    {store.isLoadingProviders ? 'Loading models…' : 'No models available'}
                  </div>
                ) : (
                  <Segments active={selectedModelId || null} axis="y" className="flex flex-col gap-[2px]">
                    {models.map((model) => (
                      <ModelRow
                        key={model.id}
                        model={model}
                        icon={providerIcon(model.providerId, isLight) || model.icon || provider?.icon}
                        selected={model.id === selectedModelId}
                        isDefault={defaultModelId === model.id}
                        effort={store.getCurrentModelSettings(model.id, model.providerId).effort}
                        onPick={() => pickModel(model)}
                        onDefault={() => void toggleDefault(model)}
                        onOptions={() => {
                          if (model.id !== selectedModelId) pickModel(model);
                          setOptionsFor(model.id);
                        }}
                      />
                    ))}
                  </Segments>
                )}
              </ScrollArea>
            )}
          </motion.div>
        </AnimatePresence>
      </motion.div>

      {accounts.length > 1 && (
      <Segmented
        key={`${providerId}:${accounts.length}`}
        label="Account"
        height={26}
        className="self-center max-w-full [&_[data-segment]]:basis-auto! [&_[data-segment]]:px-2.5! [&_[data-segment]]:text-[11px]!"
        value={account || 'default'}
        onChange={pickAccount}
        options={accounts.map((entry) => ({
          value: entry.id,
          title: `Account: ${entry.name}`,
          label: (
            <span className="truncate">
              {entry.name}
              {'authMode' in entry && entry.authMode === 'api_key' ? ' · API' : ''}
            </span>
          ),
        }))}
      />
      )}

      {visibleProviders.length > 0 ? (
        <Segmented
          label="CLI"
          value={providerId}
          onChange={pickProvider}
          options={visibleProviders.map((entry) => {
            const icon = providerIcon(entry.id, isLight) || entry.icon;
            return {
              value: entry.id,
              title: entry.name,
              label: icon ? (
                <img src={icon} alt={entry.name} className="w-[18px] h-[18px] object-contain" draggable={false} />
              ) : (
                <MaterialIcon name="smart_toy" className="text-[18px]" />
              ),
            };
          })}
        />
      ) : (
        <div className="h-[36px] flex items-center justify-center text-[12px]" style={{ color: 'rgba(var(--ink), 0.45)' }}>
          {store.isLoadingProviders ? 'Loading providers…' : 'No models available'}
        </div>
      )}
    </div>
  );
};

interface ModelRowProps {
  model: AIModel;
  icon?: string;
  selected: boolean;
  isDefault: boolean;
  effort?: string;
  onPick: () => void;
  onDefault: () => void;
  onOptions: () => void;
}

const ModelRow: React.FC<ModelRowProps> = ({ model, icon, selected, isDefault, effort, onPick, onDefault, onOptions }) => {
  const configurable = hasConfigurableOptions(model);
  return (
    <div data-segment={model.id} className="group relative h-[36px] shrink-0 rounded-full flex items-center">
      <Button
        onClick={selected && configurable ? onOptions : onPick}
        title={selected && configurable ? 'Thinking and options' : undefined}
        aria-pressed={selected}
        variant={selected ? 'plain' : 'ghost'}
        tone={selected ? 'strong' : 'muted'}
        className="absolute inset-0 rounded-full pl-3 flex items-center gap-2.5 text-left"
      >
        {icon && <img src={icon} alt="" className="w-[17px] h-[17px] object-contain shrink-0" draggable={false} />}
        <span className="min-w-0 flex-1 truncate text-[13px] font-medium tracking-tight" style={{ paddingRight: selected && configurable ? 112 : 38 }}>
          {model.name}
        </span>
      </Button>
      <div className="relative ml-auto pr-[5px] flex items-center gap-0.5 pointer-events-none">
        {selected && configurable && (
          <span className="flex items-center gap-0.5 text-[12px] tracking-tight" style={{ color: 'rgba(var(--ink), 0.55)' }}>
            {model.effortLevels?.length ? effort || 'Default' : 'Options'}
            <MaterialIcon name="chevron_right" size={14} />
          </span>
        )}
        <IconButton
          title={isDefault ? 'Default model · click to unset' : 'Make default'}
          onClick={onDefault}
          size={26}
          tone={isDefault ? 'normal' : 'faint'}
          className={`pointer-events-auto ${isDefault || selected ? '' : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100'}`}
        >
          <MaterialIcon name={isDefault ? 'star' : 'star_border'} size={14} />
        </IconButton>
      </div>
    </div>
  );
};

const OptionsPage: React.FC<{ model: AIModel; icon?: string; onHeight: (height: number) => void; onBack: () => void }> = ({
  model,
  icon,
  onHeight,
  onBack,
}) => {
  const body = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const node = body.current;
    if (!node) return;
    const measure = () => onHeight(node.offsetHeight);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [onHeight]);
  const store = useOrchestratorStore();
  const settings = store.getCurrentModelSettings(model.id, model.providerId);
  const levels = model.effortLevels ?? [];
  const extras = (model.options ?? []).filter(
    (option) => option.id !== 'effort' && option.type === 'select' && (option.choices?.length ?? 0) > 1,
  );
  return (
    <ScrollArea className="no-scrollbar h-full">
      <div ref={body} className="pb-1">
      <div className="h-[36px] flex items-center gap-1 pr-3">
        <IconButton title="Back to models" onClick={onBack} size={32} autoFocus>
          <ChevronLeft size={16} strokeWidth={2} />
        </IconButton>
        <span className="min-w-0 flex-1 truncate text-[13px] font-medium tracking-tight">{model.name}</span>
        {icon && <img src={icon} alt="" className="w-[17px] h-[17px] object-contain shrink-0" draggable={false} />}
      </div>
      <div className="flex flex-col gap-3 pt-1.5">
        {levels.length > 0 && (
          <Steps
            label="Thinking"
            value={settings.effort ?? ''}
            options={levels}
            onChange={(effort) => store.setModelSettings(model.id, { effort }, model.providerId)}
          />
        )}
        {extras.map((option) => {
          const choices = option.choices ?? [];
          const chosen = settings.options?.[option.id];
          const active =
            choices.find((choice) => choice.id === chosen || choice.label === chosen) ??
            choices.find((choice) => choice.default) ??
            choices[0];
          return (
            <div key={option.id} className="flex items-center justify-between gap-3 pl-3">
              <span className="text-[12px] tracking-tight shrink-0" style={{ color: 'rgba(var(--ink), 0.5)' }}>
                {option.label}
              </span>
              <Segmented
                label={option.label}
                height={32}
                className="min-w-[140px]"
                value={active?.id ?? ''}
                options={choices.map((choice) => ({ value: choice.id, label: <span className="truncate">{choice.label}</span> }))}
                onChange={(id) => store.setModelSettings(model.id, { options: { [option.id]: id } }, model.providerId)}
              />
            </div>
          );
        })}
        {model.supportsThinking && (
          <div className="flex h-[32px] items-center justify-between pl-3 pr-2">
            <span className="text-[12px] tracking-tight" style={{ color: 'rgba(var(--ink), 0.5)' }}>
              Extended thinking
            </span>
            <Switch
              label="Extended thinking"
              checked={settings.mode === 'thinking'}
              onChange={(on) => store.setModelSettings(model.id, { mode: on ? 'thinking' : 'normal' }, model.providerId)}
            />
          </div>
        )}
      </div>
      </div>
    </ScrollArea>
  );
};

const AccountPage: React.FC<{ name: string; onCancel: () => void; onConfirm: () => void }> = ({ name, onCancel, onConfirm }) => (
  <div className="h-full flex flex-col">
    <div className="flex-1 flex flex-col items-center justify-center gap-1 px-5 text-center">
      <span className="text-[14px] font-semibold tracking-tight">Switch to {name}?</span>
      <span className="text-[12px] leading-snug tracking-tight" style={{ color: 'rgba(var(--ink), 0.55)' }}>
        This chat restarts on that account and keeps its conversation.
      </span>
    </div>
    <div className="flex gap-[6px]">
      <Button onClick={onCancel} variant="soft" tone="normal" className="h-[36px] flex-1 rounded-full text-[12.5px] font-medium">
        Cancel
      </Button>
      <Button onClick={onConfirm} variant="solid" className="h-[36px] flex-1 rounded-full text-[12.5px] font-semibold">
        Switch
      </Button>
    </div>
  </div>
);
