import React, { useEffect, useState } from 'react';
import { Check, Eye, EyeOff, KeyRound, X } from '../common/icons';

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
        ? 'Provided'
        : effectiveStatus === 'cancelled'
          ? 'Cancelled'
          : 'Expired';
    const Icon = effectiveStatus === 'submitted' ? Check : X;
    return (
      <div className="my-1.5 py-1 flex items-center gap-2 text-[12px] text-white/45 select-none">
        <Icon size={13} strokeWidth={2} className="text-white/45 shrink-0" />
        <span className="text-white/75 font-medium truncate" title={envVar || undefined}>
          {name}
        </span>
        <span className="text-[11px] text-white/35 shrink-0">· {label}</span>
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
      className="my-2 px-3 py-2.5 rounded-[12px] bg-[#141518]/80 flex flex-col gap-2 select-none"
    >
      <div className="flex items-center gap-2 min-w-0">
        <KeyRound size={13} strokeWidth={1.75} className="text-white/45 shrink-0" />
        <span className="text-[12.5px] font-medium text-white/90 truncate" title={envVar || undefined}>
          {name}
        </span>
      </div>
      {description && (
        <p className="text-[11.5px] text-white/45 truncate leading-snug select-text">
          {description}
        </p>
      )}

      <div className="flex items-center gap-2">
        <div className="relative flex-1 flex items-center">
          <input
            type={revealed ? 'text' : 'password'}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder={placeholder || 'Enter value...'}
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
            className="w-full h-8 pl-2.5 pr-8 rounded-[8px] bg-black/35 text-[12px] text-white/90 placeholder:text-white/30 font-mono focus:outline-none focus:ring-1 focus:ring-white/20 transition-shadow"
          />
          <button
            type="button"
            onClick={() => setRevealed((v) => !v)}
            title={revealed ? 'Hide value' : 'Show value'}
            aria-label={revealed ? 'Hide value' : 'Show value'}
            className="absolute right-2 text-white/40 hover:text-white/80 cursor-pointer flex items-center"
          >
            {revealed ? <EyeOff size={14} strokeWidth={1.75} /> : <Eye size={14} strokeWidth={1.75} />}
          </button>
        </div>

        <button
          type="button"
          onClick={handleCancel}
          disabled={busy}
          className="h-8 px-2 text-white/45 hover:text-white/80 text-[11.5px] font-medium transition-colors cursor-pointer disabled:opacity-40"
        >
          Cancel
        </button>

        <button
          type="submit"
          disabled={busy || !value}
          className="h-8 px-3 rounded-[8px] bg-white/90 hover:bg-white text-[#0B0B0D] text-[11.5px] font-medium transition-all active:scale-95 cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
        >
          {busy ? 'Sending...' : 'Submit'}
        </button>
      </div>

      {error && (
        <div className="text-[11px] text-white/60">{error}</div>
      )}
    </form>
  );
};
