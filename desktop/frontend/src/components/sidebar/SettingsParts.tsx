import { Button, IconButton, Switch, Slider } from '../../kit';
import { FolderOpen, MaterialIcon } from '../common/icons';
import React, { useEffect, useRef, useState } from 'react';
import { WallpaperState } from './useWallpaper';
import { isCustom } from './wallpapers';
import { useTheme } from '../../themes';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import {
  ChooseFontFiles,
  ChooseRecordingsFolder,
  GetAppIcon,
  GetDefaultRecordingsFolder,
  GetRecordingsFolder,
  GetUserPreference,
  OpenRecordingsFolder,
  ResetRecordingsFolder,
  SetAppIcon,
  SetUserPreference,
} from '../../../wailsjs/go/main/App';
import { APP_ICONS, DEFAULT_APP_ICON } from '../../appIcons';
import { BackgroundRows } from './BackgroundSection';
import { addFontFiles, applyFont, currentFontChoice, FONT_PRESETS, fontStack, isFontAvailable, loadFontCss, removeFamily, storedFaces } from '../../fonts';
import { AppUpdateState } from './useAppUpdate';

export function SectionLabel({ children, isLight, action }: { children: React.ReactNode; isLight: boolean; action?: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-2 px-0.5 pt-1">
      <span className={`text-[11px] font-medium tracking-tight ${isLight ? 'text-black/45' : 'text-white/40'}`}>{children}</span>
      {action}
    </div>
  );
}

export function ThemePicker({ isLight }: { isLight: boolean }) {
  const { themeId, availableThemes, setTheme } = useTheme();
  return (
    <div className="grid grid-cols-2 gap-2">
      {availableThemes.map((t) => {
        const selected = t.id === themeId;
        return (
          <Button
            key={t.id}
            onClick={() => setTheme(t.id)}
            aria-pressed={selected}
            variant="soft"
            selected={selected}
            className="h-[76px] rounded-[16px] p-3 flex flex-col items-start justify-between text-left"
          >
            <span className="k-swatch" data-glass-tint={t.id} />
            <span className={`text-[11.5px] font-medium tracking-tight ${isLight ? 'text-black/90' : 'text-white/90'}`}>{t.name}</span>
          </Button>
        );
      })}
    </div>
  );
}

export function useGeneralToggles() {
  const store = useOrchestratorStore;
  const autoStartAgents = store((s) => s.autoStartAgents);
  const setAutoStartAgents = store((s) => s.setAutoStartAgents);
  const autoApprovePermissions = store((s) => s.autoApprovePermissions);
  const setAutoApprovePermissions = store((s) => s.setAutoApprovePermissions);
  const interfaceSounds = store((s) => s.interfaceSounds);
  const setInterfaceSounds = store((s) => s.setInterfaceSounds);
  const showProjectFavicons = store((s) => s.showProjectFavicons);
  const setShowProjectFavicons = store((s) => s.setShowProjectFavicons);
  const chatsFullscreen = store((s) => s.chatsFullscreen);
  const setChatsFullscreen = store((s) => s.setChatsFullscreen);
  return {
    autoStart: { on: autoStartAgents, toggle: () => setAutoStartAgents(!autoStartAgents) },
    autoApprove: { on: autoApprovePermissions, toggle: () => setAutoApprovePermissions(!autoApprovePermissions) },
    sounds: { on: interfaceSounds, toggle: () => setInterfaceSounds(!interfaceSounds) },
    favicons: { on: showProjectFavicons, toggle: () => setShowProjectFavicons(!showProjectFavicons) },
    chatsFullscreen: { on: chatsFullscreen, toggle: () => setChatsFullscreen(!chatsFullscreen) },
  };
}

export function SettingsGroup({ title, action, isLight, children }: { title?: string; action?: React.ReactNode; isLight: boolean; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      {(title || action) && (
        <div className="flex items-baseline justify-between gap-2 px-1">
          {title ? (
            <span className={`text-[11px] font-medium tracking-tight ${isLight ? 'text-black/45' : 'text-white/40'}`}>{title}</span>
          ) : <span />}
          {action}
        </div>
      )}
      <div
        className={`flex flex-col rounded-[14px] overflow-hidden divide-y ${
          isLight ? 'bg-black/[0.035] divide-black/[0.06]' : 'bg-white/[0.04] divide-white/[0.06]'
        }`}
      >
        {children}
      </div>
    </div>
  );
}

