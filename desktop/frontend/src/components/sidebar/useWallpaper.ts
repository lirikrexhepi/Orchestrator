import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ChooseWallpaper,
  DeleteCustomWallpaper,
  GetWallpaperConfig,
  ImportCustomWallpaper,
  SelectWallpaper,
  SetWallpaperDim,
} from '../../../wailsjs/go/main/App';
import { BUILT_IN, Wallpaper, isCustom } from './wallpapers';

const SELECTED_KEY = 'composer:wallpaper';
const CUSTOM_KEY = 'composer:wallpapers:custom';
const DIM_KEY = 'composer:wallpaper:dim';
const DIM = 74;
const DIM_SAVE_DEBOUNCE_MS = 150;

export interface WallpaperState {
  wallpapers: Wallpaper[];
  selected: Wallpaper | null;
  error: string | null;
  uploading: boolean;
  dim: number;
  setDim: (value: number) => void;
  select: (id: string) => void;
  upload: () => Promise<void>;
  remove: (id: string) => void;
}

function clampDim(value: number): number {
  return Math.min(100, Math.max(0, Math.round(value)));
}

function readCachedDim(): { value: number; present: boolean } {
  try {
    const raw = localStorage.getItem(DIM_KEY);
    if (!raw) return { value: DIM, present: false };
    const parsed = JSON.parse(raw) as number | Record<string, number> | null;
    const saved = typeof parsed === 'number' ? parsed : parsed?.dark ?? parsed?.glass;
    if (typeof saved === 'number' && Number.isFinite(saved)) {
      return { value: clampDim(saved), present: true };
    }
    return { value: DIM, present: false };
  } catch {
    return { value: DIM, present: false };
  }
}

function readLegacyCustom(): Wallpaper[] {
  try {
    const raw = localStorage.getItem(CUSTOM_KEY);
    const parsed = raw ? (JSON.parse(raw) as Wallpaper[]) : [];
    return Array.isArray(parsed) ? parsed.filter((item) => item?.id && item?.url) : [];
  } catch {
    return [];
  }
}

function writeCachedSelected(id: string) {
  try {
    localStorage.setItem(SELECTED_KEY, id);
  } catch {
    // Cache hint only; SQLite is authoritative.
  }
}

function writeCachedDim(value: number) {
  try {
    localStorage.setItem(DIM_KEY, JSON.stringify(value));
  } catch {
    // Cache hint only; SQLite is authoritative.
  }
}

