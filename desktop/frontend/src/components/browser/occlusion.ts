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
const OVERLAY_ROLE_SELECTOR =
  '[role="dialog"],[role="alertdialog"],[role="menu"],[role="listbox"],[role="tooltip"],[data-overlay],[data-radix-popper-content-wrapper]';
const OVERLAY_CLASS_RE = /\b(?:fixed|absolute|sticky|z-(?:[1-9]\d*|\[[^\]]+\]))\b/;
const FULL_COVER_RATIO = 0.6;
const MAX_SHADOW_PAD = 32;
const MIN_HOLE = 4;
const MAX_PORTAL_DESCENDANTS = 32;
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

function isElementVisible(el: Element): boolean {
  return typeof el.checkVisibility === 'function'
    ? el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })
    : true;
}

function painterFor(el: Element, cache: PaintCache): Painter | null {
  if (cache.has(el)) return cache.get(el) ?? null;
  let result: Painter | null = null;
  if (isElementVisible(el)) {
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

function maybeOverlayElement(el: Element): boolean {
  if (el.id === 'root' || el.id === 'app') return false;
  if (el.parentElement === document.body) return true;
  if (el.matches(OVERLAY_ROLE_SELECTOR)) return true;
  if (el instanceof HTMLElement) {
    const pos = el.style.position;
    if (pos === 'fixed' || pos === 'absolute' || pos === 'sticky' || el.style.zIndex !== '') {
      return true;
    }
  }
  return typeof el.className === 'string' && OVERLAY_CLASS_RE.test(el.className);
}

class OverlayTracker {
  private tracked = new Set<Element>();
  private pending: Element[] = [];
  private observer: MutationObserver | null = null;
  private listeners = new Set<() => void>();

  start() {
    if (this.observer || typeof MutationObserver === 'undefined' || !document.body) return;
    for (const child of Array.from(document.body.children)) {
      if (maybeOverlayElement(child)) this.pending.push(child);
    }
    for (const el of Array.from(document.body.querySelectorAll(OVERLAY_ROLE_SELECTOR))) {
      this.pending.push(el);
    }

    this.observer = new MutationObserver((records) => {
      let changed = false;
      for (const record of records) {
        for (const node of Array.from(record.addedNodes)) {
          if (!(node instanceof Element)) continue;
          if (maybeOverlayElement(node)) {
            this.pending.push(node);
            changed = true;
          } else if (node.childElementCount > 0) {
            const matches = node.querySelectorAll(OVERLAY_ROLE_SELECTOR);
            if (matches.length > 0) {
              for (let i = 0; i < matches.length && i < 16; i++) {
                this.pending.push(matches[i]);
              }
              changed = true;
            }
          }
        }
        if (record.removedNodes.length > 0) {
          for (const node of Array.from(record.removedNodes)) {
            if (!(node instanceof Element)) continue;
            if (
              this.tracked.delete(node) ||
              record.target === document.body ||
              maybeOverlayElement(node)
            ) {
              changed = true;
            }
          }
        }
      }
      if (!changed && this.tracked.size > 0) {
        for (const el of this.tracked) {
          if (!el.isConnected) {
            this.tracked.delete(el);
            changed = true;
          }
        }
      }
      if (this.pending.length > 400) {
        this.pending.splice(0, this.pending.length - 400);
      }
      if (changed) {
        for (const fn of this.listeners) fn();
      }
    });
    this.observer.observe(document.body, { childList: true, subtree: true });
  }

  subscribe(cb: () => void): () => void {
    this.start();
    this.listeners.add(cb);
    return () => {
      this.listeners.delete(cb);
    };
  }

  candidates(): Element[] {
    if (this.pending.length > 0) {
      const batch = this.pending;
      this.pending = [];
      for (const node of batch) {
        if (!node.isConnected) continue;
        this.consider(node);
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
    if (el.closest(UNDERLAY_SELECTOR) || !maybeOverlayElement(el)) return;
    const style = getComputedStyle(el);
    const position = style.position;
    const zIndex = style.zIndex !== 'auto' ? parseInt(style.zIndex, 10) : 0;
    if (
      position === 'fixed' ||
      position === 'absolute' ||
      position === 'sticky' ||
      (Number.isFinite(zIndex) && zIndex > 0) ||
      el.matches(OVERLAY_ROLE_SELECTOR)
    ) {
      this.tracked.add(el);
    }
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

export function subscribeOverlayMutations(cb: () => void): () => void {
  return overlayTracker().subscribe(cb);
}

const PROBE_OFFSETS: ReadonlyArray<readonly [number, number]> = [
  [0.5, 0.5],
  [0.25, 0.25],
  [0.75, 0.75],
];

function overlapClip(r: DOMRect, clip: ClipRect): ClipRect | null {
  const left = Math.max(clip.left, r.left);
  const top = Math.max(clip.top, r.top);
  const right = Math.min(clip.right, r.right);
  const bottom = Math.min(clip.bottom, r.bottom);
  if (right - left < MIN_HOLE || bottom - top < MIN_HOLE) return null;
  return { left, top, right, bottom };
}

function isCandidateAboveTarget(target: Element, candidate: Element, overlap: ClipRect): boolean {
  const w = overlap.right - overlap.left;
  const h = overlap.bottom - overlap.top;
  for (const [fx, fy] of PROBE_OFFSETS) {
    const x = Math.min(overlap.right - 1, Math.max(overlap.left + 1, overlap.left + w * fx));
    const y = Math.min(overlap.bottom - 1, Math.max(overlap.top + 1, overlap.top + h * fy));
    for (const hit of document.elementsFromPoint(x, y)) {
      if (hit === target || hit.contains(target)) break;
      if (hit === candidate || candidate.contains(hit)) return true;
    }
  }
  return false;
}

function collectCandidatePainters(
  target: Element,
  root: Element,
  clip: ClipRect,
  cache: PaintCache,
  painters: Set<Painter>,
) {
  if (root === target || root.contains(target) || target.contains(root)) return;
  if (root.closest(UNDERLAY_SELECTOR)) return;
  if (!isElementVisible(root)) return;

  const rootPainter = painterFor(root, cache);
  if (rootPainter) {
    const overlap = overlapClip(rootPainter.rect, clip);
    if (overlap && isCandidateAboveTarget(target, root, overlap)) {
      painters.add(rootPainter);
    }
    return;
  }

  // Transparent floating wrapper/portal (e.g. inset:0 portal root): inspect bounded children.
  const queue: Element[] = Array.from(root.children);
  let visited = 0;
  while (queue.length > 0 && visited < MAX_PORTAL_DESCENDANTS) {
    const el = queue.shift()!;
    visited++;
    if (el === target || el.contains(target) || target.contains(el)) continue;
    if (el.hasAttribute('data-browser-underlay')) continue;
    if (!isElementVisible(el)) continue;

    const p = painterFor(el, cache);
    if (p) {
      const overlap = overlapClip(p.rect, clip);
      if (overlap && isCandidateAboveTarget(target, el, overlap)) {
        painters.add(p);
      }
      continue;
    }

    for (const child of Array.from(el.children)) {
      if (queue.length + visited >= MAX_PORTAL_DESCENDANTS) break;
      queue.push(child);
    }
  }
}

export function scanOcclusion(target: HTMLElement, clip: ClipRect): OcclusionResult {
  const w = clip.right - clip.left;
  const h = clip.bottom - clip.top;
  if (w < 8 || h < 8) return EMPTY_OCCLUSION;

  const candidates = overlayTracker().candidates();
  if (candidates.length === 0) return EMPTY_OCCLUSION;

  const cache: PaintCache = new Map();
  const painters = new Set<Painter>();
  for (const candidate of candidates) {
    collectCandidatePainters(target, candidate, clip, cache, painters);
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
