import React, { useEffect, useState } from 'react';
import { MaterialIcon } from '../common/icons';

export interface SecretRequestCardProps {
  requestId: string;
  name: string;
  description?: string;
  placeholder?: string;
  envVar?: string;
  status: 'pending' | 'submitted' | 'cancelled' | 'expired';
  onSubmit?: (requestId: string, value: string) => Promise<void> | void;
  onCancel?: (requestId: string) => Promise<void> | void;
}

interface SecretAppBindings {
  SubmitSecret?: (requestID: string, value: string) => Promise<void>;
  CancelSecretRequest?: (requestID: string) => Promise<void>;
}

function secretBindings(): SecretAppBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: SecretAppBindings } } })?.go?.main?.App;
}

export const SecretRequestCard: React.FC<SecretRequestCardProps> = ({
  requestId,
  name,
  description,
  placeholder,
  envVar,
  status,
  onSubmit,
  onCancel,
}) => {
  const [value, setValue] = useState('');
  const [revealed, setRevealed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [localStatus, setLocalStatus] = useState(status);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setLocalStatus(status);
    if (status !== 'pending') {
      setValue('');
      setBusy(false);
    }
  }, [status, requestId]);

  const effectiveStatus = localStatus !== 'pending' ? localStatus : status;

  if (effectiveStatus !== 'pending') {
    const label =
      effectiveStatus === 'submitted'
        ? 'Secret provided securely'
        : effectiveStatus === 'cancelled'
          ? 'Cancelled'
          : 'Expired';
    const icon = effectiveStatus === 'submitted' ? 'lock' : 'close';
    return (
      <div className="my-2 px-3.5 py-2.5 rounded-[12px] bg-[#141414]/85 border border-white/10 flex items-center justify-between gap-3 text-[12px] text-white/60">
        <div className="flex items-center gap-2 min-w-0">
          <MaterialIcon name={icon} className="text-[15px] text-white/45 shrink-0" />
          <span className="text-white/85 font-medium truncate">{name}</span>
          {envVar && (
            <span className="font-mono text-[10.5px] text-white/40 truncate">{envVar}</span>
          )}
        </div>
        <span className="text-[11px] text-white/45 shrink-0">{label}</span>
      </div>
    );
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!value || busy) return;
    const raw = value;
    setBusy(true);
    setError(null);
    setValue('');
    try {
      if (onSubmit) {
        await onSubmit(requestId, raw);
      } else {
        const fn = secretBindings()?.SubmitSecret;
        if (!fn) throw new Error('Secret submission unavailable');
        await fn(requestId, raw);
      }
      setLocalStatus('submitted');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to submit secret');
    } finally {
      setBusy(false);
    }
  };

  const handleCancel = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setValue('');
    try {
      if (onCancel) {
        await onCancel(requestId);
      } else {
        await secretBindings()?.CancelSecretRequest?.(requestId);
      }
      setLocalStatus('cancelled');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to cancel');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={handleSubmit}
      className="my-2.5 p-3.5 rounded-[14px] bg-[#141414]/92 border border-white/12 shadow-[0_12px_32px_rgba(0,0,0,0.45)] flex flex-col gap-2.5 select-none"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0">
          <div className="w-6 h-6 rounded-[7px] bg-white/[0.06] border border-white/10 flex items-center justify-center shrink-0">
            <MaterialIcon name="key" className="text-[14px] text-white/75" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="text-[12.5px] font-medium text-white truncate">{name}</span>
              {envVar && (
                <code className="font-mono text-[10.5px] text-white/45">{envVar}</code>
              )}
            </div>
            {description && (
              <p className="text-[11.5px] text-white/50 mt-0.5 leading-snug select-text">
                {description}
              </p>
            )}
          </div>
        </div>
        <span className="text-[10.5px] text-white/35 shrink-0">Hidden from chat history</span>
      </div>

      <div className="flex items-center gap-2">
        <div className="relative flex-1 flex items-center">
          <input
            type={revealed ? 'text' : 'password'}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder={placeholder || 'Enter secret value...'}
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
            className="w-full h-8 pl-3 pr-8 rounded-[9px] bg-black/45 border border-white/12 text-[12px] text-white placeholder:text-white/30 font-mono focus:outline-none focus:border-white/30 transition-colors"
          />
          <button
            type="button"
            onClick={() => setRevealed((v) => !v)}
            title={revealed ? 'Hide value' : 'Show value'}
            className="absolute right-2 text-white/40 hover:text-white/80 cursor-pointer flex items-center"
          >
            <MaterialIcon name={revealed ? 'visibility_off' : 'visibility'} className="text-[15px]" />
          </button>
        </div>

        <button
          type="button"
          onClick={handleCancel}
          disabled={busy}
          className="h-8 px-2.5 rounded-[9px] bg-white/[0.04] hover:bg-white/[0.09] text-white/60 hover:text-white text-[11.5px] font-medium transition-colors cursor-pointer disabled:opacity-40"
        >
          Cancel
        </button>

        <button
          type="submit"
          disabled={busy || !value}
          className="h-8 px-3 rounded-[9px] bg-white/90 hover:bg-white text-[#0B0B0D] text-[11.5px] font-medium transition-all active:scale-95 cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
        >
          {busy ? 'Sending...' : 'Provide Secret'}
        </button>
      </div>

      {error && (
        <div className="text-[11px] text-white/70">{error}</div>
      )}
    </form>
  );
};
