export interface FloatingBrowserRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

export interface FloatingBrowserHostSize {
  width: number;
  height: number;
}

export interface FloatingBrowserSize {
  width: number;
  height: number;
}

export type FloatingBrowserResizeEdge = 'n' | 'e' | 's' | 'w' | 'ne' | 'nw' | 'se' | 'sw';

export const FLOATING_BROWSER_MARGIN_PX = 16;
export const FLOATING_BROWSER_TOP_INSET_PX = 60;
export const FLOATING_BROWSER_ASPECT_RATIO = 16 / 10;

export const FLOATING_BROWSER_DEFAULT_SIZE: FloatingBrowserSize = {
  width: 340,
  height: 213,
};

export const FLOATING_BROWSER_MIN_SIZE: FloatingBrowserSize = {
  width: 260,
  height: 163,
};

export const FLOATING_BROWSER_MAX_SIZE: FloatingBrowserSize = {
  width: 760,
  height: 475,
};

export const FLOATING_BROWSER_DRAG_THRESHOLD_PX = 4;

export interface FloatingBrowserAvoidBounds {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

export type FloatingBrowserComposerBounds = FloatingBrowserAvoidBounds;

interface Constraints {
  minWidth: number;
  maxWidth: number;
  minHeight: number;
  maxHeight: number;
}

function clamp(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) return min;
  return Math.min(max, Math.max(min, value));
}

function heightForWidth(width: number): number {
  return Math.max(1, Math.round(width / FLOATING_BROWSER_ASPECT_RATIO));
}

function widthForHeight(height: number): number {
  return Math.max(1, Math.round(height * FLOATING_BROWSER_ASPECT_RATIO));
}

function resolveAxisConstraints(
  hostLength: number,
  minLength: number,
  maxLength: number,
  extraMargin = 0,
): { min: number; max: number } {
  const available = Math.max(1, hostLength - FLOATING_BROWSER_MARGIN_PX * 2 - extraMargin);
  const min = Math.min(minLength, available);
  return {
    min,
    max: Math.max(min, Math.min(maxLength, available)),
  };
}

function resolveConstraints(
  host: FloatingBrowserHostSize,
  minSize: FloatingBrowserSize,
  maxSize: FloatingBrowserSize,
): Constraints {
  const width = resolveAxisConstraints(host.width, minSize.width, maxSize.width);
  const height = resolveAxisConstraints(
    host.height,
    minSize.height,
    maxSize.height,
    FLOATING_BROWSER_TOP_INSET_PX,
  );
  return {
    minWidth: width.min,
    maxWidth: width.max,
    minHeight: height.min,
    maxHeight: height.max,
  };
}

function hugAspectSize(
  preferred: FloatingBrowserSize,
  constraints: Constraints,
  lock: 'width' | 'height' | 'auto' = 'auto',
): FloatingBrowserSize {
  const fitFromWidth = (width: number): FloatingBrowserSize => {
    const nextWidth = clamp(width, constraints.minWidth, constraints.maxWidth);
    let nextHeight = heightForWidth(nextWidth);
    if (nextHeight < constraints.minHeight || nextHeight > constraints.maxHeight) {
      nextHeight = clamp(nextHeight, constraints.minHeight, constraints.maxHeight);
      return {
        width: clamp(widthForHeight(nextHeight), constraints.minWidth, constraints.maxWidth),
        height: nextHeight,
      };
    }
    return { width: nextWidth, height: nextHeight };
  };

  const fitFromHeight = (height: number): FloatingBrowserSize => {
    const nextHeight = clamp(height, constraints.minHeight, constraints.maxHeight);
    let nextWidth = widthForHeight(nextHeight);
    if (nextWidth < constraints.minWidth || nextWidth > constraints.maxWidth) {
      nextWidth = clamp(nextWidth, constraints.minWidth, constraints.maxWidth);
      return { width: nextWidth, height: heightForWidth(nextWidth) };
    }
    return { width: nextWidth, height: nextHeight };
  };

  if (lock === 'width') return fitFromWidth(preferred.width);
  if (lock === 'height') return fitFromHeight(preferred.height);

  const widthLimited = fitFromWidth(Math.min(preferred.width, constraints.maxWidth));
  if (widthLimited.height <= Math.min(preferred.height, constraints.maxHeight)) {
    return widthLimited;
  }
  return fitFromHeight(Math.min(preferred.height, constraints.maxHeight));
}

function resolveHostLength(value: number): number {
  return Number.isFinite(value) && value > 0 ? value : 1;
}

