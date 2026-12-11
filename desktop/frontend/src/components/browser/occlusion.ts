export interface OcclusionHole {
  left: number;
  top: number;
  right: number;
  bottom: number;
  radius: number;
}

export interface OcclusionResult {
  full: boolean;
  holes: OcclusionHole[];
}

export interface ClipRect {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export const EMPTY_OCCLUSION: OcclusionResult = { full: false, holes: [] };

const UNDERLAY_SELECTOR = '[data-browser-underlay]';
const GRID_STEP = 48;
const FULL_COVER_RATIO = 0.6;
const MAX_SHADOW_PAD = 32;
const MIN_HOLE = 4;
const REPLACED_TAGS = new Set(['IMG', 'CANVAS', 'VIDEO', 'IFRAME', 'INPUT', 'TEXTAREA', 'SELECT', 'OBJECT', 'EMBED']);

function colorAlpha(color: string): number {
  if (!color || color === 'transparent') return 0;
  const match = color.match(/rgba?\(([^)]*)\)/);
  if (!match) return 1;
  const parts = match[1].split(/[\s,/]+/).filter(Boolean);
  if (parts.length < 4) return 1;
  const raw = parts[3];
  return raw.endsWith('%') ? parseFloat(raw) / 100 : parseFloat(raw);
}

function borderPaints(style: CSSStyleDeclaration): boolean {
  const sides: Array<[string, string]> = [
    [style.borderTopWidth, style.borderTopColor],
    [style.borderRightWidth, style.borderRightColor],
    [style.borderBottomWidth, style.borderBottomColor],
    [style.borderLeftWidth, style.borderLeftColor],
  ];
  return sides.some(([width, color]) => parseFloat(width) > 0 && colorAlpha(color) > 0.02);
}

function ownTextRect(el: Element): DOMRect | null {
  let rect: DOMRect | null = null;
  for (const node of Array.from(el.childNodes)) {
    if (node.nodeType !== Node.TEXT_NODE || !node.textContent?.trim()) continue;
    const range = document.createRange();
    range.selectNodeContents(node);
    const r = range.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) continue;
    rect = rect
      ? new DOMRect(
          Math.min(rect.left, r.left),
          Math.min(rect.top, r.top),
          Math.max(rect.right, r.right) - Math.min(rect.left, r.left),
          Math.max(rect.bottom, r.bottom) - Math.min(rect.top, r.top),
        )
      : r;
  }
  return rect;
}

function shadowExtent(boxShadow: string): number {
  if (!boxShadow || boxShadow === 'none') return 0;
  let extent = 0;
  for (const shadow of boxShadow.split(/,(?![^(]*\))/)) {
    if (/\binset\b/.test(shadow)) continue;
    const nums = (shadow.replace(/rgba?\([^)]*\)/g, '').match(/-?\d*\.?\d+px/g) || []).map((n) => parseFloat(n));
    const [ox = 0, oy = 0, blur = 0, spread = 0] = nums;
    extent = Math.max(extent, Math.max(Math.abs(ox), Math.abs(oy)) + blur + Math.max(0, spread));
  }
  return Math.min(MAX_SHADOW_PAD, Math.ceil(extent));
}

interface Painter {
  rect: DOMRect;
  pad: number;
  radius: number;
}

type PaintCache = Map<Element, Painter | null>;

function painterFor(el: Element, cache: PaintCache): Painter | null {
  if (cache.has(el)) return cache.get(el) ?? null;
  let result: Painter | null = null;
  const visible =
    typeof el.checkVisibility === 'function'
      ? el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })
      : true;
  if (visible) {
    const style = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    const radius = parseFloat(style.borderTopLeftRadius) || 0;
    const boxPaints =
      colorAlpha(style.backgroundColor) > 0.02 ||
      style.backgroundImage !== 'none' ||
      (style.backdropFilter && style.backdropFilter !== 'none') ||
      borderPaints(style) ||
      REPLACED_TAGS.has(el.tagName) ||
      el instanceof SVGElement;
    if (boxPaints) {
      result = { rect: box, pad: shadowExtent(style.boxShadow), radius };
    } else if (style.boxShadow !== 'none') {
      result = { rect: box, pad: shadowExtent(style.boxShadow), radius };
    } else {
      const text = ownTextRect(el);
      if (text) result = { rect: text, pad: 0, radius: 0 };
    }
  }
  cache.set(el, result);
  return result;
}

function overlapArea(r: DOMRect, clip: ClipRect): number {
  const w = Math.min(clip.right, r.right) - Math.max(clip.left, r.left);
  const h = Math.min(clip.bottom, r.bottom) - Math.max(clip.top, r.top);
  return w > 0 && h > 0 ? w * h : 0;
}

