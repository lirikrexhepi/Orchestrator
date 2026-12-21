import React, { useCallback, useEffect, useState } from 'react';
import { motion, AnimatePresence } from 'motion/react';
import { ArrowRight, ChevronLeft, RefreshCw } from '../common/icons';
import { ListProviders } from '../../../wailsjs/go/main/App';
import type { domain } from '../../../wailsjs/go/models';
import { BotAvatar } from '../bots/BotAvatar';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';
import orchestratorLogo from '../../assets/logo/app-icons/blue-base.png';
import antigravityLogo from '../../assets/logo/antigravity-icon-logo.png';
import claudeLogo from '../../assets/logo/claude-icon-logo.png';
import opencodeDarkLogo from '../../assets/logo/opencode-icon-logo-dark.png';
import opencodeLightLogo from '../../assets/logo/opencode-icon-logo-light.png';
import codexLogo from '../../assets/logo/codex-icon-logo.svg';

export type OnboardingAction = 'home' | 'bots' | 'apps' | 'providers' | 'remote';

interface OnboardingOverlayProps {
  open: boolean;
  isLight: boolean;
  onComplete: (action?: OnboardingAction) => void;
}

const TOTAL_STEPS = 4;

const KNOWN_PROVIDERS: ReadonlyArray<{ driver: string; label: string }> = [
  { driver: 'antigravity', label: 'Antigravity' },
  { driver: 'claude', label: 'Claude' },
  { driver: 'codex', label: 'Codex' },
  { driver: 'opencode', label: 'OpenCode' },
];

const slideVariants = {
  enter: (dir: number) => ({ x: dir >= 0 ? 32 : -32, opacity: 0 }),
  center: { x: 0, opacity: 1 },
  exit: (dir: number) => ({ x: dir >= 0 ? -32 : 32, opacity: 0 }),
};

function providerLogoSrc(driver: string, isLight: boolean): string {
  switch (driver) {
    case 'antigravity':
      return antigravityLogo;
    case 'claude':
      return claudeLogo;
    case 'codex':
      return codexLogo;
    case 'opencode':
      return isLight ? opencodeLightLogo : opencodeDarkLogo;
    default:
      return orchestratorLogo;
  }
}