export function clampFloatingBrowserRect(
  rect: FloatingBrowserRect,
  host: FloatingBrowserHostSize,
  options: {
    minSize?: FloatingBrowserSize;
    maxSize?: FloatingBrowserSize;
  } = {},
): FloatingBrowserRect {
  const hostWidth = resolveHostLength(host.width);
  const hostHeight = resolveHostLength(host.height);
  const constraints = resolveConstraints(
    { width: hostWidth, height: hostHeight },
    options.minSize ?? FLOATING_BROWSER_MIN_SIZE,
    options.maxSize ?? FLOATING_BROWSER_MAX_SIZE,
  );
  const hugged = hugAspectSize(
    {
      width: clamp(rect.width, constraints.minWidth, constraints.maxWidth),
      height: clamp(rect.height, constraints.minHeight, constraints.maxHeight),
    },
    constraints,
  );
  const minLeft = FLOATING_BROWSER_MARGIN_PX;
  const minTop = FLOATING_BROWSER_TOP_INSET_PX;
  const maxLeft = Math.max(minLeft, hostWidth - FLOATING_BROWSER_MARGIN_PX - hugged.width);
  const maxTop = Math.max(minTop, hostHeight - FLOATING_BROWSER_MARGIN_PX - hugged.height);

  return {
    left: clamp(rect.left, Math.min(minLeft, maxLeft), maxLeft),
    top: clamp(rect.top, Math.min(minTop, maxTop), maxTop),
    width: hugged.width,
    height: hugged.height,
  };
}

export function initialFloatingBrowserRect(
  host: FloatingBrowserHostSize,
  options: {
    defaultSize?: FloatingBrowserSize;
    minSize?: FloatingBrowserSize;
    maxSize?: FloatingBrowserSize;
  } = {},
): FloatingBrowserRect {
  const hostWidth = resolveHostLength(host.width);
  const hostHeight = resolveHostLength(host.height);
  const defaultSize = options.defaultSize ?? FLOATING_BROWSER_DEFAULT_SIZE;
  return clampFloatingBrowserRect(
    {
      left: hostWidth - FLOATING_BROWSER_MARGIN_PX - defaultSize.width,
      top: hostHeight - FLOATING_BROWSER_MARGIN_PX - defaultSize.height,
      width: defaultSize.width,
      height: defaultSize.height,
    },
    { width: hostWidth, height: hostHeight },
    options,
  );
}

export function moveFloatingBrowserRect(
  rect: FloatingBrowserRect,
  delta: { x: number; y: number },
  host: FloatingBrowserHostSize,
): FloatingBrowserRect {
  return clampFloatingBrowserRect(
    { ...rect, left: rect.left + delta.x, top: rect.top + delta.y },
    host,
  );
}

function resist(value: number, min: number, max: number, room: number): number {
  if (value >= min && value <= max) return value;
  const edge = value < min ? min : max;
  const over = Math.abs(value - edge);
  const give = (over * room * 0.55) / (room + 0.55 * over);
  return value < min ? edge - give : edge + give;
}

export function dragFloatingBrowserRect(
  rect: FloatingBrowserRect,
  delta: { x: number; y: number },
  host: FloatingBrowserHostSize,
): FloatingBrowserRect {
  const left = rect.left + delta.x;
  const top = rect.top + delta.y;
  const maxLeft = Math.max(FLOATING_BROWSER_MARGIN_PX, host.width - FLOATING_BROWSER_MARGIN_PX - rect.width);
  const maxTop = Math.max(FLOATING_BROWSER_TOP_INSET_PX, host.height - FLOATING_BROWSER_MARGIN_PX - rect.height);
  return {
    ...rect,
    left: resist(left, FLOATING_BROWSER_MARGIN_PX, maxLeft, rect.width),
    top: resist(top, FLOATING_BROWSER_TOP_INSET_PX, maxTop, rect.height),
  };
}

export function throwDistance(velocity: number): number {
  return (velocity / 1000) * (0.994 / (1 - 0.994));
}

