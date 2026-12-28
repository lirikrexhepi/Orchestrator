import type { ShowcaseBackgroundId, ShowcaseFrameStyle } from './types.ts';

export interface BackgroundPreset {
  id: ShowcaseBackgroundId;
  label: string;
  wallpaperId?: string;
  gradientStops: [string, string, string];
  vignetteAlpha: number;
}

export const BACKGROUND_PRESETS: Record<ShowcaseBackgroundId, BackgroundPreset> = {
  'night-dune': {
    id: 'night-dune',
    label: 'Night Dune',
    wallpaperId: 'builtin-4',
    gradientStops: ['#283655', '#172033', '#0b0e16'],
    vignetteAlpha: 0.24,
  },
  dune: {
    id: 'dune',
    label: 'Golden Dune',
    wallpaperId: 'builtin-5',
    gradientStops: ['#8a623c', '#3c291f', '#15100e'],
    vignetteAlpha: 0.22,
  },
  silk: {
    id: 'silk',
    label: 'Metallic Silk',
    wallpaperId: 'builtin-6',
    gradientStops: ['#2d333d', '#15181e', '#08090c'],
    vignetteAlpha: 0.2,
  },
  twilight: {
    id: 'twilight',
    label: 'Twilight',
    wallpaperId: 'builtin-2',
    gradientStops: ['#3d3d64', '#26233d', '#12121f'],
    vignetteAlpha: 0.22,
  },
  canyon: {
    id: 'canyon',
    label: 'Canyon',
    wallpaperId: 'builtin-3',
    gradientStops: ['#2c3e52', '#2f221b', '#0f0c0a'],
    vignetteAlpha: 0.24,
  },
  sierra: {
    id: 'sierra',
    label: 'Sierra',
    wallpaperId: 'builtin-1',
    gradientStops: ['#55405e', '#4b2d2b', '#171113'],
    vignetteAlpha: 0.22,
  },
  studio: {
    id: 'studio',
    label: 'Studio Dark',
    gradientStops: ['#22252e', '#14161b', '#0a0b0e'],
    vignetteAlpha: 0.26,
  },
  obsidian: {
    id: 'obsidian',
    label: 'Obsidian',
    gradientStops: ['#262830', '#111216', '#070709'],
    vignetteAlpha: 0.3,
  },
  light: {
    id: 'light',
    label: 'Studio Light',
    gradientStops: ['#f6f7fa', '#e8ebf2', '#d7dce7'],
    vignetteAlpha: 0.06,
  },
};

export interface FrameStyleConfig {
  id: ShowcaseFrameStyle;
  titleBarHeight: number;
  cornerRadius: number;
  paddingRatio: number;
  chromeBg: string;
  chromeBorder: string;
  urlBg: string;
  urlText: string;
  isLight: boolean;
}

export const FRAME_STYLES: Record<ShowcaseFrameStyle, FrameStyleConfig> = {
  macos: {
    id: 'macos',
    titleBarHeight: 40,
    cornerRadius: 16,
    paddingRatio: 0.065,
    chromeBg: '#1c1d22',
    chromeBorder: 'rgba(255, 255, 255, 0.11)',
    urlBg: 'rgba(255, 255, 255, 0.08)',
    urlText: 'rgba(255, 255, 255, 0.78)',
    isLight: false,
  },
  'macos-light': {
    id: 'macos-light',
    titleBarHeight: 40,
    cornerRadius: 16,
    paddingRatio: 0.065,
    chromeBg: '#eceef2',
    chromeBorder: 'rgba(0, 0, 0, 0.10)',
    urlBg: 'rgba(0, 0, 0, 0.06)',
    urlText: 'rgba(20, 20, 24, 0.76)',
    isLight: true,
  },
  minimal: {
    id: 'minimal',
    titleBarHeight: 0,
    cornerRadius: 16,
    paddingRatio: 0.065,
    chromeBg: '#0b0b0d',
    chromeBorder: 'rgba(255, 255, 255, 0.12)',
    urlBg: 'transparent',
    urlText: 'transparent',
    isLight: false,
  },
  none: {
    id: 'none',
    titleBarHeight: 0,
    cornerRadius: 0,
    paddingRatio: 0,
    chromeBg: '#0b0b0d',
    chromeBorder: 'transparent',
    urlBg: 'transparent',
    urlText: 'transparent',
    isLight: false,
  },
};

export function formatDisplayUrl(rawUrl: string): string {
  const trimmed = (rawUrl || '').trim();
  if (!trimmed || trimmed === 'about:blank') return 'New Tab';
  let display = trimmed
    .replace(/^https?:\/\//i, '')
    .replace(/^www\./i, '')
    .replace(/\/+$/, '');
  if (!display) return 'New Tab';
  if (display.length > 56) {
    display = display.slice(0, 53).trimEnd() + '…';
  }
  return display;
}