export function SettingsRow({
  title,
  hint,
  hintTitle,
  isLight,
  control,
  children,
}: {
  title: string;
  hint?: string;
  hintTitle?: string;
  isLight: boolean;
  control?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1.5 px-3.5 py-3">
      <div className="flex items-center justify-between gap-4">
        <div className="flex flex-col min-w-0 gap-0.5">
          <span className={`text-[12.5px] font-medium tracking-tight ${isLight ? 'text-black/90' : 'text-white/90'}`}>{title}</span>
          {hint && (
            <span
              title={hintTitle}
              className={`text-[11px] tracking-tight leading-snug truncate ${isLight ? 'text-black/45' : 'text-white/40'}`}
            >
              {hint}
            </span>
          )}
        </div>
        {control}
      </div>
      {children}
    </div>
  );
}

function shortenHomePath(path: string): string {
  const trimmed = path.trim();
  if (!trimmed) return '';
  return trimmed
    .replace(/^[A-Za-z]:\\Users\\[^\\]+(?=\\|$)/i, '~')
    .replace(/^\/(?:Users|home)\/[^/]+(?=\/|$)/, '~');
}

export function GeneralSettings({
  isLight,
  appUpdate,
  onOpenOnboarding,
}: {
  isLight: boolean;
  appUpdate?: AppUpdateState;
  onOpenOnboarding?: () => void;
}) {
  const toggles = useGeneralToggles();
  const [gpu, setGpu] = useState(true);
  const [gpuChanged, setGpuChanged] = useState(false);
  const [launchFullscreen, setLaunchFullscreen] = useState(false);
  const [restoreOpenChats, setRestoreOpenChats] = useState(false);
  const [recordingsDir, setRecordingsDir] = useState('');
  const [defaultRecordingsDir, setDefaultRecordingsDir] = useState('');
  const [recordingsError, setRecordingsError] = useState<string | null>(null);

  useEffect(() => {
    GetUserPreference('disable_gpu_acceleration')
      .then((val) => setGpu(val !== 'true'))
      .catch(() => undefined);
    GetUserPreference('launch_fullscreen')
      .then((val) => setLaunchFullscreen(val === 'true'))
      .catch(() => undefined);
    GetUserPreference('restore_open_chats')
      .then((val) => setRestoreOpenChats(val === 'true'))
      .catch(() => undefined);
    GetRecordingsFolder()
      .then((dir) => setRecordingsDir(dir || ''))
      .catch(() => undefined);
    GetDefaultRecordingsFolder()
      .then((dir) => setDefaultRecordingsDir(dir || ''))
      .catch(() => undefined);
  }, []);

  const isCustomRecordingsDir = Boolean(
    recordingsDir &&
      defaultRecordingsDir &&
      recordingsDir.toLowerCase() !== defaultRecordingsDir.toLowerCase(),
  );

  const chooseRecordingsDir = async () => {
    setRecordingsError(null);
    try {
      const next = await ChooseRecordingsFolder();
      if (next) setRecordingsDir(next);
    } catch (cause) {
      setRecordingsError(cause instanceof Error ? cause.message : String(cause));
    }
  };

  const resetRecordingsDir = async () => {
    setRecordingsError(null);
    try {
      const next = await ResetRecordingsFolder();
      setRecordingsDir(next || defaultRecordingsDir);
    } catch (cause) {
      setRecordingsError(cause instanceof Error ? cause.message : String(cause));
    }
  };

  const openRecordingsDir = async () => {
    setRecordingsError(null);
    try {
      await OpenRecordingsFolder();
    } catch (cause) {
      setRecordingsError(cause instanceof Error ? cause.message : String(cause));
    }
  };

  const updateStatus = appUpdate?.status;
  const currentVersionLabel = updateStatus?.isDevBuild
    ? 'Development build'
    : updateStatus?.currentVersion
      ? `v${updateStatus.currentVersion}`
      : 'Orchestrator';
  const updateHint = (() => {
    if (appUpdate?.installing && appUpdate.progress) {
      if (appUpdate.progress.stage === 'verifying') return 'Verifying update…';
      if (appUpdate.progress.stage === 'installing') return 'Installing update and restarting…';
      return `Downloading v${updateStatus?.latestVersion || ''} (${appUpdate.progress.percent ?? 0}%)…`;
    }
    if (appUpdate?.error) return appUpdate.error;
    if (appUpdate?.queued && updateStatus?.latestVersion) {
      return appUpdate.activeWork?.summary
        ? `v${updateStatus.latestVersion} queued — waiting for ${appUpdate.activeWork.summary}`
        : `v${updateStatus.latestVersion} queued — installing once idle`;
    }
    if (updateStatus?.available && updateStatus.latestVersion) {
      return `v${updateStatus.latestVersion} is ready to install`;
    }
    if (updateStatus?.isDevBuild && updateStatus.latestVersion) {
      return `Latest release: v${updateStatus.latestVersion} (install a release build for auto-updates)`;
    }
    if (updateStatus?.checkedAt && !updateStatus.error) {
      return 'Up to date';
    }
    return 'Checks GitHub Releases automatically';
  })();

  return (
    <div className="flex flex-col gap-5">
      {appUpdate && (
        <SettingsGroup title="Updates" isLight={isLight}>
          <SettingsRow
            title={`Orchestrator · ${currentVersionLabel}`}
            hint={updateHint}
            isLight={isLight}
            control={
              updateStatus?.available ? (
                appUpdate.queued ? (
                  <Button
                    onClick={() => void appUpdate.cancelQueued()}
                    variant="soft"
                    tone="normal"
                    className="h-[26px] px-3 rounded-full text-[11.5px] font-medium shrink-0"
                  >
                    Queued · Cancel
                  </Button>
                ) : (
                <Button
                  disabled={appUpdate.installing}
                  onClick={() => void appUpdate.installOrConfirm()}
                  variant="solid"
                  className="h-[26px] px-3 rounded-full text-[11.5px] font-medium disabled:opacity-50 shrink-0"
                >
                  {appUpdate.installing ? 'Updating…' : `Update to v${updateStatus.latestVersion}`}
                </Button>
                )
              ) : (
                <Button
                  disabled={appUpdate.checking || appUpdate.installing}
                  onClick={() => void appUpdate.checkNow()}
                  variant="soft"
                  tone="normal"
                  className="h-[26px] px-3 rounded-full text-[11.5px] font-medium disabled:opacity-50 shrink-0"
                >
                  {appUpdate.checking ? 'Checking…' : 'Check for updates'}
                </Button>
              )
            }
          >
            {appUpdate.installing && appUpdate.progress && (
              <div className={`h-[4px] w-full rounded-full overflow-hidden mt-1 ${isLight ? 'bg-black/[0.08]' : 'bg-white/[0.10]'}`}>
                <div
                  className={`h-full rounded-full transition-[width] duration-200 ${isLight ? 'bg-black/80' : 'bg-white/85'}`}
                  style={{ width: `${Math.max(4, appUpdate.progress.percent ?? 0)}%` }}
                />
              </div>
            )}
          </SettingsRow>
        </SettingsGroup>
      )}

      <SettingsGroup title="Agents" isLight={isLight}>
        <SettingsRow
          title="Auto-start agents"
          isLight={isLight}
          control={<Switch checked={toggles.autoStart.on} onChange={toggles.autoStart.toggle} label="Auto-start agents" />}
        />
        <SettingsRow
          title="Auto-approve permissions"
          hint="Skip prompts for folders and commands"
          isLight={isLight}
          control={<Switch checked={toggles.autoApprove.on} onChange={toggles.autoApprove.toggle} label="Auto-approve permissions" />}
        />
      </SettingsGroup>

      <SettingsGroup title="Interface" isLight={isLight}>
        <SettingsRow
          title="Interface sounds"
          hint="Chime when an agent finishes"
          isLight={isLight}
          control={<Switch checked={toggles.sounds.on} onChange={toggles.sounds.toggle} label="Interface sounds" />}
        />
        <SettingsRow
          title="Project favicons"
          hint="Show each app's icon instead of a folder"
          isLight={isLight}
          control={<Switch checked={toggles.favicons.on} onChange={toggles.favicons.toggle} label="Project favicons" />}
        />
        <SettingsRow
          title="Open chats in full screen"
          hint="Chats fill the window instead of floating over the wallpaper"
          isLight={isLight}
          control={<Switch checked={toggles.chatsFullscreen.on} onChange={toggles.chatsFullscreen.toggle} label="Open chats in full screen" />}
        />
      </SettingsGroup>

      <SettingsGroup title="Recordings" isLight={isLight}>
        <SettingsRow
          title="Save location"
          hint={shortenHomePath(recordingsDir || defaultRecordingsDir)}
          hintTitle={recordingsDir || defaultRecordingsDir}
          isLight={isLight}
          control={
            <div className="flex items-center gap-1.5 shrink-0">
              {isCustomRecordingsDir && (
                <Button
                  onClick={() => void resetRecordingsDir()}
                  tone="muted"
                  className="text-[11.5px] font-medium tracking-tight px-1.5"
                >
                  Reset
                </Button>
              )}
              <IconButton
                title="Open folder"
                aria-label="Open folder"
                onClick={() => void openRecordingsDir()}
                size={26}
                variant="ghost"
                tone="muted"
              >
                <FolderOpen size={14} strokeWidth={1.9} />
              </IconButton>
              <Button
                onClick={() => void chooseRecordingsDir()}
                variant="soft"
                tone="normal"
                className="h-[26px] px-3 rounded-full text-[11.5px] font-medium shrink-0"
              >
                Change
              </Button>
            </div>
          }
        >
          {recordingsError && (
            <span className="text-[11px] leading-snug text-rose-400">{recordingsError}</span>
          )}
        </SettingsRow>
      </SettingsGroup>

      <SettingsGroup title="Startup and system" isLight={isLight}>
        <BackgroundRows isLight={isLight} />
        <SettingsRow
          title="Launch maximized"
          hint="Fills the screen without hiding the taskbar. Applies on next start"
          isLight={isLight}
          control={
            <Switch
              checked={launchFullscreen}
              onChange={() => {
                const next = !launchFullscreen;
                setLaunchFullscreen(next);
                void SetUserPreference('launch_fullscreen', next ? 'true' : 'false');
              }}
              label="Launch maximized"
            />
          }
        />
        <SettingsRow
          title="Reopen open chats on startup"
          hint="Restore the chat tabs you left open when closing Orchestrator"
          isLight={isLight}
          control={
            <Switch
              checked={restoreOpenChats}
              onChange={() => {
                const next = !restoreOpenChats;
                setRestoreOpenChats(next);
                void SetUserPreference('restore_open_chats', next ? 'true' : 'false');
              }}
              label="Reopen open chats on startup"
            />
          }
        />
        <SettingsRow
          title="GPU acceleration"
          hint={gpuChanged ? 'Restart Orchestrator to apply' : 'Turn off if the window crashes or flickers'}
          isLight={isLight}
          control={
            <Switch
              checked={gpu}
              onChange={() => {
                const next = !gpu;
                setGpu(next);
                setGpuChanged(true);
                void SetUserPreference('disable_gpu_acceleration', next ? 'false' : 'true');
              }}
              label="GPU acceleration"
            />
          }
        />
        {onOpenOnboarding && (
          <SettingsRow
            title="Welcome guide"
            isLight={isLight}
            control={
              <Button
                onClick={onOpenOnboarding}
                variant="soft"
                tone="normal"
                className="h-[26px] px-3 rounded-full text-[11.5px] font-medium shrink-0"
              >
                Show
              </Button>
            }
          />
        )}
      </SettingsGroup>
    </div>
  );
}