export function resizeFloatingBrowserRect(
  rect: FloatingBrowserRect,
  input: { edge: FloatingBrowserResizeEdge; deltaX: number; deltaY: number },
  host: FloatingBrowserHostSize,
): FloatingBrowserRect {
  const clamped = clampFloatingBrowserRect(rect, host);
  const constraints = resolveConstraints(
    { width: resolveHostLength(host.width), height: resolveHostLength(host.height) },
    FLOATING_BROWSER_MIN_SIZE,
    FLOATING_BROWSER_MAX_SIZE,
  );
  const next = { ...clamped };
  const west = input.edge.includes('w');
  const north = input.edge.includes('n');
  const east = input.edge.includes('e');
  const south = input.edge.includes('s');

  const proposedWidth = west
    ? clamped.width - input.deltaX
    : east
      ? clamped.width + input.deltaX
      : clamped.width;
  const proposedHeight = north
    ? clamped.height - input.deltaY
    : south
      ? clamped.height + input.deltaY
      : clamped.height;

  const lock: 'width' | 'height' =
    east || west
      ? north || south
        ? Math.abs(proposedWidth / FLOATING_BROWSER_ASPECT_RATIO - proposedHeight) <=
          Math.abs(widthForHeight(proposedHeight) - proposedWidth)
          ? 'width'
          : 'height'
        : 'width'
      : 'height';

  const hugged = hugAspectSize({ width: proposedWidth, height: proposedHeight }, constraints, lock);
  next.width = hugged.width;
  next.height = hugged.height;
  if (west) next.left = clamped.left + clamped.width - next.width;
  if (north) next.top = clamped.top + clamped.height - next.height;
  return clampFloatingBrowserRect(next, host);
}

export function floatingBrowserResizeCursor(edge: FloatingBrowserResizeEdge): string {
  if (edge === 'n' || edge === 's') return 'ns-resize';
  if (edge === 'e' || edge === 'w') return 'ew-resize';
  if (edge === 'ne' || edge === 'sw') return 'nesw-resize';
  return 'nwse-resize';
}

function overlapsAvoidBounds(
  panel: FloatingBrowserRect,
  bounds: FloatingBrowserAvoidBounds | null | undefined,
  margin: number,
): boolean {
  if (!bounds) return false;
  return !(
    panel.left + panel.width <= bounds.left - margin ||
    panel.left >= bounds.right + margin ||
    panel.top + panel.height <= bounds.top - margin ||
    panel.top >= bounds.bottom + margin
  );
}

export function placeFloatingBrowserRect(
  rect: FloatingBrowserRect,
  host: FloatingBrowserHostSize,
  composer: FloatingBrowserAvoidBounds | null,
  sidePanel: FloatingBrowserAvoidBounds | null = null,
): FloatingBrowserRect {
  const panel = clampFloatingBrowserRect(rect, host);
  const margin = FLOATING_BROWSER_MARGIN_PX;
  if (!overlapsAvoidBounds(panel, composer, margin) && !overlapsAvoidBounds(panel, sidePanel, margin)) {
    return panel;
  }

  const candidates: FloatingBrowserRect[] = [];
  if (sidePanel) {
    const leftOfPanel = Math.floor(sidePanel.left - margin - panel.width);
    candidates.push({ ...panel, left: leftOfPanel, top: panel.top });
    if (composer) {
      candidates.push({ ...panel, left: leftOfPanel, top: Math.floor(composer.top - margin - panel.height) });
    }
    candidates.push({ ...panel, left: panel.left, top: Math.ceil(sidePanel.bottom + margin) });
    candidates.push({ ...panel, left: leftOfPanel, top: FLOATING_BROWSER_TOP_INSET_PX });
  }
  if (composer) {
    candidates.push({ ...panel, left: panel.left, top: Math.floor(composer.top - margin - panel.height) });
    candidates.push({ ...panel, left: margin, top: Math.floor(composer.top - margin - panel.height) });
    candidates.push({ ...panel, left: panel.left, top: Math.ceil(composer.bottom + margin) });
  }
  candidates.push({ ...panel, left: margin, top: Math.floor(host.height - margin - panel.height) });

  for (const raw of candidates) {
    const placed = clampFloatingBrowserRect(raw, host);
    if (!overlapsAvoidBounds(placed, composer, margin) && !overlapsAvoidBounds(placed, sidePanel, margin)) {
      return placed;
    }
  }

  const availableWidth = sidePanel ? Math.floor(sidePanel.left) : host.width;
  const availableHeight = composer ? Math.floor(composer.top) : host.height;
  if (availableWidth > margin * 2 && availableHeight > FLOATING_BROWSER_TOP_INSET_PX + margin) {
    const shrunk = clampFloatingBrowserRect(panel, { width: availableWidth, height: availableHeight });
    if (!overlapsAvoidBounds(shrunk, composer, margin) && !overlapsAvoidBounds(shrunk, sidePanel, margin)) {
      return shrunk;
    }
  }
  return { ...panel, width: 0, height: 0 };
}

export function isFloatingBrowserDragGesture(
  delta: { x: number; y: number },
  thresholdPx = FLOATING_BROWSER_DRAG_THRESHOLD_PX,
): boolean {
  return Math.hypot(delta.x, delta.y) >= thresholdPx;
}
