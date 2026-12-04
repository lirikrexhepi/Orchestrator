import { AIModel, CLIProvider, ModelSettings, OptionDescriptor } from './types';
import { providerIcon } from './providerIcons';
import { domain } from '../../../wailsjs/go/models';

export const EFFORT_OPTION = 'effort';
export const THINKING_OPTION = 'thinking';

/** Providers and models are discovered at runtime, so there is no static data. */
export const DEFAULT_PROVIDERS: CLIProvider[] = [];
export const DEFAULT_MODELS: AIModel[] = [];

export function toProvider(snapshot: domain.ProviderSnapshot): CLIProvider {
  return {
    id: snapshot.driver,
    name: snapshot.displayName,
    accounts: (snapshot.accounts ?? []).map((account) => ({
      id: account.id,
      name: account.name,
      authMode: account.authMode,
      models: (account.models ?? []).map((m) => toModel(snapshot, m)),
    })),
    icon: providerIcon(snapshot.driver),
    availability: snapshot.availability,
    version: snapshot.version,
    message: snapshot.message,
  };
}

export function formatModelDisplayName(rawName: string): string {
  let name = rawName || '';
  if (name.toLowerCase().startsWith('opencode/')) {
    name = name.slice(9);
  } else if (name.toLowerCase().startsWith('opencode:')) {
    name = name.slice(9);
  }
  return name
    .split('-')
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
}

export function toModel(snapshot: domain.ProviderSnapshot, model: domain.Model): AIModel {
  const options = (model.options ?? []) as OptionDescriptor[];
  const effort = options.find((option) => option.id === EFFORT_OPTION);
  const thinking = options.find((option) => option.id === THINKING_OPTION);
  const defaultChoice = effort?.choices?.find((choice) => choice.default);
  const displayName = model.displayName || formatModelDisplayName(model.id);

  return {
    id: model.id,
    name: displayName || model.displayName || model.id,
    providerId: snapshot.driver,
    icon: providerIcon(snapshot.driver),
    supportsThinking: Boolean(thinking),
    effortLevels: effort?.choices?.map((choice) => choice.label) ?? [],
    defaultEffort: defaultChoice?.label,
    defaultMode: thinking?.default === true ? 'thinking' : 'normal',
    options,
  };
}

export function hasConfigurableOptions(model?: AIModel): boolean {
  if (!model) return false;
  if ((model.effortLevels && model.effortLevels.length > 0) || model.supportsThinking) {
    return true;
  }
  return Boolean(
    model.options?.some(
      (opt) => opt.id !== EFFORT_OPTION && opt.type === 'select' && (opt.choices?.length ?? 0) > 1,
    ),
  );
}

/**
 * Translates the picker's label-based selections back into the backend option
 * ids that become CLI flags. Options the UI does not surface (context window)
 * fall through to their advertised default so behaviour stays predictable.
 */
export function toModelOptions(
  model: AIModel | undefined,
  settings: ModelSettings,
): Record<string, unknown> {
  if (!model?.options?.length) return {};

  const payload: Record<string, unknown> = {};
  for (const option of model.options) {
    if (option.type === 'boolean') {
      const explicitBool = settings.options?.[option.id];
      if (option.id === THINKING_OPTION) {
        payload[option.id] =
          typeof explicitBool === 'boolean' ? explicitBool : settings.mode === 'thinking';
      } else if (typeof explicitBool === 'boolean') {
        payload[option.id] = explicitBool;
      } else if (typeof option.default === 'boolean') {
        payload[option.id] = option.default;
      }
      continue;
    }

    if (option.id === EFFORT_OPTION) {
      const match =
        option.choices?.find((choice) => choice.label === settings.effort || choice.id === settings.effort) ??
        option.choices?.find((choice) => choice.default);
      if (match) payload[option.id] = match.id;
      continue;
    }

    const explicitChoice = settings.options?.[option.id];
    const selected =
      typeof explicitChoice === 'string'
        ? option.choices?.find(
            (choice) => choice.id === explicitChoice || choice.label === explicitChoice,
          )
        : undefined;
    const fallback = selected ?? option.choices?.find((choice) => choice.default) ?? option.choices?.[0];
    if (fallback) payload[option.id] = fallback.id;
  }
  return payload;
}
