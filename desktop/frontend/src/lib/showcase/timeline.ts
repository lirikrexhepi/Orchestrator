import type {
  CameraState,
  CaptionState,
  ClickRipple,
  CursorState,
  CursorWaypoint,
  RecordedAction,
  RecordedFrame,
  ShowcaseManifest,
  ShowcaseSampleState,
  TimeSegment,
  ZoomKeyframe,
  ZoomRegion,
} from './types.ts';

export const INTRO_CARD_DURATION_MS = 1200;
export const INTRO_CROSSFADE_MS = 350;
const MIN_CONTENT_DURATION_MS = 1500;
const LEADING_IDLE_CAP_MS = 600;
const TRAILING_DWELL_MS = 800;
const DEAD_GAP_THRESHOLD_MS = 650;
const DEAD_GAP_KEEP_HEAD_MS = 350;
const DEAD_GAP_KEEP_TAIL_MS = 150;
const DEAD_GAP_COMPRESSED_MS = 200;

const ZOOM_ENTER_BEFORE_MS = 380;
const ZOOM_EASE_IN_MS = 520;
const ZOOM_DWELL_AFTER_MS = 750;
const ZOOM_EASE_OUT_MS = 550;
const ZOOM_MERGE_GAP_MS = 1800;

const CURSOR_GLIDE_MS = 340;
const CURSOR_CLICK_DIP_MS = 240;
const RIPPLE_DURATION_MS = 460;

export function clamp(v: number, min: number, max: number): number {
  if (v < min) return min;
  if (v > max) return max;
  return v;
}

export function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

export function easeOutCubic(t: number): number {
  const u = clamp(t, 0, 1);
  return 1 - (1 - u) ** 3;
}

export function easeInOutCubic(t: number): number {
  const u = clamp(t, 0, 1);
  return u < 0.5 ? 4 * u * u * u : 1 - (-2 * u + 2) ** 3 / 2;
}

export function easeInOutQuint(t: number): number {
  const u = clamp(t, 0, 1);
  return u < 0.5 ? 16 * u ** 5 : 1 - (-2 * u + 2) ** 5 / 2;
}

interface Interval {
  start: number;
  end: number;
}

function mergeIntervals(intervals: Interval[]): Interval[] {
  if (intervals.length === 0) return [];
  const sorted = [...intervals].sort((a, b) => a.start - b.start || a.end - b.end);
  const merged: Interval[] = [{ ...sorted[0] }];
  for (let i = 1; i < sorted.length; i++) {
    const cur = sorted[i];
    const prev = merged[merged.length - 1];
    if (cur.start <= prev.end) {
      prev.end = Math.max(prev.end, cur.end);
    } else {
      merged.push({ ...cur });
    }
  }
  return merged;
}

export interface TimeMap {
  segments: TimeSegment[];
  contentDurationMs: number;
  mapRawToOut: (rawMs: number) => number;
  mapOutToRaw: (outMs: number) => number;
}