function coveringPainter(target: Element, x: number, y: number, clip: ClipRect, cache: PaintCache): Painter | null {
  let best: Painter | null = null;
  let bestArea = 0;
  for (const hit of document.elementsFromPoint(x, y)) {
    if (hit === target || hit.contains(target)) break;
    if (target.contains(hit) || hit.closest(UNDERLAY_SELECTOR)) continue;
    const painter = painterFor(hit, cache);
    if (!painter) continue;
    const area = overlapArea(painter.rect, clip);
    if (area > bestArea) {
      best = painter;
      bestArea = area;
    }
  }
  return best;
}

class OverlayTracker {
  private tracked = new Set<Element>();
  private pending: Element[] = [];
  private observer: MutationObserver | null = null;

  start() {
    if (this.observer || typeof MutationObserver === 'undefined' || !document.body) return;
    for (const child of Array.from(document.body.children)) this.pending.push(child);
    this.observer = new MutationObserver((records) => {
      for (const record of records) {
        for (const node of Array.from(record.addedNodes)) {
          if (node instanceof Element) this.pending.push(node);
        }
      }
      if (this.pending.length > 800) this.pending.splice(0, this.pending.length - 800);
    });
    this.observer.observe(document.body, { childList: true, subtree: true });
  }

  candidates(): Element[] {
    if (this.pending.length > 0) {
      const batch = this.pending;
      this.pending = [];
      for (const node of batch) {
        if (!node.isConnected) continue;
        this.consider(node);
        const inner = node.querySelectorAll('*');
        const limit = Math.min(inner.length, 120);
        for (let i = 0; i < limit; i++) this.consider(inner[i]);
      }
    }
    const out: Element[] = [];
    for (const el of this.tracked) {
      if (el.isConnected) out.push(el);
      else this.tracked.delete(el);
    }
    return out;
  }

  private consider(el: Element) {
    const position = getComputedStyle(el).position;
    if (position === 'fixed' || position === 'absolute' || position === 'sticky') this.tracked.add(el);
  }
}

let tracker: OverlayTracker | null = null;

function overlayTracker(): OverlayTracker {
  if (!tracker) {
    tracker = new OverlayTracker();
    tracker.start();
  }
  return tracker;
}

function samplePoints(clip: ClipRect): Array<[number, number]> {
  const w = clip.right - clip.left;
  const h = clip.bottom - clip.top;
  const cols = Math.max(2, Math.round(w / GRID_STEP));
  const rows = Math.max(2, Math.round(h / GRID_STEP));
  const points: Array<[number, number]> = [];
  for (let row = 0; row <= rows; row++) {
    for (let col = 0; col <= cols; col++) {
      points.push([
        Math.min(clip.right - 1, Math.max(clip.left + 1, clip.left + (w * col) / cols)),
        Math.min(clip.bottom - 1, Math.max(clip.top + 1, clip.top + (h * row) / rows)),
      ]);
    }
  }
  return points;
}

function candidatePoints(target: Element, clip: ClipRect): Array<[number, number]> {
  const points: Array<[number, number]> = [];
  for (const el of overlayTracker().candidates()) {
    if (el === target || el.contains(target) || target.contains(el)) continue;
    const r = el.getBoundingClientRect();
    const left = Math.max(clip.left, r.left);
    const top = Math.max(clip.top, r.top);
    const right = Math.min(clip.right, r.right);
    const bottom = Math.min(clip.bottom, r.bottom);
    if (right - left < 2 || bottom - top < 2) continue;
    for (const [fx, fy] of [
      [0.5, 0.5],
      [0.2, 0.2],
      [0.8, 0.2],
      [0.2, 0.8],
      [0.8, 0.8],
    ]) {
      points.push([left + (right - left) * fx, top + (bottom - top) * fy]);
    }
  }
  return points;
}

export function scanOcclusion(target: HTMLElement, clip: ClipRect): OcclusionResult {
  const w = clip.right - clip.left;
  const h = clip.bottom - clip.top;
  if (w < 8 || h < 8) return EMPTY_OCCLUSION;
  const cache: PaintCache = new Map();
  const painters = new Set<Painter>();
  for (const [x, y] of [...samplePoints(clip), ...candidatePoints(target, clip)]) {
    const painter = coveringPainter(target, x, y, clip, cache);
    if (painter) painters.add(painter);
  }
  if (painters.size === 0) return EMPTY_OCCLUSION;

  const holes: OcclusionHole[] = [];
  let covered = 0;
  for (const p of painters) {
    const left = Math.max(clip.left, p.rect.left - p.pad);
    const top = Math.max(clip.top, p.rect.top - p.pad);
    const right = Math.min(clip.right, p.rect.right + p.pad);
    const bottom = Math.min(clip.bottom, p.rect.bottom + p.pad);
    if (right - left < MIN_HOLE || bottom - top < MIN_HOLE) continue;
    holes.push({ left, top, right, bottom, radius: p.pad > 0 ? 0 : p.radius });
    covered += (right - left) * (bottom - top);
  }
  if (covered >= w * h * FULL_COVER_RATIO) return { full: true, holes: [] };
  return { full: false, holes };
}
