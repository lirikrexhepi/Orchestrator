import { Button, Switch } from '../../kit';
import React from 'react';
import { Check, Copy, Loader2, Smartphone } from '../common/icons';
import { useRemoteAccess } from './useRemoteAccess';
import { useTheme } from '../../themes';

export const RemoteAccessSection: React.FC = () => {
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const { info, loading, copied, toggle, regenerate, copyUrl } = useRemoteAccess(true);

  const isLive = Boolean(info?.enabled);
  const isConnecting = isLive && (info?.connecting || info?.downloading || !info?.bestUrl);
  const muted = isLight ? 'text-black/45' : 'text-white/45';
  const strong = isLight ? 'text-[#030303]' : 'text-white';

  return (
    <div className={`flex flex-col gap-2.5 pt-3 border-t ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
      <div className="flex items-center justify-between px-0.5">
        <div className="flex items-center gap-2">
          <Smartphone size={16} strokeWidth={1.75} className={isLive ? 'text-[#38bdf8]' : muted} />
          <span className={`text-[12px] font-medium font-(family-name:--app-font) tracking-tight ${strong}`}>Phone access</span>
        </div>
        <Switch checked={isLive} onChange={(next) => void toggle(next)} label="Phone access" disabled={loading} />
      </div>

      {isLive && info && (
        info.error ? (
          <div className="flex items-center justify-between gap-3 px-0.5">
            <span className="text-[11px] text-red-300 truncate" title={info.error}>Couldn't connect</span>
            <Button onClick={() => void toggle(true)} tone="strong" className="text-[11px] font-medium">
              Retry
            </Button>
          </div>
        ) : isConnecting ? (
          <div className={`flex items-center gap-2 px-0.5 text-[11px] ${muted}`}>
            <Loader2 size={14} strokeWidth={1.75} className="animate-spin" />
            Connecting…
          </div>
        ) : (
          <div className="flex items-center gap-3">
            {info.qrCodeSvg ? (
              <img src={info.qrCodeSvg} alt="Scan to pair your phone" className="w-[92px] h-[92px] p-1.5 bg-white rounded-[12px] shrink-0 object-contain" />
            ) : (
              <div className={`w-[92px] h-[92px] rounded-[12px] shrink-0 ${isLight ? 'bg-black/[0.05]' : 'bg-white/[0.06]'}`} />
            )}
            <div className="flex flex-col gap-2 min-w-0">
              <span className={`flex items-center gap-1.5 text-[11px] ${muted}`}>
                <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 shrink-0" />
                {info.activeClients > 0 ? `${info.activeClients} connected` : 'Scan with your phone'}
              </span>
              <Button
                onClick={copyUrl}
                title={info.bestUrl}
                variant="soft"
                tone="strong"
                className="self-start flex items-center gap-1.5 h-7 px-3 rounded-full text-[11px] font-medium"
              >
                {copied ? <Check size={13} strokeWidth={2} /> : <Copy size={13} strokeWidth={1.75} />}
                {copied ? 'Copied' : 'Copy link'}
              </Button>
              <Button onClick={() => void regenerate()} tone="muted" className="self-start text-[10px]">
                New code
              </Button>
            </div>
          </div>
        )
      )}
    </div>
  );
};