export function buildTimeMap(
  frames: RecordedFrame[],
  actions: RecordedAction[],
  rawDurationMs: number,
  trimDeadTime: boolean,
): TimeMap {
  const lastFrameMs = frames.length > 0 ? frames[frames.length - 1].timeMs : 0;
  const maxRaw = Math.max(rawDurationMs, lastFrameMs, 100);

  if (!trimDeadTime) {
    const outEnd = Math.max(maxRaw, MIN_CONTENT_DURATION_MS);
    const segments: TimeSegment[] = [
      { rawStartMs: 0, rawEndMs: maxRaw, outStartMs: 0, outEndMs: maxRaw, speed: 1 },
    ];
    if (outEnd > maxRaw) {
      segments.push({
        rawStartMs: maxRaw,
        rawEndMs: maxRaw,
        outStartMs: maxRaw,
        outEndMs: outEnd,
        speed: 0,
      });
    }
    return createTimeMapFromSegments(segments, outEnd);
  }

  const active: Interval[] = [];
  let activeDragStart: number | null = null;

  for (const act of actions) {
    const t = clamp(act.timeMs, 0, maxRaw);
    switch (act.kind) {
      case 'click':
        active.push({ start: clamp(t - 150, 0, maxRaw), end: clamp(t + 650, 0, maxRaw) });
        break;
      case 'type':
        active.push({ start: clamp(t - 120, 0, maxRaw), end: clamp(t + 550, 0, maxRaw) });
        break;
      case 'drag_start':
        activeDragStart = t;
        active.push({ start: clamp(t - 120, 0, maxRaw), end: clamp(t + 500, 0, maxRaw) });
        break;
      case 'drag_move':
        if (activeDragStart !== null) {
          active.push({ start: clamp(activeDragStart, 0, maxRaw), end: clamp(t + 300, 0, maxRaw) });
        } else {
          active.push({ start: clamp(t - 80, 0, maxRaw), end: clamp(t + 300, 0, maxRaw) });
        }
        break;
      case 'drag_end':
        if (activeDragStart !== null) {
          active.push({ start: clamp(activeDragStart, 0, maxRaw), end: clamp(t + 500, 0, maxRaw) });
          activeDragStart = null;
        } else {
          active.push({ start: clamp(t - 100, 0, maxRaw), end: clamp(t + 500, 0, maxRaw) });
        }
        break;
      case 'wheel':
        active.push({ start: clamp(t - 100, 0, maxRaw), end: clamp(t + 450, 0, maxRaw) });
        break;
      case 'navigate':
        active.push({ start: clamp(t - 100, 0, maxRaw), end: clamp(t + 900, 0, maxRaw) });
        break;
      case 'move':
        active.push({ start: clamp(t - 80, 0, maxRaw), end: clamp(t + 300, 0, maxRaw) });
        break;
      case 'key':
        active.push({ start: clamp(t - 100, 0, maxRaw), end: clamp(t + 450, 0, maxRaw) });
        break;
      default:
        break;
    }
  }

  for (let i = 1; i < frames.length; i++) {
    const dt = frames[i].timeMs - frames[i - 1].timeMs;
    if (dt > 0 && dt < 400) {
      active.push({
        start: clamp(frames[i - 1].timeMs, 0, maxRaw),
        end: clamp(frames[i].timeMs, 0, maxRaw),
      });
    }
  }

  const merged = mergeIntervals(active);
  if (merged.length === 0) {
    const keep = Math.min(maxRaw, Math.max(MIN_CONTENT_DURATION_MS, 2500));
    const segments: TimeSegment[] = [
      { rawStartMs: 0, rawEndMs: maxRaw, outStartMs: 0, outEndMs: keep, speed: maxRaw / keep },
    ];
    return createTimeMapFromSegments(segments, keep);
  }

  const segments: TimeSegment[] = [];
  let cursorRaw = 0;
  let cursorOut = 0;

  const pushSegment = (rawStartMs: number, rawEndMs: number, outDurMs: number) => {
    const rLen = rawEndMs - rawStartMs;
    if (rLen <= 0 || outDurMs <= 0) return;
    segments.push({
      rawStartMs,
      rawEndMs,
      outStartMs: cursorOut,
      outEndMs: cursorOut + outDurMs,
      speed: rLen / outDurMs,
    });
    cursorRaw = rawEndMs;
    cursorOut += outDurMs;
  };

  for (let i = 0; i < merged.length; i++) {
    const interval = merged[i];
    if (interval.start > cursorRaw) {
      const gap = interval.start - cursorRaw;
      if (i === 0) {
        const keep = Math.min(gap, LEADING_IDLE_CAP_MS);
        pushSegment(cursorRaw, interval.start, keep);
      } else if (gap > DEAD_GAP_THRESHOLD_MS) {
        const head = Math.min(DEAD_GAP_KEEP_HEAD_MS, gap);
        const tail = Math.min(DEAD_GAP_KEEP_TAIL_MS, Math.max(0, gap - head));
        const midStart = cursorRaw + head;
        const midEnd = interval.start - tail;
        pushSegment(cursorRaw, midStart, head);
        if (midEnd > midStart) {
          pushSegment(midStart, midEnd, Math.min(DEAD_GAP_COMPRESSED_MS, midEnd - midStart));
        }
        pushSegment(midEnd, interval.start, tail);
      } else {
        pushSegment(cursorRaw, interval.start, gap);
      }
    }
    pushSegment(cursorRaw, interval.end, interval.end - cursorRaw);
  }

  if (cursorRaw < maxRaw) {
    const tailGap = maxRaw - cursorRaw;
    pushSegment(cursorRaw, maxRaw, Math.min(tailGap, TRAILING_DWELL_MS));
  }

  let contentDurationMs = cursorOut;
  if (contentDurationMs < MIN_CONTENT_DURATION_MS) {
    segments.push({
      rawStartMs: maxRaw,
      rawEndMs: maxRaw,
      outStartMs: contentDurationMs,
      outEndMs: MIN_CONTENT_DURATION_MS,
      speed: 0,
    });
    contentDurationMs = MIN_CONTENT_DURATION_MS;
  }

  return createTimeMapFromSegments(segments, contentDurationMs);
}

