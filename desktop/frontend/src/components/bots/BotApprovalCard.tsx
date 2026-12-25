import { Button, TextField } from '../../kit';
import React, { useRef, useState } from 'react';
import { Check, ShieldCheck, X } from '../common/icons';
import type { ParkedInputModel } from './types';
import { readableCommand } from './stepWords';

const OPTION_LETTERS = ['A', 'B', 'C', 'D', 'E'];

interface BotApprovalCardProps {
  isLight: boolean;
  botName: string;
  input: ParkedInputModel;
  onRespond: (runId: string, requestId: string, decision: string, answers: string[]) => void;
  onAlwaysAllowRule?: (runId: string, requestId: string) => Promise<void> | void;
}

export const BotApprovalCard: React.FC<BotApprovalCardProps> = ({
  isLight,
  botName,
  input,
  onRespond,
  onAlwaysAllowRule,
}) => {
  const [busy, setBusy] = useState(false);
  const [customText, setCustomText] = useState('');
  const [activeIdx, setActiveIdx] = useState(-1);
  const [cmdExpanded, setCmdExpanded] = useState(false);
  const cardRef = useRef<HTMLDivElement>(null);
  const customInputRef = useRef<HTMLInputElement>(null);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const surface = isLight ? 'bg-black/[0.04]' : 'bg-white/[0.04]';
  const codeBg = isLight ? 'bg-black/[0.05] text-black/85' : 'bg-[#101012] text-white/85';
  const activeBg = isLight ? 'bg-black/[0.07]' : 'bg-white/[0.08]';
  const hoverBg = isLight ? 'hover:bg-black/[0.06]' : 'hover:bg-white/[0.07]';

  const commandText = input.command ? readableCommand(input.command) : '';
  const commandLines = commandText ? commandText.split('\n') : [];
  const isLongCommand = commandLines.length > 3 || commandText.length > 180;
  const displayedCommand =
    isLongCommand && !cmdExpanded
      ? (() => {
          const clippedLines = commandLines.slice(0, 3).join('\n');
          if (clippedLines.length > 180) {
            return `${clippedLines.slice(0, 180).trimEnd()}…`;
          }
          return `${clippedLines}…`;
        })()
      : commandText;

  const handleRule = async () => {
    if (!onAlwaysAllowRule || busy) return;
    setBusy(true);
    try {
      await onAlwaysAllowRule(input.runId, input.requestId);
    } finally {
      setBusy(false);
    }
  };

  if (input.kind === 'question') {
    const opts = input.options && input.options.length > 0 ? input.options : ['Yes', 'No'];
    const totalRows = opts.length + 1;

    const submitCustom = () => {
      if (busy || !customText.trim()) return;
      onRespond(input.runId, input.requestId, 'allow', [customText.trim()]);
    };

    const handleCardKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
      const target = e.target as HTMLElement;
      const inCustomInput = target === customInputRef.current;

      if (e.key === 'ArrowDown') {
        e.preventDefault();
        const next = activeIdx < 0 ? 0 : (activeIdx + 1) % totalRows;
        setActiveIdx(next);
        if (next === opts.length) {
          customInputRef.current?.focus();
        } else if (inCustomInput) {
          cardRef.current?.focus();
        }
        return;
      }

      if (e.key === 'ArrowUp') {
        e.preventDefault();
        const next = activeIdx <= 0 ? totalRows - 1 : activeIdx - 1;
        setActiveIdx(next);
        if (next === opts.length) {
          customInputRef.current?.focus();
        } else if (inCustomInput) {
          cardRef.current?.focus();
        }
        return;
      }

      if (e.key === 'Escape') {
        e.preventDefault();
        setActiveIdx(-1);
        target.blur();
        return;
      }

      if (e.key === 'Enter' && !inCustomInput && activeIdx >= 0 && activeIdx < opts.length && !busy) {
        e.preventDefault();
        onRespond(input.runId, input.requestId, 'allow', [opts[activeIdx]]);
      }
    };

    return (
      <div
        ref={cardRef}
        tabIndex={0}
        onKeyDown={handleCardKeyDown}
        className={`p-3.5 rounded-[12px] space-y-2.5 outline-none ${surface}`}
      >
        <div>
          <div className={`text-[11px] ${muted}`}>{botName} asks</div>
          <div className={`text-[13px] font-medium mt-0.5 ${fg}`}>{input.title}</div>
          {input.detail && (
            <div className={`text-[12px] mt-1 break-words ${muted}`}>{input.detail}</div>
          )}
        </div>
        <div className="space-y-1">
          {opts.map((opt, idx) => (
            <Button
              key={opt}
              disabled={busy}
              onMouseEnter={() => setActiveIdx(idx)}
              onClick={() => onRespond(input.runId, input.requestId, 'allow', [opt])}
              variant="ghost"
              selected={activeIdx === idx}
              className="w-full px-2.5 py-1.5 rounded-[8px] flex items-center gap-2.5 text-left text-[12px] disabled:opacity-40"
            >
              <span
                className={`w-[18px] h-[18px] rounded-[5px] flex items-center justify-center text-[10.5px] font-medium shrink-0 ${
                  isLight ? 'bg-black/[0.08] text-black/75' : 'bg-white/[0.09] text-white/80'
                }`}
              >
                {OPTION_LETTERS[idx] || idx + 1}
              </span>
              <span className={fg}>{opt}</span>
            </Button>
          ))}
          <div
            onMouseEnter={() => setActiveIdx(opts.length)}
            onClick={() => customInputRef.current?.focus()}
            className={`w-full px-2.5 py-1.5 rounded-[8px] flex items-center gap-2.5 text-[12px] transition-colors cursor-text ${
              activeIdx === opts.length ? activeBg : hoverBg
            }`}
          >
            <span
              className={`w-[18px] h-[18px] rounded-[5px] flex items-center justify-center text-[10.5px] font-medium shrink-0 ${
                isLight ? 'bg-black/[0.08] text-black/75' : 'bg-white/[0.09] text-white/80'
              }`}
            >
              {OPTION_LETTERS[opts.length] || opts.length + 1}
            </span>
            <TextField
              ref={customInputRef}
              type="text"
              disabled={busy}
              value={customText}
              onFocus={() => setActiveIdx(opts.length)}
              onChange={(e) => setCustomText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  e.stopPropagation();
                  submitCustom();
                }
              }}
              placeholder="Something else…"
              variant="plain" className="flex-1 min-w-0 text-[12px] disabled:opacity-40"
            />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className={`p-3.5 rounded-[12px] space-y-2.5 ${surface}`}>
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className={`text-[11px] ${muted}`}>
            {commandText ? `${botName} wants to run` : `${botName} needs approval`}
            {input.toolName && !commandText ? ` · ${input.toolName}` : ''}
          </div>
          {!commandText && <div className={`text-[13px] font-medium mt-0.5 ${fg}`}>{input.title}</div>}
        </div>
      </div>

      {commandText ? (
        <div className="space-y-1">
          <pre
            title={input.command}
            className={`px-3 py-2 rounded-[8px] text-[11.5px] font-mono overflow-x-auto whitespace-pre-wrap break-all ${codeBg}`}
          >
            <code>{displayedCommand}</code>
          </pre>
          {isLongCommand && (
            <Button
              onClick={() => setCmdExpanded((prev) => !prev)}
              tone="faint"
              className="text-[11px] font-medium"
            >
              {cmdExpanded ? 'Less' : 'More'}
            </Button>
          )}
        </div>
      ) : (
        input.detail && (
          <div className={`px-3 py-2 rounded-[8px] text-[11.5px] font-mono break-all ${codeBg}`}>
            {input.detail}
          </div>
        )
      )}

      <div className="flex flex-wrap items-center gap-2 pt-0.5">
        <Button
          disabled={busy}
          onClick={() => onRespond(input.runId, input.requestId, 'allow', [])}
          variant="solid"
          className="h-[26px] px-3 rounded-[7px] text-[11.5px] font-medium inline-flex items-center gap-1 disabled:opacity-40"
        >
          <Check size={12} />
          <span>Approve</span>
        </Button>

        <Button
          disabled={busy}
          onClick={() => onRespond(input.runId, input.requestId, 'deny', [])}
          variant="ghost"
          tone="muted"
          className="h-[26px] px-2.5 rounded-[7px] text-[11.5px] inline-flex items-center gap-1 disabled:opacity-40"
        >
          <X size={12} />
          <span>Deny</span>
        </Button>

        {input.ruleEligible && input.command && onAlwaysAllowRule && (
          <Button
            disabled={busy}
            onClick={() => void handleRule()}
            title="Save this exact command as an approval rule for this bot"
            variant="soft"
            tone="normal"
            className="h-[26px] px-2.5 rounded-[7px] text-[11.5px] inline-flex items-center gap-1.5 disabled:opacity-40"
          >
            <ShieldCheck size={12} />
            <span>Always allow for {botName}</span>
          </Button>
        )}
      </div>
    </div>
  );
};
