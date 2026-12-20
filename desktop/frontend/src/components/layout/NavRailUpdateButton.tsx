import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { AppUpdateState } from '../sidebar/useAppUpdate';

export interface NavRailUpdateButtonProps {
  appUpdate?: AppUpdateState;
  isLight?: boolean;
  fallbackVersion?: string;
}

export const NavRailUpdateButton: React.FC<NavRailUpdateButtonProps> = ({
  appUpdate,
  isLight = false,
  fallbackVersion,
}) => {
  const [isHovered, setIsHovered] = useState(false);
  const [isPinned, setIsPinned] = useState(false);
  const [cardPos, setCardPos] = useState<{ left: number; bottom: number } | null>(null);
  const cardRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const hoverLeaveTimerRef = useRef<number | null>(null);

  const status = appUpdate?.status;
  const isAvailable = Boolean(status?.available);
  const isInstalling = Boolean(appUpdate?.installing);
  const isQueued = Boolean(appUpdate?.queued);
  const activeWork = appUpdate?.activeWork;
  const progress = appUpdate?.progress;
  const error = appUpdate?.error || (progress?.stage === 'error' ? progress.error : null);
  const version = status?.latestVersion || fallbackVersion || '';
  const releaseBullets = React.useMemo(() => {
    const raw = status?.releaseNotes?.trim();
    if (!raw) return [];
    const lines = raw
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => {
        if (!line) return false;
        if (/^(release|orchestrator)\s+v?\d+\.\d+\.\d+/i.test(line)) return false;
        if (/^v?\d+\.\d+\.\d+(-[0-9a-z.-]+)?$/i.test(line)) return false;
        if (/^#{1,3}\s+what'?s changed/i.test(line)) return false;
        if (/^\*\*full changelog\*\*/i.test(line)) return false;
        return true;
      })
      .map((line) => line.replace(/^[-*•]\s+/, '').trim())
      .filter(Boolean);
    return lines.slice(0, 5);
  }, [status?.releaseNotes]);

  // Close pinned card when clicking outside while not actively installing.
  useEffect(() => {
    if (!isPinned || isInstalling) return;
    const handleOutsideClick = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (
        cardRef.current &&
        !cardRef.current.contains(target) &&
        buttonRef.current &&
        !buttonRef.current.contains(target)
      ) {
        setIsPinned(false);
      }
    };
    window.addEventListener('mousedown', handleOutsideClick);
    return () => window.removeEventListener('mousedown', handleOutsideClick);
  }, [isPinned, isInstalling]);

  // Keep card open while installing so progress remains visible.
  useEffect(() => {
    if (isInstalling) {
      setIsPinned(true);
    }
  }, [isInstalling]);

  const clearHoverTimer = useCallback(() => {
    if (hoverLeaveTimerRef.current !== null) {
      window.clearTimeout(hoverLeaveTimerRef.current);
      hoverLeaveTimerRef.current = null;
    }
  }, []);

  const handleMouseEnter = useCallback(() => {
    clearHoverTimer();
    setIsHovered(true);
  }, [clearHoverTimer]);

  const handleMouseLeave = useCallback(() => {
    clearHoverTimer();
    hoverLeaveTimerRef.current = window.setTimeout(() => {
      setIsHovered(false);
      hoverLeaveTimerRef.current = null;
    }, 150);
  }, [clearHoverTimer]);

  useEffect(() => clearHoverTimer, [clearHoverTimer]);

  const showCard = (isAvailable || isInstalling || isQueued || Boolean(error)) && (isPinned || isHovered);
  const cardWidth = releaseBullets.length > 0 ? 272 : 232;

  const updateCardPosition = useCallback(() => {
    const btn = buttonRef.current;
    if (!btn) return;
    const rect = btn.getBoundingClientRect();
    const EDGE = 12;
    const left = Math.max(EDGE, Math.min(rect.right + 10, window.innerWidth - cardWidth - EDGE));
    const rawBottom = window.innerHeight - rect.bottom;
    const cardHeight = cardRef.current?.offsetHeight ?? 0;
    const maxBottom =
      cardHeight > 0
        ? Math.max(EDGE, window.innerHeight - cardHeight - EDGE)
        : window.innerHeight - EDGE;
    const bottom = Math.max(EDGE, Math.min(rawBottom, maxBottom));
    setCardPos({ left, bottom });
  }, [cardWidth]);

  useLayoutEffect(() => {
    if (!showCard) {
      setCardPos(null);
      return;
    }
    updateCardPosition();
    const raf = window.requestAnimationFrame(updateCardPosition);
    window.addEventListener('resize', updateCardPosition);
    window.addEventListener('scroll', updateCardPosition, true);
    return () => {
      window.cancelAnimationFrame(raf);
      window.removeEventListener('resize', updateCardPosition);
      window.removeEventListener('scroll', updateCardPosition, true);
    };
  }, [showCard, updateCardPosition]);

  if (!isAvailable && !isInstalling && !isQueued && !error) {
    return null;
  }

  const percent = Math.min(100, Math.max(0, progress?.percent ?? (isInstalling ? 10 : 0)));
  const stage = progress?.stage || (isInstalling ? 'downloading' : 'idle');

  let stageLabel = 'Downloading update...';
  if (stage === 'verifying') stageLabel = 'Verifying integrity...';
  if (stage === 'installing') stageLabel = 'Installing & relaunching...';
  if (stage === 'error' || error) stageLabel = 'Update failed';

  const handleButtonClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (isInstalling || isQueued) {
      setIsPinned((prev) => !prev);
      return;
    }
    if (appUpdate?.installOrConfirm) {
      setIsPinned(true);
      void appUpdate.installOrConfirm();
    }
  };

  const handleInstallClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (appUpdate?.installOrConfirm && !isInstalling) {
      setIsPinned(true);
      void appUpdate.installOrConfirm();
    }
  };

  // Circular ring constants for 20x20 SVG (r = 8)
  const radius = 8;
  const circumference = 2 * Math.PI * radius;
  const strokeDashoffset = circumference * (1 - percent / 100);

  return (
    <div
      className="relative flex items-center justify-center"
      onMouseEnter={handleMouseEnter}
      onMouseLeave={handleMouseLeave}
    >
      {/* 34x34 Nav Rail Action Button */}
      <button
        ref={buttonRef}
        type="button"
        onClick={handleButtonClick}
        aria-label={version ? `Update to v${version}` : 'Update available'}
        className={`w-[34px] h-[34px] rounded-[10px] flex items-center justify-center transition-all duration-150 relative cursor-pointer active:scale-90 ${
          isLight
            ? 'text-black/85 hover:text-black hover:bg-black/[0.05]'
            : 'text-white/90 hover:text-white hover:bg-white/[0.06]'
        }`}
      >
        {isInstalling ? (
          <div className="relative w-5 h-5 flex items-center justify-center">
            {/* Circular Progress Ring */}
            <svg className="w-5 h-5 -rotate-90" viewBox="0 0 20 20">
              <circle
                cx="10"
                cy="10"
                r={radius}
                className={isLight ? 'stroke-black/10' : 'stroke-white/15'}
                strokeWidth="2"
                fill="none"
              />
              <circle
                cx="10"
                cy="10"
                r={radius}
                className={`transition-all duration-200 ${isLight ? 'stroke-black' : 'stroke-white'}`}
                strokeWidth="2"
                strokeDasharray={circumference}
                strokeDashoffset={strokeDashoffset}
                strokeLinecap="round"
                fill="none"
              />
            </svg>
            <span className="absolute inset-0 flex items-center justify-center text-[7.5px] font-mono font-bold leading-none tabular-nums select-none">
              {stage === 'installing' || stage === 'verifying' ? '•••' : `${Math.round(percent)}`}
            </span>
          </div>
        ) : (
          <>
            {/* Modern Download / Update Icon */}
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="transition-transform duration-150 group-hover:translate-y-0.5"
            >
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
              <polyline points="7 10 12 15 17 10" />
              <line x1="12" y1="15" x2="12" y2="3" />
            </svg>
            {/* Status Dot */}
            <span
              className={`absolute top-0.5 right-0.5 w-2 h-2 rounded-full ring-2 ${
                isLight ? 'bg-black ring-[#e6e6eb]' : 'bg-white ring-[#141414]'
              }${isQueued ? ' animate-pulse' : ''}`}
            />
          </>
        )}
      </button>

      {/* Modern Floating Update Progress Card (portaled above overflow-clipped NavRail) */}
      {showCard &&
        cardPos &&
        createPortal(
          <div
            ref={cardRef}
            role="dialog"
            aria-label="Application Update"
            onMouseEnter={handleMouseEnter}
            onMouseLeave={handleMouseLeave}
            style={{ left: cardPos.left, bottom: cardPos.bottom }}
            className={`fixed z-[95] max-h-[calc(100vh-24px)] overflow-y-auto ${
              releaseBullets.length > 0 ? 'w-[272px]' : 'w-[232px]'
            } rounded-xl p-3 shadow-2xl backdrop-blur-xl border select-none transition-all duration-150 ${
              isLight
                ? 'bg-white/95 border-black/10 text-black shadow-black/15'
                : 'bg-[#18181b]/95 border-white/10 text-white shadow-black/60'
            }`}
          >
            {/* Card Header */}
            <div
              className={`flex items-center justify-between gap-2 pb-2 border-b ${
                isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'
              }`}
            >
            <div className="flex items-center gap-1.5 min-w-0">
              <span
                className={`flex items-center justify-center shrink-0 ${
                  isLight ? 'text-black/80' : 'text-white/85'
                }`}
              >
                <svg
                  width="13"
                  height="13"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                  <polyline points="7 10 12 15 17 10" />
                  <line x1="12" y1="15" x2="12" y2="3" />
                </svg>
              </span>
              <span className="text-[12px] font-semibold tracking-tight truncate">
                {isInstalling ? 'Updating App' : isQueued ? 'Update Queued' : 'Update Ready'}
              </span>
            </div>
            {version && (
              <span
                className={`text-[10px] font-mono px-1.5 py-0.5 rounded shrink-0 ${
                  isLight ? 'bg-black/[0.06] text-black/70' : 'bg-white/10 text-white/70'
                }`}
              >
                v{version}
              </span>
            )}
          </div>

          {/* Card Body */}
          <div className="pt-2">
            {error ? (
              <div className="space-y-2">
                <div
                  className={`rounded-md px-2.5 py-2 text-[11px] font-medium leading-tight ${
                    isLight ? 'bg-black/[0.06] text-black/80' : 'bg-white/[0.06] text-white/85'
                  }`}
                >
                  {error}
                </div>
                <button
                  type="button"
                  onClick={handleInstallClick}
                  className={`w-full py-1 px-2.5 rounded-md text-[11px] font-medium transition-colors cursor-pointer ${
                    isLight
                      ? 'bg-black text-white hover:bg-black/85'
                      : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                  }`}
                >
                  Retry Update
                </button>
              </div>
            ) : isInstalling ? (
              <div className="space-y-2">
                <div className="flex items-center justify-between text-[11px]">
                  <span
                    className={`font-medium ${isLight ? 'text-black/60' : 'text-white/60'}`}
                  >
                    {stageLabel}
                  </span>
                  <span
                    className={`font-mono font-semibold tabular-nums ${
                      isLight ? 'text-black' : 'text-white'
                    }`}
                  >
                    {Math.round(percent)}%
                  </span>
                </div>

                {/* Progress Bar */}
                <div
                  className={`w-full h-1.5 rounded-full overflow-hidden ${
                    isLight ? 'bg-black/10' : 'bg-white/10'
                  }`}
                >
                  <div
                    className={`h-full rounded-full transition-all duration-200 ${
                      isLight ? 'bg-black' : 'bg-white'
                    }`}
                    style={{ width: `${percent}%` }}
                  />
                </div>

                <div
                  className={`text-[10px] leading-tight ${
                    isLight ? 'text-black/40' : 'text-white/40'
                  }`}
                >
                  Orchestrator will relaunch automatically when done.
                </div>
              </div>
            ) : isQueued ? (
              <div className="space-y-2.5">
                <div className={`text-[11px] leading-snug ${isLight ? 'text-black/70' : 'text-white/70'}`}>
                  {activeWork?.summary
                    ? `Waiting for ${activeWork.summary} to finish…`
                    : 'Finishing up, installing shortly…'}
                </div>
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      void appUpdate?.cancelQueued();
                    }}
                    className={`py-1 px-2 rounded-md text-[11px] font-medium cursor-pointer transition-colors ${
                      isLight
                        ? 'bg-black/[0.08] hover:bg-black/[0.14] text-black/90'
                        : 'bg-white/[0.1] hover:bg-white/[0.16] text-white/90'
                    }`}
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      void appUpdate?.install();
                    }}
                    className={`py-1 px-2 rounded-md text-[11px] cursor-pointer transition-colors ${
                      isLight
                        ? 'text-black/55 hover:text-black hover:bg-black/[0.05]'
                        : 'text-white/55 hover:text-white hover:bg-white/[0.06]'
                    }`}
                  >
                    Update now
                  </button>
                </div>
              </div>
            ) : (
              <div className="space-y-2.5">
                {releaseBullets.length > 0 ? (
                  <ul className="space-y-1.5 max-h-[220px] overflow-y-auto pr-0.5">
                    {releaseBullets.map((item, idx) => (
                      <li
                        key={idx}
                        className={`flex items-start gap-2 text-[11px] leading-snug ${
                          isLight ? 'text-black/70' : 'text-white/70'
                        }`}
                      >
                        <span
                          className={`mt-[5px] w-1 h-1 rounded-full shrink-0 ${
                            isLight ? 'bg-black/35' : 'bg-white/35'
                          }`}
                        />
                        <span className="min-w-0 break-words">{item}</span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <div
                    className={`text-[11px] leading-snug ${
                      isLight ? 'text-black/60' : 'text-white/60'
                    }`}
                  >
                    A new release is available with performance and feature improvements.
                  </div>
                )}

                <button
                  type="button"
                  onClick={handleInstallClick}
                  className={`w-full py-1 px-2.5 rounded-md text-[11.5px] font-medium flex items-center justify-center gap-1.5 transition-all active:scale-[0.98] cursor-pointer ${
                    isLight
                      ? 'bg-black text-white hover:bg-black/85'
                      : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                  }`}
                >
                  <svg
                    width="12"
                    height="12"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2.2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                    <polyline points="7 10 12 15 17 10" />
                    <line x1="12" y1="15" x2="12" y2="3" />
                  </svg>
                  <span>Install &amp; Relaunch</span>
                </button>
              </div>
            )}
          </div>
        </div>,
        document.body,
      )}
    </div>
  );
};

export default NavRailUpdateButton;
