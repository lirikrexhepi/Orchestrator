import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildCursorTrack,
  buildShowcaseTimeline,
  buildTimeMap,
  buildZoomRegions,
  clampCameraState,
  INTRO_CARD_DURATION_MS,
  sampleCamera,
  sampleCursor,
} from '../src/lib/showcase/timeline.ts';
import { formatDisplayUrl } from '../src/lib/showcase/presets.ts';
import type { RecordedAction, RecordedFrame, ShowcaseManifest } from '../src/lib/showcase/types.ts';

function makeManifest(overrides: Partial<ShowcaseManifest> = {}): ShowcaseManifest {
  const frames: RecordedFrame[] = [
    { index: 0, file: 'f_000000.jpg', timeMs: 0, url: 'https://example.com', width: 1280, height: 800 },
    { index: 1, file: 'f_000001.jpg', timeMs: 2000, url: 'https://example.com', width: 1280, height: 800 },
    { index: 2, file: 'f_000002.jpg', timeMs: 12000, url: 'https://example.com/next', width: 1280, height: 800 },
  ];
  const actions: RecordedAction[] = [
    { kind: 'click', timeMs: 2000, x: 640, y: 400, width: 1280, height: 800, label: 'Click Button' },
    { kind: 'click', timeMs: 12000, x: 100, y: 100, width: 1280, height: 800, label: 'Click Corner' },
  ];
  return {
    jobId: 'job-1',
    recordingId: 'rec-1',
    tabId: 'tab-1',
    frameBaseUrl: 'http://127.0.0.1:9999/showcase/frame?jobId=job-1&token=tok',
    options: {
      background: 'night-dune',
      frame: 'macos',
      zoom: true,
      zoomScale: 1.75,
      cursor: true,
      trimDeadTime: true,
      fps: 60,
      width: 1920,
      height: 1008,
    },
    rawDurationMs: 12500,
    frames,
    actions,
    ...overrides,
  };
}

test('buildTimeMap compresses long idle gaps and stays monotonic', () => {
  const m = makeManifest();
  const tm = buildTimeMap(m.frames, m.actions, m.rawDurationMs, true);
  assert.ok(tm.contentDurationMs < 5000, `expected dead gap trimmed (<5000ms), got ${tm.contentDurationMs}`);

  let prev = -1;
  for (let raw = 0; raw <= m.rawDurationMs; raw += 250) {
    const out = tm.mapRawToOut(raw);
    assert.ok(out >= prev, `mapRawToOut not monotonic at ${raw}: ${out} < ${prev}`);
    prev = out;
  }

  let prevRaw = -1;
  for (let out = 0; out <= tm.contentDurationMs; out += 100) {
    const raw = tm.mapOutToRaw(out);
    assert.ok(raw >= prevRaw, `mapOutToRaw not monotonic at ${out}: ${raw} < ${prevRaw}`);
    prevRaw = raw;
  }
});

test('buildTimeMap preserves 1:1 duration when trimDeadTime is false', () => {
  const m = makeManifest();
  const tm = buildTimeMap(m.frames, m.actions, m.rawDurationMs, false);
  assert.equal(tm.contentDurationMs, m.rawDurationMs);
  assert.equal(tm.mapRawToOut(6000), 6000);
  assert.equal(tm.mapOutToRaw(6000), 6000);
});

