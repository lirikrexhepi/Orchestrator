import { Button, IconButton, Switch, TextField } from '../../kit';
import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, Loader2, MoreHorizontal } from '../common/icons';
import { useRemoteAccess } from './useRemoteAccess';
import { useTheme } from '../../themes';
import { peerApp, type DiscoveredTailnetPeer, type PairingBundle } from '../orchestrator/peerBindings';
import { formatLastSeen, type DeviceView } from '../orchestrator/deviceRouting';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { SettingsGroup } from './SettingsParts';
import desktopImg from '../../assets/devices/desktop.webp';
import laptopImg from '../../assets/devices/laptop.webp';
import phoneImg from '../../assets/devices/phone.webp';

type DeviceKind = 'desktop' | 'laptop' | 'phone';

function inferDeviceKind(name?: string, os?: string): DeviceKind {
  const n = (name || '').toLowerCase();
  const o = (os || '').toLowerCase();
  if (/phone|iphone|android|mobile/.test(n)) return 'phone';
  if (/laptop|macbook|book|thinkpad|xps|surface|air|notebook/.test(n)) return 'laptop';
  if (/desktop|imac|studio|mini|tower|workstation|\bpc\b/.test(n)) return 'desktop';
  if (o === 'darwin') return 'laptop';
  return 'desktop';
}

function formatOS(os?: string): string {
  const o = (os || '').trim().toLowerCase();
  if (o === 'windows') return 'Windows';
  if (o === 'darwin') return 'macOS';
  if (o === 'linux') return 'Linux';
  return os ? os.charAt(0).toUpperCase() + os.slice(1) : '';
}

function deviceImage(kind: DeviceKind): string {
  if (kind === 'laptop') return laptopImg;
  if (kind === 'phone') return phoneImg;
  return desktopImg;
}