export const OnboardingOverlay: React.FC<OnboardingOverlayProps> = ({
  open,
  isLight,
  onComplete,
}) => {
  useSuppressNativeBrowser(open);

  const [step, setStep] = useState(0);
  const [dir, setDir] = useState(1);
  const [providers, setProviders] = useState<domain.ProviderSnapshot[]>([]);
  const [probing, setProbing] = useState(false);

  const loadProviders = useCallback(async (force: boolean) => {
    setProbing(true);
    try {
      const list = await ListProviders(force);
      setProviders(Array.isArray(list) ? list : []);
    } catch {
      setProviders([]);
    } finally {
      setProbing(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setStep(0);
    setDir(1);
    void loadProviders(false);
  }, [open, loadProviders]);

  const goTo = useCallback((next: number) => {
    const clamped = Math.max(0, Math.min(TOTAL_STEPS - 1, next));
    setStep((cur) => {
      if (clamped === cur) return cur;
      setDir(clamped > cur ? 1 : -1);
      return clamped;
    });
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onComplete('home');
        return;
      }
      if (e.key === 'ArrowRight') {
        if (step < TOTAL_STEPS - 1) goTo(step + 1);
      } else if (e.key === 'ArrowLeft') {
        if (step > 0) goTo(step - 1);
      } else if (e.key === 'Enter') {
        const tag = (e.target as HTMLElement | null)?.tagName;
        if (tag === 'BUTTON' || tag === 'INPUT' || tag === 'TEXTAREA') return;
        e.preventDefault();
        if (step < TOTAL_STEPS - 1) goTo(step + 1);
        else onComplete('home');
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [open, step, goTo, onComplete]);

  const fg = isLight ? 'text-black/92' : 'text-white/95';
  const subtle = isLight ? 'text-black/62' : 'text-white/58';
  const muted = isLight ? 'text-black/42' : 'text-white/38';
  const cardBg = isLight ? 'bg-black/[0.035]' : 'bg-white/[0.035]';
  const primaryBtn = isLight
    ? 'bg-black text-white hover:bg-black/85'
    : 'bg-white text-[#0b0b0d] hover:bg-white/90';
  const ghostBtn = isLight
    ? 'text-black/55 hover:text-black'
    : 'text-white/50 hover:text-white';

  const providerCards = KNOWN_PROVIDERS.map((known) => {
    const snap = providers.find((p) => String(p.driver).toLowerCase() === known.driver);
    const availability = snap ? String(snap.availability || '').toLowerCase() : '';
    const isReady = availability === 'ready';
    const isNeedsAuth = availability === 'needs_auth' || availability === 'unauthenticated' || availability === 'auth_required';
    const statusLabel = !snap
      ? probing
        ? 'Checking...'
        : 'Not installed'
      : isReady
        ? 'Connected'
        : isNeedsAuth
          ? 'Needs sign-in'
          : 'Not installed';
    const modelCount = snap?.models?.length || 0;
    const accountCount = snap?.accounts?.length || 0;
    const detail = isReady
      ? [
          modelCount > 0 ? `${modelCount} ${modelCount === 1 ? 'model' : 'models'}` : '',
          accountCount > 1 ? `${accountCount} accounts` : '',
        ]
          .filter(Boolean)
          .join(' · ')
      : '';
    return { ...known, isReady, isNeedsAuth, statusLabel, detail };
  });

  const readyCount = providerCards.filter((p) => p.isReady).length;

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="onboarding-overlay"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.18 } }}
          className={`fixed inset-0 z-[95] flex flex-col items-center justify-between px-8 py-7 select-none font-(family-name:--app-font) ${
            isLight ? 'bg-[#f6f6f8]' : 'bg-[#0b0b0d]'
          }`}
          style={{
            backgroundImage: isLight
              ? 'radial-gradient(circle at 50% 42%, rgba(0,0,0,0.03), transparent 58%)'
              : 'radial-gradient(circle at 50% 42%, rgba(255,255,255,0.045), transparent 58%)',
          }}
        >
          {/* Top bar */}
          <div className="w-full max-w-[760px] flex items-center justify-between">
            <div className="flex items-center gap-4">
              <span className={`text-[12px] tabular-nums tracking-tight ${muted}`}>
                0{step + 1} / 0{TOTAL_STEPS}
              </span>
              <div className="flex items-center gap-1.5">
                {Array.from({ length: TOTAL_STEPS }, (_, idx) => (
                  <button
                    key={idx}
                    type="button"
                    aria-label={`Step ${idx + 1}`}
                    onClick={() => goTo(idx)}
                    className={`h-[4px] rounded-full transition-all duration-200 cursor-pointer ${
                      idx === step
                        ? isLight
                          ? 'w-5 bg-black/80'
                          : 'w-5 bg-white/85'
                        : isLight
                          ? 'w-1.5 bg-black/15 hover:bg-black/30'
                          : 'w-1.5 bg-white/15 hover:bg-white/35'
                    }`}
                  />
                ))}
              </div>
            </div>

            <button
              type="button"
              onClick={() => onComplete('home')}
              className={`text-[12px] transition-colors cursor-pointer ${ghostBtn}`}
            >
              Skip
            </button>
          </div>

          {/* Center content */}
          <div className="w-full max-w-[760px] flex-1 flex items-center justify-center min-h-0">
            <AnimatePresence mode="wait" custom={dir} initial={false}>
              {step === 0 && (
                <motion.div
                  key="step-welcome"
                  custom={dir}
                  variants={slideVariants}
                  initial="enter"
                  animate="center"
                  exit="exit"
                  transition={{ duration: 0.22, ease: [0.23, 1, 0.32, 1] }}
                  className="flex flex-col items-center text-center max-w-[460px]"
                >
                  <div className="relative w-[196px] h-[156px] flex items-center justify-center mb-6">
                    {[
                      { driver: 'antigravity', pos: 'top-1 left-7' },
                      { driver: 'claude', pos: 'top-1 right-7' },
                      { driver: 'codex', pos: 'bottom-1 left-7' },
                      { driver: 'opencode', pos: 'bottom-1 right-7' },
                    ].map((item) => (
                      <div
                        key={item.driver}
                        className={`absolute ${item.pos} w-9 h-9 rounded-[11px] flex items-center justify-center ${
                          isLight ? 'bg-black/[0.04]' : 'bg-white/[0.045]'
                        }`}
                      >
                        <img
                          src={providerLogoSrc(item.driver, isLight)}
                          alt={item.driver}
                          className="w-5 h-5 object-contain grayscale opacity-80"
                          draggable={false}
                        />
                      </div>
                    ))}
                    <div
                      className={`w-[60px] h-[60px] rounded-[16px] flex items-center justify-center ${
                        isLight ? 'bg-black/[0.06]' : 'bg-white/[0.07]'
                      }`}
                    >
                      <img
                        src={orchestratorLogo}
                        alt="Orchestrator"
                        className="w-10 h-10 object-contain grayscale contrast-125 rounded-[9px]"
                        draggable={false}
                      />
                    </div>
                  </div>

                  <div className={`text-[13px] mb-1.5 ${muted}`}>Meet Orchestrator</div>
                  <h1 className={`text-[30px] font-semibold tracking-[-0.025em] leading-[1.15] ${fg}`}>
                    Every agent in one workspace
                  </h1>
                  <p className={`text-[13.5px] leading-relaxed mt-3 max-w-[390px] ${subtle}`}>
                    Run multiple coding agents, browse live, and delegate to always-on bots.
                  </p>
                  <button
                    type="button"
                    onClick={() => goTo(1)}
                    className={`mt-8 h-9 px-5 rounded-[10px] text-[13px] font-medium inline-flex items-center gap-2 transition-colors cursor-pointer ${primaryBtn}`}
                  >
                    <span>Get started</span>
                    <ArrowRight size={14} />
                  </button>
                </motion.div>
              )}

              {step === 1 && (
                <motion.div
                  key="step-agents"
                  custom={dir}
                  variants={slideVariants}
                  initial="enter"
                  animate="center"
                  exit="exit"
                  transition={{ duration: 0.22, ease: [0.23, 1, 0.32, 1] }}
                  className="w-full max-w-[600px] space-y-6"
                >
                  <div className="flex items-end justify-between gap-4">
                    <div>
                      <div className={`text-[12px] mb-1 ${muted}`}>Bring your agents</div>
                      <h2 className={`text-[24px] font-semibold tracking-[-0.02em] ${fg}`}>
                        {readyCount > 0
                          ? `${readyCount} ready on this computer`
                          : 'Connect your first agent'}
                      </h2>
                    </div>
                    <button
                      type="button"
                      disabled={probing}
                      onClick={() => void loadProviders(true)}
                      className={`h-7 px-2.5 rounded-[8px] text-[12px] inline-flex items-center gap-1.5 cursor-pointer transition-colors disabled:opacity-45 ${ghostBtn}`}
                    >
                      <RefreshCw size={12} className={probing ? 'animate-spin' : ''} />
                      <span>Re-detect</span>
                    </button>
                  </div>

                  <div className="grid grid-cols-2 gap-2.5">
                    {providerCards.map((p) => (
                      <div
                        key={p.driver}
                        className={`rounded-[14px] p-4 flex flex-col justify-between gap-4 ${cardBg}`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="flex items-center gap-2.5 min-w-0">
                            <img
                              src={providerLogoSrc(p.driver, isLight)}
                              alt={p.label}
                              className="w-5 h-5 object-contain grayscale opacity-85 shrink-0"
                              draggable={false}
                            />
                            <span className={`text-[13.5px] font-medium truncate ${fg}`}>{p.label}</span>
                          </div>
                          <span
                            className={`w-2 h-2 rounded-full shrink-0 ${
                              p.isReady
                                ? isLight
                                  ? 'bg-black/85'
                                  : 'bg-white/90'
                                : p.isNeedsAuth
                                  ? isLight
                                    ? 'bg-black/40'
                                    : 'bg-white/45'
                                  : isLight
                                    ? 'bg-black/15'
                                    : 'bg-white/15'
                            }`}
                          />
                        </div>

                        <div className="flex items-baseline justify-between gap-2 text-[12px]">
                          <span className={p.isReady ? fg : muted}>{p.statusLabel}</span>
                          {p.detail && <span className={`text-[11px] tabular-nums truncate ${muted}`}>{p.detail}</span>}
                        </div>
                      </div>
                    ))}
                  </div>

                  <div className="flex justify-end">
                    <button
                      type="button"
                      onClick={() => onComplete('providers')}
                      className={`text-[12px] cursor-pointer transition-colors ${ghostBtn}`}
                    >
                      Configure in Settings
                    </button>
                  </div>
                </motion.div>
              )}

              {step === 2 && (
                <motion.div
                  key="step-features"
                  custom={dir}
                  variants={slideVariants}
                  initial="enter"
                  animate="center"
                  exit="exit"
                  transition={{ duration: 0.22, ease: [0.23, 1, 0.32, 1] }}
                  className="w-full max-w-[680px] space-y-6"
                >
                  <div>
                    <div className={`text-[12px] mb-1 ${muted}`}>Built for parallel work</div>
                    <h2 className={`text-[24px] font-semibold tracking-[-0.02em] ${fg}`}>
                      Work side by side
                    </h2>
                  </div>

                  <div className="grid grid-cols-3 gap-3">
                    <div className={`rounded-[14px] p-4 space-y-3 ${cardBg}`}>
                      <div className={`text-[11px] font-mono ${muted}`}>01</div>
                      <div className={`text-[13.5px] font-medium ${fg}`}>Parallel agents</div>
                      <p className={`text-[12px] leading-relaxed ${subtle}`}>
                        Run multiple CLIs at once in isolated git worktrees with quick diff review.
                      </p>
                    </div>

                    <div className={`rounded-[14px] p-4 space-y-3 ${cardBg}`}>
                      <div className={`text-[11px] font-mono ${muted}`}>02</div>
                      <div className={`text-[13.5px] font-medium ${fg}`}>Live browser</div>
                      <p className={`text-[12px] leading-relaxed ${subtle}`}>
                        Embedded browser where agents inspect, act, and read your on-screen marks.
                      </p>
                    </div>

                    <div className={`rounded-[14px] p-4 space-y-3 ${cardBg}`}>
                      <div className="flex items-center gap-1.5">
                        <BotAvatar icon="cat" size={16} monochrome className={fg} />
                        <BotAvatar icon="blob" size={16} monochrome className={subtle} />
                        <BotAvatar icon="ghost" size={16} monochrome className={subtle} />
                        <BotAvatar icon="star" size={16} monochrome className={muted} />
                        <BotAvatar icon="crab" size={16} monochrome className={muted} />
                      </div>
                      <div className={`text-[13.5px] font-medium ${fg}`}>Autonomous bots</div>
                      <p className={`text-[12px] leading-relaxed ${subtle}`}>
                        Always-on teammates that text naturally, run schedules, and collaborate in rooms.
                      </p>
                    </div>
                  </div>
                </motion.div>
              )}

              {step === 3 && (
                <motion.div
                  key="step-ready"
                  custom={dir}
                  variants={slideVariants}
                  initial="enter"
                  animate="center"
                  exit="exit"
                  transition={{ duration: 0.22, ease: [0.23, 1, 0.32, 1] }}
                  className="w-full max-w-[600px] space-y-6"
                >
                  <div>
                    <div className={`text-[12px] mb-1 ${muted}`}>Ready</div>
                    <h2 className={`text-[24px] font-semibold tracking-[-0.02em] ${fg}`}>
                      Connect apps and go mobile
                    </h2>
                  </div>

                  <div className="grid grid-cols-2 gap-3">
                    <div className={`rounded-[14px] p-4 flex flex-col justify-between gap-5 ${cardBg}`}>
                      <div className="space-y-1.5">
                        <div className={`text-[13.5px] font-medium ${fg}`}>Connect apps</div>
                        <p className={`text-[12px] leading-relaxed ${subtle}`}>
                          Link GitHub, Linear, Notion, Slack, Figma, and custom servers in one click.
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => onComplete('apps')}
                        className={`text-[12px] font-medium inline-flex items-center gap-1 cursor-pointer transition-opacity hover:opacity-80 self-start ${fg}`}
                      >
                        <span>Open Connect apps</span>
                        <ArrowRight size={12} />
                      </button>
                    </div>

                    <div className={`rounded-[14px] p-4 flex flex-col justify-between gap-5 ${cardBg}`}>
                      <div className="space-y-1.5">
                        <div className={`text-[13.5px] font-medium ${fg}`}>Phone access</div>
                        <p className={`text-[12px] leading-relaxed ${subtle}`}>
                          Check progress and approve agent actions from your phone anywhere.
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => onComplete('remote')}
                        className={`text-[12px] font-medium inline-flex items-center gap-1 cursor-pointer transition-opacity hover:opacity-80 self-start ${fg}`}
                      >
                        <span>Open Phone access</span>
                        <ArrowRight size={12} />
                      </button>
                    </div>
                  </div>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          {/* Bottom nav */}
          <div className="w-full max-w-[760px] h-10 flex items-center justify-between">
            {step > 0 ? (
              <button
                type="button"
                onClick={() => goTo(step - 1)}
                className={`h-8 px-2 text-[12.5px] inline-flex items-center gap-1.5 cursor-pointer transition-colors ${ghostBtn}`}
              >
                <ChevronLeft size={14} />
                <span>Back</span>
              </button>
            ) : (
              <span />
            )}

            {step > 0 && step < TOTAL_STEPS - 1 && (
              <button
                type="button"
                onClick={() => goTo(step + 1)}
                className={`h-8 px-4 rounded-[9px] text-[12.5px] font-medium inline-flex items-center gap-1.5 transition-colors cursor-pointer ${primaryBtn}`}
              >
                <span>Continue</span>
                <ArrowRight size={13} />
              </button>
            )}

            {step === TOTAL_STEPS - 1 && (
              <div className="flex items-center gap-3">
                <button
                  type="button"
                  onClick={() => onComplete('bots')}
                  className={`h-8 px-3 text-[12.5px] cursor-pointer transition-colors ${ghostBtn}`}
                >
                  Try Bots
                </button>
                <button
                  type="button"
                  onClick={() => onComplete('home')}
                  className={`h-8 px-4 rounded-[9px] text-[12.5px] font-medium inline-flex items-center gap-1.5 transition-colors cursor-pointer ${primaryBtn}`}
                >
                  <span>Start chatting</span>
                  <ArrowRight size={13} />
                </button>
              </div>
            )}
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
};
