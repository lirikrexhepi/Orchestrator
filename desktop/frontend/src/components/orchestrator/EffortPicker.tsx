import { Button } from '../../kit';
import React from 'react';
import { motion } from 'motion/react';
import { useOrchestratorStore } from './useOrchestratorStore';
import { LiquidGlass } from '../../liquid-glass';
import { ThinkingEffort, ThinkingMode } from './types';
import { useTheme } from '../../themes';
import { hasConfigurableOptions } from './orchestratorData';

export interface EffortPickerProps {
  configuringModelId?: string;
  onSelectEffort?: (effort: ThinkingEffort) => void;
  onSelectMode?: (mode: ThinkingMode) => void;
  isFloatingPopup?: boolean;
}

export const EffortPicker: React.FC<EffortPickerProps> = ({
  configuringModelId: propModelId,
  onSelectEffort: propOnSelectEffort,
  onSelectMode: propOnSelectMode,
}) => {
  const store = useOrchestratorStore();
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';

  const model = propModelId
    ? store.findModel(propModelId) || store.getConfiguringModel()
    : store.getConfiguringModel();

  if (!model || !hasConfigurableOptions(model)) return null;

  const provider = store.providers.find((p) => p.id === model.providerId);
  const iconSrc = model.icon || provider?.icon;
  const settings = store.getCurrentModelSettings(model.id, model.providerId);
  const effortLevels = model.effortLevels ?? [];
  const supportsThinking = model.supportsThinking === true;
  const extraSelectOptions = (model.options ?? []).filter(
    (opt) => opt.id !== 'effort' && opt.type === 'select' && (opt.choices?.length ?? 0) > 1,
  );

  const handleSelectEffort = (effort: ThinkingEffort) => {
    if (propOnSelectEffort) {
      propOnSelectEffort(effort);
    } else {
      store.setModelSettings(model.id, { effort }, model.providerId);
    }
  };

  const handleSelectMode = (mode: ThinkingMode) => {
    if (propOnSelectMode) {
      propOnSelectMode(mode);
    } else {
      store.setModelSettings(model.id, { mode }, model.providerId);
    }
  };

  const handleSelectExtraOption = (optId: string, choiceId: string) => {
    store.setModelSettings(model.id, { options: { [optId]: choiceId } }, model.providerId);
  };

  return (
    <LiquidGlass
      variant="panel"
      surface="squircle"
      radius={18}
      bezelWidth={16}
      glassThickness={28}
      refractionScale={0.5}
      blur={0.5}
      specularOpacity={isLight ? 0.3 : 0.06}
      specularSaturation={6}
      lightAngle={-45}
      tint="var(--theme-input-bg, rgba(10, 10, 10, 0.96))"
      shadow={isLight ? 'subtle' : 'apple'}
      border="1px solid var(--theme-input-border, rgba(255, 255, 255, 0.08))"
      className={`w-[230px] p-3 shadow-2xl ${isLight ? 'text-black' : 'text-white'}`}
      frost={24}
      frostSaturation={isLight ? 110 : 130}
      style={{
        boxShadow: isLight
          ? '0 20px 48px -6px rgba(0, 0, 0, 0.15), 0 6px 18px rgba(0, 0, 0, 0.08), inset 0 1px 0 rgba(255, 255, 255, 0.9)'
          : '0 24px 50px -6px rgba(0, 0, 0, 0.82), 0 8px 24px rgba(0, 0, 0, 0.55), inset 0 1px 0 rgba(255, 255, 255, 0.09)',
      }}
    >
      {/* Header with Model Logo & Name (14px) */}
      <div className="flex items-center gap-2.5 px-0.5 pb-1">
        {iconSrc && (
          <img
            src={iconSrc}
            alt=""
            className="w-[18px] h-[18px] object-contain shrink-0"
            draggable={false}
          />
        )}
        <span
          className={`text-[13px] font-medium font-(family-name:--app-font) tracking-tight truncate ${
            isLight ? 'text-black' : 'text-white'
          }`}
        >
          {model.name}
        </span>
      </div>

      {/* Extra model select options (e.g. Orchestrator Planner: Neon / Carbon / Argon) */}
      {extraSelectOptions.map((opt) => {
        const chosenId = settings.options?.[opt.id];
        const activeChoice =
          (typeof chosenId === 'string'
            ? opt.choices?.find((c) => c.id === chosenId || c.label === chosenId)?.id
            : undefined) ??
          opt.choices?.find((c) => c.default)?.id ??
          opt.choices?.[0]?.id;

        return (
          <div
            key={opt.id}
            className={`mt-2 pt-2 border-t px-0.5 ${isLight ? 'border-black/[0.08]' : 'border-white/[0.08]'}`}
          >
            <div
              className={`text-[10px] font-medium uppercase tracking-wider mb-1.5 ${
                isLight ? 'text-black/40' : 'text-white/40'
              }`}
            >
              {opt.label}
            </div>
            <div className="flex flex-wrap items-center gap-x-3.5 gap-y-1">
              {(opt.choices ?? []).map((choice) => {
                const isSelected = activeChoice === choice.id;
                return (
                  <Button
                    key={choice.id}
                    onClick={(e) => {
                      e.stopPropagation();
                      handleSelectExtraOption(opt.id, choice.id);
                    }}
                    tone="faint"
                    selected={isSelected}
                    className={`text-[12px] font-(family-name:--app-font) tracking-tight ${isSelected ? 'font-medium' : ''}`}
                  >
                    {choice.label}
                  </Button>
                );
              })}
            </div>
          </div>
        );
      })}

      {/* Effort Level 2x2 Grid with Physical Sliding Glass Indicator */}
      {effortLevels.length > 0 && (
        <div className="relative grid grid-cols-2 gap-1.5 my-2.5">
          {effortLevels.map((lvl) => {
            const isSelected = settings.effort === lvl;

            return (
              <Button
                key={lvl}
                onClick={(e) => {
                  e.stopPropagation();
                  handleSelectEffort(lvl);
                }}
                variant="ghost"
                tone="faint"
                selected={isSelected}
                className={`relative z-10 h-[30px] rounded-[8px] text-[12px] font-(family-name:--app-font) flex items-center justify-center ${isSelected ? 'font-medium' : ''}`}
              >
                {isSelected && (
                  <motion.div
                    layoutId="effort-level-highlight"
                    className={`absolute inset-0 rounded-[8px] pointer-events-none ${
                      isLight ? 'bg-black/[0.08]' : 'bg-white/[0.08]'
                    }`}
                    transition={{
                      type: 'spring',
                      stiffness: 440,
                      damping: 30,
                      mass: 0.8,
                    }}
                  />
                )}
                <span className="relative z-10">{lvl}</span>
              </Button>
            );
          })}
        </div>
      )}

      {/* Thinking Mode Segmented Control with Physical Sliding Glass Indicator */}
      {supportsThinking && (
        <>
          <div className={`h-[1px] my-2 mx-0.5 ${isLight ? 'bg-black/[0.08]' : 'bg-white/[0.08]'}`} />
          <div className="h-[30px] relative flex items-center gap-1">
            <Button
              onClick={(e) => {
                e.stopPropagation();
                handleSelectMode('normal');
              }}
              tone="faint"
              selected={settings.mode === 'normal'}
              className={`relative z-10 flex-1 h-full rounded-[7px] text-[12px] font-(family-name:--app-font) flex items-center justify-center ${settings.mode === 'normal' ? 'font-medium' : 'font-normal'}`}
            >
              {settings.mode === 'normal' && (
                <motion.div
                  layoutId="thinking-mode-highlight"
                  className={`absolute inset-0 rounded-[7px] pointer-events-none ${
                    isLight ? 'bg-black/[0.08]' : 'bg-white/[0.08]'
                  }`}
                  transition={{
                    type: 'spring',
                    stiffness: 440,
                    damping: 30,
                    mass: 0.8,
                  }}
                />
              )}
              <span className="relative z-10">Normal</span>
            </Button>
            <Button
              onClick={(e) => {
                e.stopPropagation();
                handleSelectMode('thinking');
              }}
              tone="faint"
              selected={settings.mode === 'thinking'}
              className={`relative z-10 flex-1 h-full rounded-[7px] text-[12px] font-(family-name:--app-font) flex items-center justify-center ${settings.mode === 'thinking' ? 'font-medium' : 'font-normal'}`}
            >
              {settings.mode === 'thinking' && (
                <motion.div
                  layoutId="thinking-mode-highlight"
                  className={`absolute inset-0 rounded-[7px] pointer-events-none ${
                    isLight ? 'bg-black/[0.08]' : 'bg-white/[0.08]'
                  }`}
                  transition={{
                    type: 'spring',
                    stiffness: 440,
                    damping: 30,
                    mass: 0.8,
                  }}
                />
              )}
              <span className="relative z-10">Thinking</span>
            </Button>
          </div>
        </>
      )}
    </LiquidGlass>
  );
};