function shortLastSeen(lastSeenAt?: number): string {
  return formatLastSeen(lastSeenAt).replace(/^Last seen\s+/i, '');
}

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
  const [pairError, setPairError] = useState<string | null>(null);
  const [copiedBundle, setCopiedBundle] = useState(false);
  const [tailnetPeers, setTailnetPeers] = useState<DiscoveredTailnetPeer[]>([]);
  const [showPhoneQR, setShowPhoneQR] = useState(false);
  const [menuPeerId, setMenuPeerId] = useState<string | null>(null);

  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const strong = isLight ? 'text-[#030303]' : 'text-white';
  const cardBg = isLight ? 'bg-black/[0.035]' : 'bg-white/[0.04]';
  const cardHover = isLight ? 'hover:bg-black/[0.055]' : 'hover:bg-white/[0.06]';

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
    const offPaired = EventsOn('device:paired', () => {
      setPairBundle(null);
      setPairError(null);
      void loadDevices();
    });
    return () => {
      if (typeof off === 'function') off();
      if (typeof offPaired === 'function') offPaired();
    };
  }, [loadDevices]);

  const selfDevice = devices.find((d) => d.isSelf);
  const linkedPeers = devices.filter((d) => !d.isSelf);

  const knownHosts = new Set(
    [selfDevice?.name, ...linkedPeers.map((p) => p.name)]
      .filter((v): v is string => Boolean(v))
      .map((v) => v.trim().toLowerCase()),
  );
  const nearbyPeers = tailnetPeers.filter((tp) => {
    const host = (tp.hostName || '').trim().toLowerCase();
    const dnsShort = (tp.dnsName || '').split('.')[0].trim().toLowerCase();
    return !(host && knownHosts.has(host)) && !(dnsShort && knownHosts.has(dnsShort));
  });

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
    try {
      await fn(pairInput.trim(), true);
      setPairInput('');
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
    setMenuPeerId(null);
    await fn(id);
    await loadDevices();
  };

  const isLive = Boolean(info?.enabled);
  const isConnecting = isLive && (info?.connecting || info?.downloading || !info?.bestUrl);
  const phoneStatus = !isLive
    ? 'Off'
    : info?.error
      ? 'Needs attention'
      : isConnecting
        ? 'Connecting…'
        : (info?.activeClients ?? 0) > 0
          ? `${info?.activeClients} connected`
          : 'Ready to pair';

  const selfKind = inferDeviceKind(deviceName || selfDevice?.name, selfDevice?.os);
  const selfOS = formatOS(selfDevice?.os);

  return (
    <div className="flex flex-col gap-5 font-(family-name:--app-font)">
      <div className="grid grid-cols-2 gap-2.5">
        <div className={`relative flex flex-col justify-between rounded-[16px] p-3.5 min-h-[158px] ${cardBg}`}>
          <div className="flex items-center justify-center h-[82px] py-1">
            <img
              src={deviceImage(selfKind)}
              alt=""
              draggable={false}
              className="max-h-[76px] max-w-full object-contain"
            />
          </div>
          <div className="flex items-end justify-between gap-2 pt-2">
            <div className="flex flex-col min-w-0 flex-1 gap-0.5">
              <TextField
                variant="plain"
                value={deviceName}
                onChange={(e) => setDeviceName(e.target.value)}
                onBlur={() => void saveName()}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') e.currentTarget.blur();
                }}
                placeholder={selfDevice?.name || 'This computer'}
                className={`w-full bg-transparent px-1 py-0.5 -mx-1 rounded-[6px] text-[13px] font-medium tracking-tight truncate ${strong} ${
                  isLight ? 'hover:bg-black/[0.04] focus:bg-black/[0.06]' : 'hover:bg-white/[0.05] focus:bg-white/[0.07]'
                }`}
              />
              <span className={`flex items-center gap-1.5 text-[11px] tracking-tight truncate ${muted}`}>
                <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${isLight ? 'bg-black/80' : 'bg-white'}`} />
                {['This computer', selfOS].filter(Boolean).join(' · ')}
              </span>
            </div>
            {savingName && <Loader2 size={13} className={`animate-spin shrink-0 mb-1 ${muted}`} />}
          </div>
        </div>

        {linkedPeers.map((peer) => {
          const kind = inferDeviceKind(peer.name, peer.os);
          const peerOS = formatOS(peer.os);
          const showingMenu = menuPeerId === peer.id;
          const peerStatus = peer.online
            ? ['Online', peerOS].filter(Boolean).join(' · ')
            : [shortLastSeen(peer.lastSeenAt), peerOS].filter(Boolean).join(' · ');
          return (
            <div key={peer.id} className={`relative flex flex-col justify-between rounded-[16px] p-3.5 min-h-[158px] ${cardBg}`}>
              <IconButton
                title="Options"
                aria-label={`${peer.name} options`}
                onClick={() => setMenuPeerId(showingMenu ? null : peer.id)}
                size={24}
                variant="ghost"
                tone="muted"
                className="absolute top-2.5 right-2.5"
              >
                <MoreHorizontal size={14} strokeWidth={2} />
              </IconButton>
              <div className="flex items-center justify-center h-[82px] py-1">
                <img
                  src={deviceImage(kind)}
                  alt=""
                  draggable={false}
                  className={`max-h-[76px] max-w-full object-contain transition-opacity ${peer.online ? 'opacity-100' : 'opacity-70'}`}
                />
              </div>
              {showingMenu ? (
                <div className="flex items-center justify-between gap-2 pt-2">
                  <Button
                    onClick={() => void unlink(peer.id)}
                    variant="plain"
                    className="text-[11.5px] font-medium text-rose-400 hover:text-rose-300"
                  >
                    Unlink
                  </Button>
                  <Button
                    onClick={() => setMenuPeerId(null)}
                    tone="muted"
                    className="text-[11.5px] font-medium"
                  >
                    Cancel
                  </Button>
                </div>
              ) : (
                <div className="flex flex-col min-w-0 gap-0.5 pt-2">
                  <span className={`text-[13px] font-medium tracking-tight truncate ${peer.online ? strong : isLight ? 'text-black/70' : 'text-white/75'}`}>
                    {peer.name}
                  </span>
                  <span className={`flex items-center gap-1.5 text-[11px] tracking-tight truncate ${muted}`}>
                    <span
                      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                        peer.online ? (isLight ? 'bg-black/80' : 'bg-white') : isLight ? 'bg-black/20' : 'bg-white/25'
                      }`}
                    />
                    {peerStatus}
                    {peer.scope === 'read_only' ? ' · View only' : ''}
                  </span>
                </div>
              )}
            </div>
          );
        })}

        <div
          className={`relative flex flex-col justify-between rounded-[16px] p-3.5 min-h-[158px] transition-colors ${cardBg} ${isLive ? `cursor-pointer ${cardHover}` : ''}`}
          onClick={() => {
            if (isLive) setShowPhoneQR((v) => !v);
          }}
        >
          <div
            className="absolute top-2.5 right-2.5 z-10"
            onClick={(e) => e.stopPropagation()}
          >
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
          <div className="flex items-center justify-center h-[82px] py-1">
            <img
              src={phoneImg}
              alt=""
              draggable={false}
              className={`max-h-[76px] max-w-full object-contain transition-opacity ${isLive ? 'opacity-100' : 'opacity-50'}`}
            />
          </div>
          <div className="flex items-end justify-between gap-2 pt-2">
            <div className="flex flex-col min-w-0 gap-0.5">
              <span className={`text-[13px] font-medium tracking-tight truncate ${strong}`}>Phone</span>
              <span className={`flex items-center gap-1.5 text-[11px] tracking-tight truncate ${muted}`}>
                <span
                  className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                    isLive && !info?.error
                      ? isLight ? 'bg-black/80' : 'bg-white'
                      : isLight ? 'bg-black/20' : 'bg-white/25'
                  }`}
                />
                {phoneStatus}
              </span>
            </div>
            {isLive && (
              <span className={`text-[11px] font-medium tracking-tight shrink-0 ${muted}`}>
                {showPhoneQR ? 'Hide QR' : 'Show QR'}
              </span>
            )}
          </div>
        </div>
      </div>

      {isLive && info && (showPhoneQR || info.error) && (
        <SettingsGroup title="Phone pairing" isLight={isLight}>
          <div className="px-3.5 py-3">
            {info.error ? (
              <div className="flex items-center justify-between gap-3">
                <span className="text-[11.5px] text-rose-400 truncate" title={info.error}>Couldn&apos;t connect</span>
                <Button onClick={() => void toggle(true)} tone="strong" className="text-[11.5px] font-medium">
                  Retry
                </Button>
              </div>
            ) : isConnecting ? (
              <div className={`flex items-center gap-2 text-[11.5px] ${muted}`}>
                <Loader2 size={14} strokeWidth={1.75} className="animate-spin" />
                Connecting…
              </div>
            ) : (
              <div className="flex items-center gap-3.5">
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
                  <span className={`text-[11.5px] ${muted}`}>
                    {info.activeClients > 0 ? `${info.activeClients} connected` : 'Scan with your phone'}
                  </span>
                  <div className="flex items-center gap-2.5">
                    <Button
                      onClick={copyUrl}
                      title={info.bestUrl}
                      variant="soft"
                      tone="normal"
                      className="h-[26px] px-3 rounded-full flex items-center gap-1.5 text-[11.5px] font-medium"
                    >
                      {copied ? <Check size={13} strokeWidth={2} /> : <Copy size={13} strokeWidth={1.75} />}
                      {copied ? 'Copied' : 'Copy link'}
                    </Button>
                    <Button
                      onClick={() => void regenerate()}
                      tone="muted"
                      className="text-[11px] font-medium"
                    >
                      New code
                    </Button>
                  </div>
                </div>
              </div>
            )}
          </div>
        </SettingsGroup>
      )}

      <SettingsGroup
        title="Link a computer"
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

        <div className="px-3.5 py-3 flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <TextField
              variant="soft"
              value={pairInput}
              onChange={(e) => setPairInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void connectWithLink();
              }}
              placeholder="Paste link from another computer"
              className="flex-1 min-w-0 h-[30px] px-3 rounded-full text-[12px]"
            />
            <Button
              disabled={pairBusy || !pairInput.trim()}
              onClick={() => void connectWithLink()}
              variant="soft"
              tone="normal"
              className="h-[30px] px-3.5 rounded-full text-[11.5px] font-medium shrink-0 disabled:opacity-40"
            >
              {pairBusy ? <Loader2 size={13} className="animate-spin" /> : 'Connect'}
            </Button>
          </div>
          {pairError && <span className="text-[11px] text-rose-400">{pairError}</span>}
        </div>
      </SettingsGroup>

      {nearbyPeers.length > 0 && (
        <SettingsGroup title="Nearby on Tailscale" isLight={isLight}>
          <div className="px-3.5 py-2.5 flex flex-col gap-1.5">
            {nearbyPeers.slice(0, 5).map((tp) => (
              <div key={tp.ip || tp.dnsName} className="flex items-center justify-between gap-3 text-[11.5px]">
                <span className={`truncate ${tp.online ? strong : muted}`}>
                  {tp.hostName || tp.dnsName}
                </span>
                <span className={`shrink-0 ${muted}`}>{tp.online ? formatOS(tp.os) : 'Offline'}</span>
              </div>
            ))}
          </div>
        </SettingsGroup>
      )}
    </div>
  );
};
