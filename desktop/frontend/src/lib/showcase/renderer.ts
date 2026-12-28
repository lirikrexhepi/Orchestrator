import { ArrayBufferTarget, Muxer } from 'mp4-muxer';
import { BUILT_IN } from '../../components/sidebar/wallpapers';
import { renderShowcaseFrame } from './compositor';
import { BACKGROUND_PRESETS } from './presets';
import { buildShowcaseTimeline, clamp } from './timeline';
import type { ShowcaseBackgroundId, ShowcaseManifest, ShowcaseQuality } from './types';

export interface ShowcaseRenderOutput {
  buffer: ArrayBuffer;
  durationMs: number;
  outputFrames: number;
  width: number;
  height: number;
  fps: number;
}

const H264_CODECS = ['avc1.640033', 'avc1.64002a', 'avc1.4d0028', 'avc1.42001f'];
const HW_PREFS: HardwareAcceleration[] = ['prefer-hardware', 'no-preference', 'prefer-software'];

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

function computeTargetBitrate(
  width: number,
  height: number,
  fps: number,
  quality?: ShowcaseQuality,
): number {
  let base: number;
  switch (quality) {
    case 'compact':
      base = fps >= 60 ? 2_200_000 : 1_600_000;
      break;
    case 'high':
      base = fps >= 60 ? 6_500_000 : 4_500_000;
      break;
    default:
      base = fps >= 60 ? 3_800_000 : 2_600_000;
      break;
  }
  const areaScale = clamp((width * height) / (1920 * 1008), 0.35, 1.35);
  return Math.max(800_000, Math.round(base * areaScale));
}

async function selectH264Config(
  width: number,
  height: number,
  fps: number,
  bitrate: number,
): Promise<VideoEncoderConfig> {
  if (typeof VideoEncoder === 'undefined' || typeof VideoFrame === 'undefined') {
    throw new Error('WebCodecs VideoEncoder is not available in this browser environment');
  }
  const bitrateModes: Array<'variable' | undefined> = ['variable', undefined];
  for (const bitrateMode of bitrateModes) {
    for (const hardwareAcceleration of HW_PREFS) {
      for (const codec of H264_CODECS) {
        const cfg: VideoEncoderConfig = {
          codec,
          width,
          height,
          framerate: fps,
          bitrate,
          hardwareAcceleration,
          avc: { format: 'avc' },
          ...(bitrateMode ? { bitrateMode } : {}),
        };
        try {
          const support = await VideoEncoder.isConfigSupported(cfg);
          if (support.supported) {
            return support.config ?? cfg;
          }
        } catch {
          // try next profile
        }
      }
    }
  }
  throw new Error('No supported H.264 WebCodecs encoder profile found');
}

async function loadBackgroundBitmap(
  bgId: ShowcaseBackgroundId,
): Promise<{ bitmap: ImageBitmap | null; width: number; height: number }> {
  const preset = BACKGROUND_PRESETS[bgId];
  if (!preset?.wallpaperId) {
    return { bitmap: null, width: 0, height: 0 };
  }
  const wp = BUILT_IN.find((w) => w.id === preset.wallpaperId);
  if (!wp?.url) {
    return { bitmap: null, width: 0, height: 0 };
  }
  try {
    const res = await fetch(wp.url);
    if (!res.ok) return { bitmap: null, width: 0, height: 0 };
    const blob = await res.blob();
    const bitmap = await createImageBitmap(blob);
    return { bitmap, width: bitmap.width, height: bitmap.height };
  } catch {
    return { bitmap: null, width: 0, height: 0 };
  }
}

class FrameBitmapCache {
  private readonly maxEntries = 3;
  private readonly map = new Map<string, ImageBitmap>();
  private readonly frameBaseUrl: string;

  constructor(frameBaseUrl: string) {
    this.frameBaseUrl = frameBaseUrl;
  }

  async get(file: string): Promise<ImageBitmap> {
    const cached = this.map.get(file);
    if (cached) {
      this.map.delete(file);
      this.map.set(file, cached);
      return cached;
    }
    const url = `${this.frameBaseUrl}&file=${encodeURIComponent(file)}`;
    const res = await fetch(url);
    if (!res.ok) {
      throw new Error(`Failed to fetch recorded frame ${file}: HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const bitmap = await createImageBitmap(blob);
    this.map.set(file, bitmap);
    if (this.map.size > this.maxEntries) {
      const oldestKey = this.map.keys().next().value;
      if (oldestKey !== undefined) {
        const oldest = this.map.get(oldestKey);
        this.map.delete(oldestKey);
        oldest?.close();
      }
    }
    return bitmap;
  }

  closeAll(): void {
    for (const bmp of this.map.values()) {
      bmp.close();
    }
    this.map.clear();
  }
}

export async function renderShowcaseVideo(manifest: ShowcaseManifest): Promise<ShowcaseRenderOutput> {
  if (!manifest.frames || manifest.frames.length === 0) {
    throw new Error('Cannot render showcase video without captured frames');
  }

  const timeline = buildShowcaseTimeline(manifest);
  const { width, height, fps, totalFrames, totalDurationMs } = timeline;
  const bitrate = computeTargetBitrate(width, height, fps, manifest.options.quality);
  const encoderConfig = await selectH264Config(width, height, fps, bitrate);

  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new Error('Failed to acquire 2D canvas context for showcase rendering');
  }

  const bg = await loadBackgroundBitmap(manifest.options.background);
  const cache = new FrameBitmapCache(manifest.frameBaseUrl);
  const target = new ArrayBufferTarget();
  const muxer = new Muxer({
    target,
    video: {
      codec: 'avc',
      width,
      height,
    },
    fastStart: 'in-memory',
    firstTimestampBehavior: 'offset',
  });

  let encodeError: Error | null = null;
  const encoder = new VideoEncoder({
    output: (chunk, meta) => {
      muxer.addVideoChunk(chunk, meta);
    },
    error: (err) => {
      encodeError = err instanceof Error ? err : new Error(String(err));
    },
  });

  try {
    encoder.configure(encoderConfig);
    const frameDurationUs = Math.round(1_000_000 / fps);
    const keyInterval = fps * 4;

    for (let i = 0; i < totalFrames; i++) {
      if (encodeError) throw encodeError;
      const outMs = (i * 1000) / fps;
      const state = timeline.sample(outMs);
      const bmp = await cache.get(state.frame.file);

      renderShowcaseFrame(
        ctx,
        width,
        height,
        manifest.options,
        bmp,
        bmp.width,
        bmp.height,
        state,
        bg.bitmap,
        bg.width,
        bg.height,
      );

      const videoFrame = new VideoFrame(canvas, {
        timestamp: Math.round((i * 1_000_000) / fps),
        duration: frameDurationUs,
      });
      encoder.encode(videoFrame, { keyFrame: i % keyInterval === 0 });
      videoFrame.close();

      while (encoder.encodeQueueSize > 8) {
        if (encodeError) throw encodeError;
        await sleep(4);
      }
      if (i % 12 === 11) {
        await sleep(0);
      }
    }

    if (encodeError) throw encodeError;
    await encoder.flush();
    if (encodeError) throw encodeError;
    muxer.finalize();

    return {
      buffer: target.buffer,
      durationMs: Math.round(totalDurationMs),
      outputFrames: totalFrames,
      width,
      height,
      fps,
    };
  } finally {
    if (encoder.state !== 'closed') {
      try {
        encoder.close();
      } catch {
        // ignore close error
      }
    }
    cache.closeAll();
    bg.bitmap?.close();
  }
}