export function useWallpaper(): WallpaperState {
  const [selectedId, setSelectedId] = useState<string>(
    () => localStorage.getItem(SELECTED_KEY) || BUILT_IN[0]?.id || '',
  );
  const [custom, setCustom] = useState<Wallpaper[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [dim, storeDim] = useState(() => readCachedDim().value);

  const uploadingRef = useRef(false);
  const dimTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingDimRef = useRef<number | null>(null);

  useEffect(() => {
    let cancelled = false;

    const load = async () => {
      try {
        const cfg = await GetWallpaperConfig();
        let nextCustom: Wallpaper[] = Array.isArray(cfg?.custom)
          ? cfg.custom.map((item) => ({ id: item.id, label: item.label, url: item.url }))
          : [];

        const legacy = readLegacyCustom();
        if (legacy.length > 0) {
          const existingIds = new Set(nextCustom.map((item) => item.id));
          let allMigrated = true;
          const migrated: Wallpaper[] = [];
          for (const item of legacy) {
            if (existingIds.has(item.id)) continue;
            try {
              const saved = await ImportCustomWallpaper(item.id, item.label || 'Custom', item.url);
              if (saved?.id) {
                existingIds.add(saved.id);
                migrated.push({ id: saved.id, label: saved.label, url: saved.url });
              } else {
                allMigrated = false;
              }
            } catch {
              allMigrated = false;
            }
          }
          if (migrated.length > 0) {
            nextCustom = [...nextCustom, ...migrated];
          }
          if (allMigrated) {
            try {
              localStorage.removeItem(CUSTOM_KEY);
            } catch {
              // ignore storage errors
            }
          }
        }

        if (cancelled) return;
        setCustom(nextCustom);

        const allIDs = new Set([...BUILT_IN.map((w) => w.id), ...nextCustom.map((w) => w.id)]);
        const cachedSelected = (() => {
          try {
            return localStorage.getItem(SELECTED_KEY) || '';
          } catch {
            return '';
          }
        })();
        const serverSelected = cfg?.selectedId || '';
        const resolvedSelected =
          serverSelected && allIDs.has(serverSelected)
            ? serverSelected
            : cachedSelected && allIDs.has(cachedSelected)
              ? cachedSelected
              : BUILT_IN[0]?.id || '';

        if (resolvedSelected) {
          setSelectedId(resolvedSelected);
          writeCachedSelected(resolvedSelected);
          if (!serverSelected && resolvedSelected === cachedSelected) {
            void SelectWallpaper(resolvedSelected).catch(() => undefined);
          }
        }

        if (cfg?.hasDim) {
          const clamped = clampDim(cfg.dim);
          storeDim(clamped);
          writeCachedDim(clamped);
        } else {
          const cached = readCachedDim();
          if (cached.present) {
            void SetWallpaperDim(cached.value).catch(() => undefined);
          }
        }
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : String(cause));
        }
      } finally {
        if (!cancelled) {
          setLoaded(true);
        }
      }
    };

    void load();
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    return () => {
      if (dimTimerRef.current !== null) {
        clearTimeout(dimTimerRef.current);
        dimTimerRef.current = null;
      }
      if (pendingDimRef.current !== null) {
        const value = pendingDimRef.current;
        pendingDimRef.current = null;
        void SetWallpaperDim(value).catch(() => undefined);
      }
    };
  }, []);

  const setDim = useCallback((value: number) => {
    const clamped = clampDim(value);
    storeDim(clamped);
    writeCachedDim(clamped);
    pendingDimRef.current = clamped;
    if (dimTimerRef.current !== null) {
      clearTimeout(dimTimerRef.current);
    }
    dimTimerRef.current = setTimeout(() => {
      dimTimerRef.current = null;
      const toSave = pendingDimRef.current;
      pendingDimRef.current = null;
      if (toSave !== null) {
        void SetWallpaperDim(toSave).catch((cause) => {
          setError(cause instanceof Error ? cause.message : String(cause));
        });
      }
    }, DIM_SAVE_DEBOUNCE_MS);
  }, []);

  const wallpapers = [...BUILT_IN, ...custom];
  const matched = wallpapers.find((item) => item.id === selectedId);
  const selected =
    matched ??
    (!loaded && isCustom(selectedId)
      ? { id: selectedId, label: 'Custom', url: `/user-wallpapers/${encodeURIComponent(selectedId)}` }
      : wallpapers[0] ?? null);

  const upload = useCallback(async () => {
    if (uploadingRef.current) return;
    uploadingRef.current = true;
    setUploading(true);
    setError(null);
    try {
      const saved = await ChooseWallpaper();
      if (!saved?.id) return;
      const entry: Wallpaper = { id: saved.id, label: saved.label, url: saved.url };
      setCustom((prev) => [...prev.filter((item) => item.id !== entry.id), entry]);
      setSelectedId(entry.id);
      writeCachedSelected(entry.id);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      uploadingRef.current = false;
      setUploading(false);
    }
  }, []);

  const remove = useCallback(
    (id: string) => {
      if (!isCustom(id)) return;
      setError(null);
      setCustom((prev) => prev.filter((item) => item.id !== id));
      if (selectedId === id) {
        const fallback = BUILT_IN[0]?.id ?? '';
        setSelectedId(fallback);
        writeCachedSelected(fallback);
        void SelectWallpaper(fallback).catch(() => undefined);
      }
      void DeleteCustomWallpaper(id).catch((cause) => {
        setError(cause instanceof Error ? cause.message : String(cause));
      });
    },
    [selectedId],
  );

  const select = useCallback((id: string) => {
    setError(null);
    setSelectedId(id);
    writeCachedSelected(id);
    void SelectWallpaper(id).catch((cause) => {
      setError(cause instanceof Error ? cause.message : String(cause));
    });
  }, []);

  return { wallpapers, selected, error, uploading, dim, setDim, select, upload, remove };
}
