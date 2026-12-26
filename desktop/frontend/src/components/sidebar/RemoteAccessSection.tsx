import { Button, Switch, TextField } from '../../kit';
import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, Loader2, Smartphone, Monitor } from '../common/icons';
import { useRemoteAccess } from './useRemoteAccess';
import { useTheme } from '../../themes';
import { peerApp, type DiscoveredTailnetPeer, type PairingBundle } from '../orchestrator/peerBindings';
import { formatLastSeen, type DeviceView } from '../orchestrator/deviceRouting';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { SettingsGroup } from './SettingsParts';

export const RemoteAccessSection: React.FC = () => {
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const { info, loading, copied, toggle, regenerate, copyUrl } = useRemoteAccess(true);

  const [devices, setDevices] = useState<DeviceView[]>([]);
  const [deviceName, setDeviceName] = useState('');
  const [savingName, setSavingName] = useState(false);
  const [pairBundle, setPairBundle] = useState<PairingBundle | null>(null);
  const [pairBusy, setPairBusy] = useState(false);
  const [pairInput, setPairInput] = useState('');
  const [mutual, setMutual] = useState(true);
  const [pairError, setPairError] = useState<string | null>(null);
  const [pairSuccess, setPairSuccess] = useState<string | null>(null);
  const [copiedBundle, setCopiedBundle] = useState(false);
  const [tailnetPeers, setTailnetPeers] = useState<DiscoveredTailnetPeer[]>([]);
  const [showPhoneQR, setShowPhoneQR] = useState(false);

  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const strong = isLight ? 'text-[#030303]' : 'text-white';

  const loadDevices = useCallback(async () => {
    const fn = peerApp().ListDevices;
    if (!fn) return;
    try {
      const list = (await fn()) ?? [];
      setDevices(list);
      const self = list.find((d) => d.isSelf);
      if (self) setDeviceName((prev) => prev || self.name);
    } catch {
      // ignore transient error
    }
  }, []);

  useEffect(() => {
    void loadDevices();
    const discover = peerApp().DiscoverTailnetDevices;
    if (discover) {
      void discover().then((list) => setTailnetPeers(list ?? [])).catch(() => {});
    }
    const off = EventsOn('devices:changed', () => {
      void loadDevices();
    });
    return () => {
      if (typeof off === 'function') off();
    };
  }, [loadDevices]);

  const selfDevice = devices.find((d) => d.isSelf);
  const linkedPeers = devices.filter((d) => !d.isSelf);

  const saveName = async () => {
    const rename = peerApp().RenameLocalDevice;
    const clean = deviceName.trim();
    if (!rename || !clean || clean === selfDevice?.name) return;
    setSavingName(true);
    try {
      await rename(clean);
      await loadDevices();
    } finally {
      setSavingName(false);
    }
  };

  const generatePairLink = async () => {
    const fn = peerApp().StartDevicePairing;
    if (!fn) return;
    setPairBusy(true);
    setPairError(null);
    setPairSuccess(null);
    try {
      const bundle = await fn('full');
      setPairBundle(bundle);
    } catch (err) {
      setPairError(err instanceof Error ? err.message : String(err));
    } finally {
      setPairBusy(false);
    }
  };

  const copyPairLink = async () => {
    if (!pairBundle?.uri) return;
    await navigator.clipboard.writeText(pairBundle.uri);
    setCopiedBundle(true);
    window.setTimeout(() => setCopiedBundle(false), 1800);
  };

  const connectWithLink = async () => {
    const fn = peerApp().PairWithDevice;
    if (!fn || !pairInput.trim()) return;
    setPairBusy(true);
    setPairError(null);
    setPairSuccess(null);
    try {
      const added = await fn(pairInput.trim(), mutual);
      setPairInput('');
      setPairSuccess(`Linked ${added.name}`);
      await loadDevices();
    } catch (err) {
      setPairError(err instanceof Error ? err.message : String(err));
    } finally {
      setPairBusy(false);
    }
  };

  const unlink = async (id: string) => {
    const fn = peerApp().UnlinkDevice;
    if (!fn) return;
    await fn(id);
    await loadDevices();
  };

  const isLive = Boolean(info?.enabled);
  const isConnecting = isLive && (info?.connecting || info?.downloading || !info?.bestUrl);

  return (
    <div className="flex flex-col gap-5 font-(family-name:--app-font)">
      <SettingsGroup title="This device" isLight={isLight}>
        <div className="px-3.5 py-2.5 flex items-center gap-2.5">
          <Monitor size={15} strokeWidth={1.75} className={`shrink-0 ${muted}`} />
          <TextField
            variant="plain"
            value={deviceName}
            onChange={(e) => setDeviceName(e.target.value)}
            onBlur={() => void saveName()}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.currentTarget.blur();
              }
            }}
            placeholder={selfDevice?.name || 'This computer'}
            className={`flex-1 min-w-0 bg-transparent px-1.5 py-0.5 -mx-1.5 rounded-[7px] text-[13px] font-medium tracking-tight ${
              isLight ? 'hover:bg-black/[0.04] focus:bg-black/[0.06]' : 'hover:bg-white/[0.05] focus:bg-white/[0.07]'
            }`}
          />
          {savingName && <Loader2 size={13} className={`animate-spin shrink-0 ${muted}`} />}
          {selfDevice?.os && <span className={`text-[11px] shrink-0 ${muted}`}>{selfDevice.os}</span>}
        </div>
      </SettingsGroup>

      <SettingsGroup
        title="Linked computers"
        isLight={isLight}
        action={
          <Button
            disabled={pairBusy}
            onClick={() => void generatePairLink()}
            tone="muted"
            className="text-[11.5px] font-medium tracking-tight"
          >
            {pairBundle ? 'New link' : 'Create link'}
          </Button>
        }
      >
        {pairBundle && (
          <div className="px-3.5 py-2.5 flex items-center justify-between gap-3">
            <div className="flex flex-col min-w-0">
              <span className={`text-[12px] font-mono ${strong}`}>{pairBundle.code}</span>
              <span className={`text-[10.5px] truncate ${muted}`}>Expires in 10 min</span>
            </div>
            <Button
              variant="soft"
              tone="normal"
              onClick={() => void copyPairLink()}
              className="h-[26px] px-3 rounded-full shrink-0 flex items-center gap-1.5 text-[11.5px] font-medium"
            >
              {copiedBundle ? <Check size={13} /> : <Copy size={13} />}
              {copiedBundle ? 'Copied' : 'Copy link'}
            </Button>
          </div>
        )}

        {linkedPeers.length > 0 && (
          <div className="px-3.5 py-2.5 flex flex-col gap-2.5">
            {linkedPeers.map((peer) => (
              <div key={peer.id} className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                      peer.online ? (isLight ? 'bg-black/80' : 'bg-white') : isLight ? 'bg-black/20' : 'bg-white/20'
                    }`}
                  />
                  <div className="flex flex-col min-w-0">
                    <span className={`text-[12.5px] truncate ${peer.online ? `${strong} font-medium` : muted}`}>
                      {peer.name}
                    </span>
                    <span className={`text-[10.5px] ${muted}`}>
                      {peer.online ? `Online · ${peer.os}` : `${formatLastSeen(peer.lastSeenAt)} · ${peer.os}`}
                      {peer.scope === 'read_only' ? ' · Read only' : ''}
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => void unlink(peer.id)}
                  className={`text-[11px] cursor-pointer transition-colors hover:text-rose-400 ${muted}`}
                >
                  Unlink
                </button>
              </div>
            ))}
          </div>
        )}

        <div className="px-3.5 py-3 flex flex-col gap-2.5">
          <div className="flex items-center gap-2">
            <TextField
              variant="soft"
              value={pairInput}
              onChange={(e) => setPairInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void connectWithLink();
              }}
              placeholder="Paste pairing link…"
              className="flex-1 min-w-0 h-[30px] px-3 rounded-full text-[12px]"
            />
            <Button
              disabled={pairBusy || !pairInput.trim()}
              onClick={() => void connectWithLink()}
              variant={pairInput.trim() ? 'solid' : 'soft'}
              tone={pairInput.trim() ? 'inherit' : 'normal'}
              className="h-[30px] px-3.5 rounded-full text-[11.5px] font-medium shrink-0"
            >
              {pairBusy ? <Loader2 size={13} className="animate-spin" /> : 'Connect'}
            </Button>
          </div>
          <div className="flex items-center justify-between gap-3">
            <span className={`text-[11.5px] ${muted}`}>Two-way link</span>
            <Switch size="small" checked={mutual} onChange={setMutual} label="Two-way link" />
          </div>
          {pairError && <span className="text-[11px] text-rose-400">{pairError}</span>}
          {pairSuccess && <span className={`text-[11px] ${strong}`}>{pairSuccess}</span>}
        </div>
      </SettingsGroup>

      {tailnetPeers.length > 0 && (
        <SettingsGroup title="On your Tailscale network" isLight={isLight}>
          <div className="px-3.5 py-2.5 flex flex-col gap-1.5">
            {tailnetPeers.slice(0, 5).map((tp) => (
              <div key={tp.ip || tp.dnsName} className="flex items-center justify-between gap-3 text-[11.5px]">
                <span className={`truncate ${tp.online ? strong : muted}`}>
                  {tp.hostName || tp.dnsName} <span className={muted}>{tp.ip}</span>
                </span>
                <span className={`shrink-0 ${muted}`}>{tp.online ? tp.os : 'offline'}</span>
              </div>
            ))}
          </div>
        </SettingsGroup>
      )}

      <SettingsGroup isLight={isLight}>
        <div className="px-3.5 py-3 flex flex-col gap-3">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2 min-w-0">
              <Smartphone size={15} strokeWidth={1.75} className={isLive ? strong : muted} />
              <span className={`text-[12.5px] font-medium tracking-tight ${strong}`}>Phone access</span>
              {isLive && (
                <Button
                  onClick={() => setShowPhoneQR((v) => !v)}
                  tone="muted"
                  className="text-[11px] font-medium"
                >
                  {showPhoneQR ? 'Hide' : 'Show'}
                </Button>
              )}
            </div>
            <Switch
              checked={isLive}
              onChange={(next) => {
                if (next) setShowPhoneQR(true);
                void toggle(next);
              }}
              label="Phone access"
              disabled={loading}
            />
          </div>

          {isLive && info && (showPhoneQR || info.error) && (
            info.error ? (
              <div className="flex items-center justify-between gap-3">
                <span className="text-[11px] text-rose-400 truncate" title={info.error}>Couldn't connect</span>
                <Button onClick={() => void toggle(true)} tone="strong" className="text-[11px] font-medium">
                  Retry
                </Button>
              </div>
            ) : isConnecting ? (
              <div className={`flex items-center gap-2 text-[11px] ${muted}`}>
                <Loader2 size={14} strokeWidth={1.75} className="animate-spin" />
                Connecting…
              </div>
            ) : (
              <div className="flex items-center gap-3">
                {info.qrCodeSvg ? (
                  <img
                    src={info.qrCodeSvg}
                    alt="Scan to pair your phone"
                    className="w-[88px] h-[88px] p-1.5 bg-white rounded-[10px] shrink-0 object-contain"
                  />
                ) : (
                  <div className={`w-[88px] h-[88px] rounded-[10px] shrink-0 ${isLight ? 'bg-black/[0.05]' : 'bg-white/[0.06]'}`} />
                )}
                <div className="flex flex-col gap-2 min-w-0">
                  <span className={`text-[11px] ${muted}`}>
                    {info.activeClients > 0 ? `${info.activeClients} connected` : 'Scan with your phone'}
                  </span>
                  <Button
                    onClick={copyUrl}
                    title={info.bestUrl}
                    variant="soft"
                    tone="normal"
                    className="self-start h-[26px] px-3 rounded-full flex items-center gap-1.5 text-[11.5px] font-medium"
                  >
                    {copied ? <Check size={13} strokeWidth={2} /> : <Copy size={13} strokeWidth={1.75} />}
                    {copied ? 'Copied' : 'Copy link'}
                  </Button>
                  <button
                    type="button"
                    onClick={() => void regenerate()}
                    className={`self-start text-[10.5px] cursor-pointer hover:text-rose-400 ${muted}`}
                  >
                    New code
                  </button>
                </div>
              </div>
            )
          )}
        </div>
      </SettingsGroup>
    </div>
  );
};
