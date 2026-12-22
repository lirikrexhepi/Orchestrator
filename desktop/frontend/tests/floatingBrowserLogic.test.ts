import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  FLOATING_BROWSER_DEFAULT_SIZE,
  FLOATING_BROWSER_MARGIN_PX,
  FLOATING_BROWSER_TOP_INSET_PX,
  initialFloatingBrowserRect,
  placeFloatingBrowserRect,
  type FloatingBrowserAvoidBounds,
  type FloatingBrowserRect,
} from '../src/components/browser/floatingBrowserLogic.ts';

function intersects(a: FloatingBrowserRect, b: FloatingBrowserAvoidBounds, margin: number): boolean {
  if (a.width === 0 || a.height === 0) return false;
  return !(
    a.left + a.width <= b.left - margin ||
    a.left >= b.right + margin ||
    a.top + a.height <= b.top - margin ||
    a.top >= b.bottom + margin
  );
}

test('docks floating preview clear of both tall right side panel and composer', () => {
  const host = { width: 1388, height: 900 };
  const sidePanel: FloatingBrowserAvoidBounds = { left: 1064, right: 1364, top: 84, bottom: 720 };
  const composer: FloatingBrowserAvoidBounds = { left: 374, right: 1014, top: 760, bottom: 876 };
  const initial = initialFloatingBrowserRect(host, { defaultSize: FLOATING_BROWSER_DEFAULT_SIZE });

  const placed = placeFloatingBrowserRect(initial, host, composer, sidePanel);

  assert.ok(placed.width > 0 && placed.height > 0);
  assert.equal(intersects(placed, sidePanel, FLOATING_BROWSER_MARGIN_PX), false);
  assert.equal(intersects(placed, composer, FLOATING_BROWSER_MARGIN_PX), false);
  assert.ok(placed.top >= FLOATING_BROWSER_TOP_INSET_PX);
  assert.ok(placed.left + placed.width <= sidePanel.left - FLOATING_BROWSER_MARGIN_PX);
});

test('docks floating preview clear of side panel and composer at 1280x800', () => {
  const host = { width: 1228, height: 800 };
  const sidePanel: FloatingBrowserAvoidBounds = { left: 904, right: 1204, top: 84, bottom: 630 };
  const composer: FloatingBrowserAvoidBounds = { left: 294, right: 934, top: 660, bottom: 776 };
  const initial = initialFloatingBrowserRect(host);

  const placed = placeFloatingBrowserRect(initial, host, composer, sidePanel);

  assert.ok(placed.width > 0 && placed.height > 0);
  assert.equal(intersects(placed, sidePanel, FLOATING_BROWSER_MARGIN_PX), false);
  assert.equal(intersects(placed, composer, FLOATING_BROWSER_MARGIN_PX), false);
});

test('keeps preview clear when dragged into the right side panel', () => {
  const host = { width: 1600, height: 960 };
  const sidePanel: FloatingBrowserAvoidBounds = { left: 1276, right: 1576, top: 84, bottom: 780 };
  const composer: FloatingBrowserAvoidBounds = { left: 480, right: 1120, top: 820, bottom: 936 };
  const draggedIntoPanel: FloatingBrowserRect = { left: 1200, top: 300, width: 340, height: 213 };

  const placed = placeFloatingBrowserRect(draggedIntoPanel, host, composer, sidePanel);

  assert.equal(intersects(placed, sidePanel, FLOATING_BROWSER_MARGIN_PX), false);
  assert.equal(intersects(placed, composer, FLOATING_BROWSER_MARGIN_PX), false);
});

test('leaves preview in bottom-right when short side panel does not overlap', () => {
  const host = { width: 1868, height: 1080 };
  const sidePanel: FloatingBrowserAvoidBounds = { left: 1544, right: 1844, top: 84, bottom: 520 };
  const composer: FloatingBrowserAvoidBounds = { left: 614, right: 1254, top: 940, bottom: 1056 };
  const initial = initialFloatingBrowserRect(host);

  const placed = placeFloatingBrowserRect(initial, host, composer, sidePanel);

  assert.deepEqual(placed, initial);
});

test('shrinks cleanly to stay clear when viewport is very tight', () => {
  const host = { width: 720, height: 500 };
  const sidePanel: FloatingBrowserAvoidBounds = { left: 400, right: 700, top: 84, bottom: 380 };
  const composer: FloatingBrowserAvoidBounds = { left: 60, right: 660, top: 390, bottom: 480 };
  const initial = initialFloatingBrowserRect(host);

  const placed = placeFloatingBrowserRect(initial, host, composer, sidePanel);

  if (placed.width > 0) {
    assert.equal(intersects(placed, sidePanel, FLOATING_BROWSER_MARGIN_PX), false);
    assert.equal(intersects(placed, composer, FLOATING_BROWSER_MARGIN_PX), false);
  } else {
    assert.equal(placed.height, 0);
  }
});