function createTimeMapFromSegments(segments: TimeSegment[], contentDurationMs: number): TimeMap {
  const mapRawToOut = (rawMs: number): number => {
    if (segments.length === 0) return 0;
    if (rawMs <= segments[0].rawStartMs) return segments[0].outStartMs;
    for (const seg of segments) {
      if (rawMs <= seg.rawEndMs) {
        const rLen = seg.rawEndMs - seg.rawStartMs;
        if (rLen <= 0) return seg.outStartMs;
        const frac = (rawMs - seg.rawStartMs) / rLen;
        return lerp(seg.outStartMs, seg.outEndMs, frac);
      }
    }
    return segments[segments.length - 1].outEndMs;
  };

  const mapOutToRaw = (outMs: number): number => {
    if (segments.length === 0) return 0;
    const clamped = clamp(outMs, 0, contentDurationMs);
    for (const seg of segments) {
      if (clamped <= seg.outEndMs) {
        const oLen = seg.outEndMs - seg.outStartMs;
        if (oLen <= 0 || seg.rawEndMs === seg.rawStartMs) return seg.rawStartMs;
        const frac = (clamped - seg.outStartMs) / oLen;
        return lerp(seg.rawStartMs, seg.rawEndMs, frac);
      }
    }
    return segments[segments.length - 1].rawEndMs;
  };

  return { segments, contentDurationMs, mapRawToOut, mapOutToRaw };
}

function normalizeCoord(act: RecordedAction): { x: number; y: number } | null {
  const w = act.width && act.width > 0 ? act.width : 1280;
  const h = act.height && act.height > 0 ? act.height : 800;
  if (typeof act.x !== 'number' || typeof act.y !== 'number') return null;
  if (act.x === 0 && act.y === 0 && act.kind === 'type') return null;
  return {
    x: clamp(act.x / w, 0, 1),
    y: clamp(act.y / h, 0, 1),
  };
}

export function clampCameraState(scale: number, focusX: number, focusY: number): CameraState {
  const s = clamp(scale, 1, 2.6);
  const half = 0.5 / s;
  return {
    scale: s,
    focusX: s <= 1.0001 ? 0.5 : clamp(focusX, half, 1 - half),
    focusY: s <= 1.0001 ? 0.5 : clamp(focusY, half, 1 - half),
  };
}