test('buildZoomRegions merges nearby clicks, resets on navigate, and clamps corners', () => {
  const actions: RecordedAction[] = [
    { kind: 'click', timeMs: 1000, x: 10, y: 10, width: 1000, height: 800 },
    { kind: 'click', timeMs: 2000, x: 990, y: 790, width: 1000, height: 800 },
    { kind: 'navigate', timeMs: 2600, url: 'https://example.com/other' },
    { kind: 'click', timeMs: 3200, x: 500, y: 400, width: 1000, height: 800 },
  ];
  const regions = buildZoomRegions(actions, 5000, true, 2.0);
  assert.equal(regions.length, 2, 'expected navigate to split zoom regions');
  assert.equal(regions[0].keyframes.length, 2, 'expected nearby clicks merged into one panning region');

  const corner = sampleCamera(regions, 1000);
  const half = 0.5 / corner.scale;
  assert.ok(corner.focusX - half >= -1e-6 && corner.focusX + half <= 1 + 1e-6);
  assert.ok(corner.focusY - half >= -1e-6 && corner.focusY + half <= 1 + 1e-6);

  const clamped = clampCameraState(2.0, 0.0, 1.0);
  assert.equal(clamped.focusX, 0.25);
  assert.equal(clamped.focusY, 0.75);
});

test('sampleCamera stays at 1x when zoom is disabled', () => {
  const actions: RecordedAction[] = [
    { kind: 'click', timeMs: 1000, x: 300, y: 200, width: 1000, height: 800 },
  ];
  const regions = buildZoomRegions(actions, 3000, false, 2.0);
  assert.equal(regions.length, 0);
  const cam = sampleCamera(regions, 1000);
  assert.equal(cam.scale, 1);
  assert.equal(cam.focusX, 0.5);
  assert.equal(cam.focusY, 0.5);
});

test('cursor interpolates smoothly, dips on click, spawns ripples, and hides without actions', () => {
  const emptyTrack = buildCursorTrack([]);
  assert.equal(sampleCursor(emptyTrack, 500, true).visible, false);

  const track = buildCursorTrack([
    { kind: 'click', timeMs: 1000, x: 200, y: 200, width: 1000, height: 1000 },
    { kind: 'click', timeMs: 2000, x: 800, y: 600, width: 1000, height: 1000 },
  ]);
  const mid = sampleCursor(track, 1830, true);
  assert.equal(mid.visible, true);
  assert.ok(mid.x > 0.2 && mid.x < 0.8, `expected interpolated x, got ${mid.x}`);
  assert.ok(mid.y > 0.2 && mid.y < 0.6, `expected interpolated y, got ${mid.y}`);

  const atPress = sampleCursor(track, 1060, true);
  assert.ok(atPress.scale < 1, `expected cursor press dip < 1, got ${atPress.scale}`);
  assert.equal(atPress.ripples.length, 1);
  assert.ok(atPress.ripples[0].progress > 0 && atPress.ripples[0].opacity > 0);
});

test('buildShowcaseTimeline extends duration for intro title card', () => {
  const base = buildShowcaseTimeline(makeManifest());
  const withTitle = buildShowcaseTimeline(
    makeManifest({
      options: {
        ...makeManifest().options,
        title: 'Quick Demo',
        subtitle: 'Recorded live',
      },
    }),
  );
  assert.equal(withTitle.introDurationMs, INTRO_CARD_DURATION_MS);
  assert.equal(withTitle.totalDurationMs, base.totalDurationMs + INTRO_CARD_DURATION_MS);
  const introSample = withTitle.sample(300);
  assert.equal(introSample.inIntro, true);
  assert.ok(introSample.introOpacity > 0.5);
  assert.equal(introSample.contentOpacity, 0);
  const crossSample = withTitle.sample(INTRO_CARD_DURATION_MS + 150);
  assert.ok(crossSample.contentOpacity > 0 && crossSample.contentOpacity < 1);
});

test('formatDisplayUrl cleans protocols, www, trailing slash, and about:blank', () => {
  assert.equal(formatDisplayUrl('about:blank'), 'New Tab');
  assert.equal(formatDisplayUrl(''), 'New Tab');
  assert.equal(formatDisplayUrl('https://www.example.com/app/'), 'example.com/app');
  assert.equal(formatDisplayUrl('http://localhost:5173/'), 'localhost:5173');
  const long = formatDisplayUrl('https://example.com/' + 'a'.repeat(80));
  assert.ok(long.length <= 56 && long.endsWith('…'));
});
