import React, { useState } from 'react';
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

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const surface = isLight ? 'bg-black/[0.04]' : 'bg-white/[0.04]';
  const codeBg = isLight ? 'bg-black/[0.05] text-black/85' : 'bg-[#101012] text-white/85';

  const commandText = input.command ? readableCommand(input.command) : '';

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
    return (
      <div className={`p-3.5 rounded-[12px] space-y-2.5 ${surface}`}>
        <div>
          <div className={`text-[11px] ${muted}`}>{botName} asks</div>
          <div className={`text-[13px] font-medium mt-0.5 ${fg}`}>{input.title}</div>
          {input.detail && (
            <div className={`text-[12px] mt-1 break-words ${muted}`}>{input.detail}</div>
          )}
        </div>
        <div className="space-y-1">
          {opts.map((opt, idx) => (
            <button
              key={opt}
              type="button"
              disabled={busy}
              onClick={() => onRespond(input.runId, input.requestId, 'allow', [opt])}
              className={`w-full px-2.5 py-1.5 rounded-[8px] flex items-center gap-2.5 text-left text-[12px] transition-colors cursor-pointer disabled:opacity-40 ${
                isLight ? 'hover:bg-black/[0.06]' : 'hover:bg-white/[0.07]'
              }`}
            >
              <span
                className={`w-[18px] h-[18px] rounded-[5px] flex items-center justify-center text-[10.5px] font-medium shrink-0 ${
                  isLight ? 'bg-black/[0.08] text-black/75' : 'bg-white/[0.09] text-white/80'
                }`}
              >
                {OPTION_LETTERS[idx] || idx + 1}
              </span>
              <span className={fg}>{opt}</span>
            </button>
          ))}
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
        <pre
          title={input.command}
          className={`px-3 py-2 rounded-[8px] text-[11.5px] font-mono overflow-x-auto whitespace-pre-wrap break-all ${codeBg}`}
        >
          <code>{commandText}</code>
        </pre>
      ) : (
        input.detail && (
          <div className={`px-3 py-2 rounded-[8px] text-[11.5px] font-mono break-all ${codeBg}`}>
            {input.detail}
          </div>
        )
      )}

      <div className="flex flex-wrap items-center gap-2 pt-0.5">
        <button
          type="button"
          disabled={busy}
          onClick={() => onRespond(input.runId, input.requestId, 'allow', [])}
          className={`h-[26px] px-3 rounded-[7px] text-[11.5px] font-medium inline-flex items-center gap-1 cursor-pointer disabled:opacity-40 transition-colors ${
            isLight ? 'bg-black text-white hover:bg-black/85' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
          }`}
        >
          <Check size={12} />
          <span>Approve</span>
        </button>

        <button
          type="button"
          disabled={busy}
          onClick={() => onRespond(input.runId, input.requestId, 'deny', [])}
          className={`h-[26px] px-2.5 rounded-[7px] text-[11.5px] inline-flex items-center gap-1 cursor-pointer disabled:opacity-40 transition-colors ${
            isLight ? 'text-black/60 hover:text-black hover:bg-black/[0.06]' : 'text-white/55 hover:text-white hover:bg-white/[0.06]'
          }`}
        >
          <X size={12} />
          <span>Deny</span>
        </button>

        {input.ruleEligible && input.command && onAlwaysAllowRule && (
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleRule()}
            title="Save this exact command as an approval rule for this bot"
            className={`h-[26px] px-2.5 rounded-[7px] text-[11.5px] inline-flex items-center gap-1.5 cursor-pointer disabled:opacity-40 transition-colors ${
              isLight ? 'bg-black/[0.06] text-black/80 hover:bg-black/[0.1]' : 'bg-white/[0.07] text-white/80 hover:bg-white/[0.12]'
            }`}
          >
            <ShieldCheck size={12} />
            <span>Always allow for {botName}</span>
          </button>
        )}
      </div>
    </div>
  );
};