export function buildZoomRegions(
  mappedActions: RecordedAction[],
  contentDurationMs: number,
  enabled: boolean,
  targetScale: number,
): ZoomRegion[] {
  if (!enabled || targetScale <= 1.05 || mappedActions.length === 0) return [];

  const scale = clamp(targetScale, 1.15, 2.6);
  const groups: RecordedAction[][] = [];
  let current: RecordedAction[] = [];

  for (const act of mappedActions) {
    if (act.kind === 'navigate') {
      if (current.length > 0) {
        groups.push(current);
        current = [];
      }
      continue;
    }
    const isZoomTrigger =
      act.kind === 'click' ||
      act.kind === 'type' ||
      act.kind === 'drag_start' ||
      act.kind === 'drag_move' ||
      act.kind === 'drag_end';
    if (!isZoomTrigger) continue;
    const pt = normalizeCoord(act);
    if (!pt) continue;

    if (current.length === 0) {
      current.push(act);
      continue;
    }
    const prev = current[current.length - 1];
    if (act.timeMs - prev.timeMs <= ZOOM_MERGE_GAP_MS) {
      current.push(act);
    } else {
      groups.push(current);
      current = [act];
    }
  }
  if (current.length > 0) groups.push(current);

  const regions: ZoomRegion[] = [];
  for (const grp of groups) {
    const first = grp[0];
    const last = grp[grp.length - 1];
    const enterMs = clamp(first.timeMs - ZOOM_ENTER_BEFORE_MS, 0, contentDurationMs);
    const startMs = clamp(enterMs + ZOOM_EASE_IN_MS, enterMs, contentDurationMs);
    const endMs = clamp(last.timeMs + ZOOM_DWELL_AFTER_MS, startMs, contentDurationMs);
    const exitMs = clamp(endMs + ZOOM_EASE_OUT_MS, endMs, contentDurationMs);

    const keyframes: ZoomKeyframe[] = [];
    for (const act of grp) {
      const pt = normalizeCoord(act);
      if (!pt) continue;
      const clamped = clampCameraState(scale, pt.x, pt.y);
      const prev = keyframes[keyframes.length - 1];
      if (
        prev &&
        Math.abs(act.timeMs - prev.contentMs) < 120 &&
        Math.abs(clamped.focusX - prev.focusX) < 0.02 &&
        Math.abs(clamped.focusY - prev.focusY) < 0.02
      ) {
        continue;
      }
      keyframes.push({
        contentMs: act.timeMs,
        scale: clamped.scale,
        focusX: clamped.focusX,
        focusY: clamped.focusY,
      });
    }
    if (keyframes.length === 0) continue;

    const prevRegion = regions[regions.length - 1];
    if (prevRegion && enterMs < prevRegion.exitMs) {
      const mid = (prevRegion.endMs + enterMs) / 2;
      prevRegion.exitMs = Math.max(prevRegion.endMs, mid);
    }

    regions.push({ startMs, endMs, enterMs, exitMs, keyframes });
  }

  return regions;
}

export function sampleCamera(regions: ZoomRegion[], contentMs: number): CameraState {
  for (const reg of regions) {
    if (contentMs < reg.enterMs || contentMs > reg.exitMs) continue;
    const first = reg.keyframes[0];
    const last = reg.keyframes[reg.keyframes.length - 1];

    if (contentMs < reg.startMs) {
      const span = Math.max(1, reg.startMs - reg.enterMs);
      const t = easeInOutQuint((contentMs - reg.enterMs) / span);
      const scale = lerp(1, first.scale, t);
      return clampCameraState(scale, lerp(0.5, first.focusX, t), lerp(0.5, first.focusY, t));
    }

    if (contentMs > reg.endMs) {
      const span = Math.max(1, reg.exitMs - reg.endMs);
      const t = easeInOutQuint((contentMs - reg.endMs) / span);
      const scale = lerp(last.scale, 1, t);
      return clampCameraState(scale, lerp(last.focusX, 0.5, t), lerp(last.focusY, 0.5, t));
    }

    if (reg.keyframes.length === 1 || contentMs <= first.contentMs) {
      return clampCameraState(first.scale, first.focusX, first.focusY);
    }
    if (contentMs >= last.contentMs) {
      return clampCameraState(last.scale, last.focusX, last.focusY);
    }

    for (let i = 1; i < reg.keyframes.length; i++) {
      const a = reg.keyframes[i - 1];
      const b = reg.keyframes[i];
      if (contentMs <= b.contentMs) {
        const span = Math.max(1, b.contentMs - a.contentMs);
        const t = easeInOutCubic((contentMs - a.contentMs) / span);
        return clampCameraState(
          lerp(a.scale, b.scale, t),
          lerp(a.focusX, b.focusX, t),
          lerp(a.focusY, b.focusY, t),
        );
      }
    }
  }

  return { scale: 1, focusX: 0.5, focusY: 0.5 };
}

export interface CursorTrack {
  waypoints: CursorWaypoint[];
  clicks: Array<{ contentMs: number; x: number; y: number }>;
}