export function WallpaperPicker({ wallpaper, isLight, columns = 3 }: { wallpaper: WallpaperState; isLight: boolean; columns?: number }) {
  return (
    <div className="flex flex-col gap-2">
      <SectionLabel
        isLight={isLight}
        action={
          <Button
            onClick={() => void wallpaper.upload()}
            disabled={wallpaper.uploading}
            tone="muted"
            className="text-[11.5px] font-medium tracking-tight disabled:opacity-50"
          >
            {wallpaper.uploading ? 'Uploading…' : 'Upload'}
          </Button>
        }
      >
        Wallpaper
      </SectionLabel>
      {wallpaper.error && (
        <div className="px-3 py-2 rounded-[10px] bg-amber-500/10 text-[11px] text-amber-100/90">{wallpaper.error}</div>
      )}
      <div className={`flex items-center gap-3 px-1 pb-1 text-[12px] ${isLight ? 'text-black/70' : 'text-white/70'}`}>
        <span className="font-medium shrink-0">{isLight ? 'Fade' : 'Dim'}</span>
        <Slider value={wallpaper.dim} onChange={wallpaper.setDim} label="Wallpaper dimming" className="flex-1" />
        <span className="w-9 text-right tabular-nums">{wallpaper.dim}%</span>
      </div>
      <div className="grid gap-3 p-1" style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}>
        {wallpaper.wallpapers.map((item) => {
          const selected = wallpaper.selected?.id === item.id;
          return (
            <div key={item.id} className="relative group">
              <Button
                title={item.label}
                onClick={() => wallpaper.select(item.id)}
                className={`block w-full aspect-[16/10] rounded-[16px] overflow-hidden outline-2 outline-offset-2 ${selected ? (isLight ? 'outline-black/70' : 'outline-white/80') : 'outline-transparent'}`}
              >
                <img src={item.url} alt={item.label} loading="lazy" draggable={false} className="w-full h-full object-cover" />
              </Button>
              {isCustom(item.id) && (
                <IconButton
                  title="Remove"
                  onClick={() => wallpaper.remove(item.id)}
                  size={18}
                  variant="float"
                  tone="inherit"
                  className="absolute top-1 right-1 opacity-0 group-hover:opacity-100"
                >
                  <MaterialIcon name="close" className="text-[12px] text-white"/>
                </IconButton>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function FontPicker({ isLight }: { isLight: boolean }) {
  const [choice, setChoice] = useState(currentFontChoice);
  const [custom, setCustom] = useState<string[]>([]);
  const [available, setAvailable] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const uploadingRef = useRef(false);

  const refresh = async () => {
    const faces = await storedFaces();
    const presetFamilies = new Set(FONT_PRESETS.map((p) => p.family));
    setCustom([...new Set(faces.map((f) => f.family))].filter((family) => !presetFamilies.has(family)));
    await document.fonts.ready;
    setAvailable({ Matter: isFontAvailable('Matter') });
  };

  useEffect(() => {
    for (const preset of FONT_PRESETS) loadFontCss(preset.css);
    void refresh();
  }, []);

  const pick = (next: string) => {
    applyFont(next);
    setChoice(next);
  };

  const pickFonts = async () => {
    if (uploadingRef.current) return;
    uploadingRef.current = true;
    setUploading(true);
    setError(null);
    try {
      const picked = await ChooseFontFiles();
      if (!picked?.length) return;
      const files = picked.map((item) => {
        const binary = atob(item.dataBase64);
        const bytes = new Uint8Array(binary.length);
        for (let i = 0; i < binary.length; i += 1) {
          bytes[i] = binary.charCodeAt(i);
        }
        return new File([bytes], item.name);
      });
      const families = await addFontFiles(files);
      if (families.length === 0) {
        setError('Choose .ttf, .otf or .woff2 files');
        return;
      }
      await refresh();
      const family = families[0];
      const preset = FONT_PRESETS.find((p) => p.family === family);
      pick(preset ? preset.id : `custom:${family}`);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      uploadingRef.current = false;
      setUploading(false);
    }
  };

  const tile = (active: boolean) =>
    `relative h-[76px] rounded-[16px] flex flex-col items-start justify-between p-3 text-left transition-all duration-150 cursor-pointer active:scale-[0.97] ${
      active
        ? isLight
          ? 'bg-black/[0.09] ring-1 ring-black/15'
          : 'bg-white/[0.12] ring-1 ring-white/20'
        : isLight
          ? 'bg-black/[0.035] hover:bg-black/[0.06]'
          : 'bg-white/[0.04] hover:bg-white/[0.07]'
    }`;
  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const sub = isLight ? 'text-black/45' : 'text-white/40';

  return (
    <div className="flex flex-col gap-2">
      <SectionLabel
        isLight={isLight}
        action={
          <Button
            onClick={() => void pickFonts()}
            disabled={uploading}
            tone="muted"
            className="text-[11.5px] font-medium tracking-tight disabled:opacity-50"
          >
            {uploading ? 'Uploading…' : 'Upload font'}
          </Button>
        }
      >
        Font
      </SectionLabel>
      <div className="grid grid-cols-3 gap-2">
        {FONT_PRESETS.map((preset) => {
          const missing = preset.id === 'matter' && available.Matter === false;
          return (
            <Button
              key={preset.id}
              onClick={() => (missing ? void pickFonts() : pick(preset.id))}
              variant="soft"
              selected={choice === preset.id}
              className="relative h-[76px] rounded-[16px] flex flex-col items-start justify-between p-3 text-left"
            >
              <span className={`text-[22px] leading-none tracking-tight ${missing ? sub : fg}`} style={{ fontFamily: fontStack(preset.family) }}>
                Aa
              </span>
              <span className="flex flex-col min-w-0">
                <span className={`text-[11.5px] font-medium tracking-tight truncate ${fg}`}>{preset.label}</span>
                {missing && <span className={`text-[10px] tracking-tight ${sub}`}>Upload its files</span>}
              </span>
            </Button>
          );
        })}
        {custom.map((family) => (
          <div key={family} className="relative group">
            <Button onClick={() => pick(`custom:${family}`)} variant="soft" selected={choice === `custom:${family}`} className="w-full relative h-[76px] rounded-[16px] flex flex-col items-start justify-between p-3 text-left">
              <span className={`text-[22px] leading-none tracking-tight ${fg}`} style={{ fontFamily: fontStack(family) }}>
                Aa
              </span>
              <span className={`text-[11.5px] font-medium tracking-tight truncate ${fg}`}>{family}</span>
            </Button>
            <IconButton
              title="Remove font"
              onClick={() => {
                void removeFamily(family).then(() => {
                  if (choice === `custom:${family}`) pick('geist');
                  void refresh();
                });
              }}
              size={20}
              variant="float"
              tone="strong"
              className="absolute top-1.5 right-1.5 opacity-0 group-hover:opacity-100"
            >
              <MaterialIcon name="close" className="text-[12px]"/>
            </IconButton>
          </div>
        ))}
      </div>
      {error && <span className="text-[11px] text-red-300/90">{error}</span>}
    </div>
  );
}

export function AppIconPicker({ isLight }: { isLight: boolean }) {
  const [current, setCurrent] = useState(DEFAULT_APP_ICON);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    GetAppIcon()
      .then((id) => setCurrent(id || DEFAULT_APP_ICON))
      .catch(() => undefined);
  }, []);

  const choose = (id: string) => {
    const previous = current;
    setCurrent(id);
    setError(null);
    SetAppIcon(id).catch((cause) => {
      setCurrent(previous);
      setError(cause instanceof Error ? cause.message : String(cause));
    });
  };

  return (
    <div className="flex flex-col gap-2">
      <SectionLabel isLight={isLight}>App icon</SectionLabel>
      <div className="grid grid-cols-6 gap-2">
        {APP_ICONS.map((icon) => {
          const active = icon.id === current;
          return (
            <Button
              key={icon.id}
              title={icon.label}
              aria-label={icon.label}
              aria-pressed={active}
              onClick={() => choose(icon.id)}
              variant={active ? 'plain' : 'ghost'}
              className="aspect-square rounded-[16px] p-1.5"
            >
              <img src={icon.src} alt="" draggable={false} className="w-full h-full object-contain" />
            </Button>
          );
        })}
      </div>
      <span className={`px-1 text-[11px] tracking-tight leading-snug ${isLight ? 'text-black/45' : 'text-white/40'}`}>
        Applies instantly to the window, taskbar, desktop and Start menu.
      </span>
      {error && <span className="px-1 text-[11px] text-red-300/90">{error}</span>}
    </div>
  );
}