export function buildCursorTrack(mappedActions: RecordedAction[]): CursorTrack {
  const waypoints: CursorWaypoint[] = [];
  const clicks: Array<{ contentMs: number; x: number; y: number }> = [];
  let dragging = false;

  for (const act of mappedActions) {
    const isPointer =
      act.kind === 'move' ||
      act.kind === 'click' ||
      act.kind === 'drag_start' ||
      act.kind === 'drag_move' ||
      act.kind === 'drag_end' ||
      act.kind === 'wheel';
    if (!isPointer) continue;

    const pt = normalizeCoord(act);
    if (!pt) continue;

    if (act.kind === 'drag_start') {
      dragging = true;
      clicks.push({ contentMs: act.timeMs, x: pt.x, y: pt.y });
    } else if (act.kind === 'drag_end') {
      dragging = false;
    } else if (act.kind === 'click') {
      clicks.push({ contentMs: act.timeMs, x: pt.x, y: pt.y });
    }

    waypoints.push({
      contentMs: act.timeMs,
      x: pt.x,
      y: pt.y,
      pressed: dragging,
      clickStartMs: act.kind === 'click' || act.kind === 'drag_start' ? act.timeMs : undefined,
      drag: dragging,
    });
  }

  return { waypoints, clicks };
}

export function sampleCursor(track: CursorTrack, contentMs: number, enabled: boolean): CursorState {
  if (!enabled || track.waypoints.length === 0) {
    return { visible: false, x: 0.5, y: 0.5, scale: 1, ripples: [] };
  }

  const wps = track.waypoints;
  let x = wps[0].x;
  let y = wps[0].y;
  let scale = 1;

  const first = wps[0];
  const last = wps[wps.length - 1];

  if (contentMs <= first.contentMs) {
    x = first.x;
    y = first.y;
  } else if (contentMs >= last.contentMs) {
    x = last.x;
    y = last.y;
  } else {
    for (let i = 1; i < wps.length; i++) {
      const a = wps[i - 1];
      const b = wps[i];
      if (contentMs <= b.contentMs) {
        const dt = b.contentMs - a.contentMs;
        if (dt > CURSOR_GLIDE_MS && !a.drag && !b.drag) {
          const moveStart = b.contentMs - CURSOR_GLIDE_MS;
          if (contentMs <= moveStart) {
            x = a.x;
            y = a.y;
          } else {
            const t = easeInOutCubic((contentMs - moveStart) / CURSOR_GLIDE_MS);
            x = lerp(a.x, b.x, t);
            y = lerp(a.y, b.y, t);
          }
        } else {
          const t = a.drag || b.drag ? clamp((contentMs - a.contentMs) / Math.max(1, dt), 0, 1) : easeInOutCubic((contentMs - a.contentMs) / Math.max(1, dt));
          x = lerp(a.x, b.x, t);
          y = lerp(a.y, b.y, t);
        }
        if (a.drag && b.drag) {
          scale = 0.9;
        }
        break;
      }
    }
  }

  const ripples: ClickRipple[] = [];
  for (const clk of track.clicks) {
    const age = contentMs - clk.contentMs;
    if (age >= 0 && age <= CURSOR_CLICK_DIP_MS) {
      const p = age / CURSOR_CLICK_DIP_MS;
      const dip = p < 0.45 ? lerp(1, 0.85, easeOutCubic(p / 0.45)) : lerp(0.85, 1, easeOutCubic((p - 0.45) / 0.55));
      scale = Math.min(scale, dip);
    }
    if (age >= 0 && age <= RIPPLE_DURATION_MS) {
      const progress = clamp(age / RIPPLE_DURATION_MS, 0, 1);
      ripples.push({
        x: clk.x,
        y: clk.y,
        progress,
        opacity: (1 - easeOutCubic(progress)) * 0.72,
      });
    }
  }

  return { visible: true, x, y, scale, ripples };
}

export function sampleCaption(mappedActions: RecordedAction[], contentMs: number, enabled: boolean): CaptionState | null {
  if (!enabled || mappedActions.length === 0) return null;
  let active: RecordedAction | null = null;
  for (const act of mappedActions) {
    if (!act.label) continue;
    if (act.kind === 'move' || act.kind === 'drag_move') continue;
    if (act.timeMs <= contentMs) {
      active = act;
    } else {
      break;
    }
  }
  if (!active || !active.label) return null;
  const age = contentMs - active.timeMs;
  const fadeIn = 120;
  const hold = 1100;
  const fadeOut = 220;
  const total = fadeIn + hold + fadeOut;
  if (age < 0 || age > total) return null;

  let opacity = 1;
  if (age < fadeIn) opacity = easeOutCubic(age / fadeIn);
  else if (age > fadeIn + hold) opacity = 1 - easeOutCubic((age - fadeIn - hold) / fadeOut);

  return {
    text: active.label,
    opacity: clamp(opacity, 0, 1),
  };
}

export interface ShowcaseTimeline {
  fps: number;
  width: number;
  height: number;
  introDurationMs: number;
  contentDurationMs: number;
  totalDurationMs: number;
  totalFrames: number;
  segments: TimeSegment[];
  zoomRegions: ZoomRegion[];
  cursorTrack: CursorTrack;
  mappedActions: RecordedAction[];
  frameAtOutMs: (outMs: number) => RecordedFrame;
  sample: (outMs: number) => ShowcaseSampleState;
}

export function buildShowcaseTimeline(manifest: ShowcaseManifest): ShowcaseTimeline {
  const { options, frames, actions, rawDurationMs } = manifest;
  const fps = options.fps <= 30 ? 30 : 60;
  const timeMap = buildTimeMap(frames, actions, rawDurationMs, options.trimDeadTime);

  const mappedActions: RecordedAction[] = actions
    .map((act) => ({ ...act, timeMs: timeMap.mapRawToOut(act.timeMs) }))
    .sort((a, b) => a.timeMs - b.timeMs);

  const zoomRegions = buildZoomRegions(
    mappedActions,
    timeMap.contentDurationMs,
    options.zoom,
    options.zoomScale,
  );
  const cursorTrack = buildCursorTrack(mappedActions);

  const hasTitle = Boolean((options.title || '').trim());
  const introDurationMs = hasTitle ? INTRO_CARD_DURATION_MS : 0;
  const totalDurationMs = introDurationMs + timeMap.contentDurationMs;
  const totalFrames = Math.max(1, Math.round((totalDurationMs * fps) / 1000));

  const frameAtRawMs = (rawMs: number): RecordedFrame => {
    if (frames.length === 1) return frames[0];
    let lo = 0;
    let hi = frames.length - 1;
    let best = 0;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (frames[mid].timeMs <= rawMs) {
        best = mid;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    return frames[best];
  };

  const frameAtOutMs = (outMs: number): RecordedFrame => {
    const contentMs = clamp(outMs - introDurationMs, 0, timeMap.contentDurationMs);
    const rawMs = timeMap.mapOutToRaw(contentMs);
    return frameAtRawMs(rawMs);
  };

  const sample = (outMs: number): ShowcaseSampleState => {
    const contentMs = clamp(outMs - introDurationMs, 0, timeMap.contentDurationMs);
    const rawMs = timeMap.mapOutToRaw(contentMs);
    const frame = frameAtRawMs(rawMs);

    let inIntro = false;
    let introOpacity = 0;
    let introScale = 1;
    let contentOpacity = 1;

    if (introDurationMs > 0 && outMs < introDurationMs + INTRO_CROSSFADE_MS) {
      if (outMs < introDurationMs) {
        inIntro = true;
        const enter = outMs < 240 ? easeOutCubic(outMs / 240) : 1;
        introOpacity = enter;
        introScale = lerp(0.96, 1, enter);
        contentOpacity = 0;
      } else {
        const t = easeInOutCubic((outMs - introDurationMs) / INTRO_CROSSFADE_MS);
        inIntro = true;
        introOpacity = 1 - t;
        introScale = lerp(1, 1.03, t);
        contentOpacity = t;
      }
    }

    const camera = sampleCamera(zoomRegions, contentMs);
    const cursor = sampleCursor(cursorTrack, contentMs, options.cursor);
    const caption = sampleCaption(mappedActions, contentMs, Boolean(options.captions));

    return {
      outMs,
      contentMs,
      inIntro,
      introOpacity,
      introScale,
      contentOpacity,
      frame,
      camera,
      cursor,
      caption,
    };
  };

  return {
    fps,
    width: options.width,
    height: options.height,
    introDurationMs,
    contentDurationMs: timeMap.contentDurationMs,
    totalDurationMs,
    totalFrames,
    segments: timeMap.segments,
    zoomRegions,
    cursorTrack,
    mappedActions,
    frameAtOutMs,
    sample,
  };
}
