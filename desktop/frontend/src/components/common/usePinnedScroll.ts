import { useEffect, useRef, type RefObject } from 'react';

interface PinnedScrollOptions {
  /** Distance from the bottom that still counts as being at it. Default 48. */
  near?: number;
  /** How new content reaches the bottom: smooth glide, retargeted on every arrival. */
  scroll?: (el: HTMLElement, top: number) => void;
  /** Explicit pin (message sent): snap instantly instead of gliding. Defaults to scroll. */
  snap?: (el: HTMLElement, top: number) => void;
  /** Called when the user takes over; use it to cancel an in-flight programmatic glide. */
  onUnpin?: () => void;
  element?: HTMLElement | null;
}

type PinListener = () => void;

const pinListeners = new Set<PinListener>();

/**
 * Sends every pinned feed to the bottom. Sending a message is an explicit
 * intent to be there: the sender calls this right after dispatching, so the
 * follow effect below lands on a pinned feed once the bubble renders.
 */
export function requestPinToBottom() {
  pinListeners.forEach((pin) => pin());
}

/**
 * Keeps a streaming feed glued to the bottom while the user is down there,
 * and leaves them alone once they scroll up to read.
 *
 * Follow motion always goes through `scroll` (smooth glide), never a hard
 * jump, so each streamed chunk retargets one continuous motion instead of
 * snapping. Only the explicit send-pin goes through `snap`.
 *
 * Gestures unpin, arrivals re-pin, and programmatic glides never unpin: a
 * glide that lands short while content is still growing must not kill the
 * follow, which is what stranded feeds mid-stream. A resize observer covers
 * late growth (images, highlights) that lands with no new data.
 */
function maxScrollTop(el: HTMLElement): number {
  return Math.max(0, el.scrollHeight - el.clientHeight);
}

export function usePinnedScroll(
  targetRef: RefObject<HTMLElement | null>,
  followInputs: unknown[],
  options: PinnedScrollOptions = {},
) {
  const { near = 48, element } = options;
  const pinned = useRef(true);
  const lastTopRef = useRef(0);
  const programmaticRef = useRef<{ top: number; until: number } | null>(null);
  const scrollRef = useRef(options.scroll);
  scrollRef.current = options.scroll;
  const snapRef = useRef(options.snap);
  snapRef.current = options.snap;
  const unpinRef = useRef(options.onUnpin);
  unpinRef.current = options.onUnpin;

  const markProgrammatic = (top: number) => {
    programmaticRef.current = { top, until: performance.now() + 80 };
  };

  const followInstant = () => {
    const el = element ?? targetRef.current;
    if (!el || !pinned.current) return;
    const top = maxScrollTop(el);
    markProgrammatic(top);
    if (snapRef.current) snapRef.current(el, top);
    else el.scrollTop = top;
    lastTopRef.current = el.scrollTop;
  };

  useEffect(() => {
    followInstant();
    // Follow inputs intentionally drive this, like the blocks array.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, followInputs);

  useEffect(() => {
    const el = element ?? targetRef.current;
    if (!el) return;
    const distance = () => Math.max(0, el.scrollHeight - el.scrollTop - el.clientHeight);
    const pin = () => {
      pinned.current = true;
      const top = maxScrollTop(el);
      markProgrammatic(top);
      const fn = snapRef.current ?? scrollRef.current;
      if (fn) fn(el, top);
      else el.scrollTop = top;
      lastTopRef.current = el.scrollTop;
    };
    pinListeners.add(pin);
    lastTopRef.current = el.scrollTop;
    let lastHeight = el.scrollHeight;
    let lastDist = distance();
    let touchY: number | null = null;
    let intendsDown = false;
    let pointerOnScrollbar = false;
    const intent = (down: boolean) => {
      intendsDown = down;
    };
    const release = (cancelGlide: boolean) => {
      intendsDown = false;
      if (!pinned.current) return;
      pinned.current = false;
      if (cancelGlide) unpinRef.current?.();
    };
    const onWheel = (event: WheelEvent) => {
      if (event.ctrlKey) return;
      if (event.deltaY < 0) {
        release(true);
      } else if (event.deltaY > 0) {
        intent(true);
      }
    };
    const onTouchStart = (event: TouchEvent) => {
      touchY = event.touches[0]?.clientY ?? null;
    };
    const onTouchMove = (event: TouchEvent) => {
      const y = event.touches[0]?.clientY;
      if (y === undefined || touchY === null) return;
      if (y > touchY + 2) {
        release(true);
        touchY = y;
      } else if (y < touchY - 1) {
        intent(true);
        touchY = y;
      }
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'ArrowUp' || event.key === 'PageUp' || event.key === 'Home' || (event.key === ' ' && event.shiftKey)) {
        release(true);
      } else if (event.key === 'ArrowDown' || event.key === 'PageDown' || event.key === 'End' || (event.key === ' ' && !event.shiftKey)) {
        intent(true);
      }
    };
    const onPointerDown = (event: MouseEvent) => {
      const rect = el.getBoundingClientRect();
      pointerOnScrollbar = event.clientX - rect.left >= el.clientWidth;
      // Never assume downward intent on mousedown (user may be grabbing the scrollbar to drag up).
      intent(false);
      if (distance() > near) release(true);
    };
    const onPointerUp = () => {
      pointerOnScrollbar = false;
    };
    const onScroll = () => {
      const top = el.scrollTop;
      const currHeight = el.scrollHeight;
      const currDist = distance();
      const movedUp = top < lastTopRef.current - 1;
      const movedDown = top > lastTopRef.current + 1;
      const heightDelta = currHeight - lastHeight;
      const distDecreased = currDist < lastDist - 1;

      const prog = programmaticRef.current;
      const isProgMatch = prog !== null && performance.now() < prog.until && Math.abs(top - prog.top) <= 2;

      lastTopRef.current = top;
      lastHeight = currHeight;
      lastDist = currDist;

      if (isProgMatch) return;

      if (movedUp && currDist > 2) {
        release(true);
        return;
      }

      if (movedDown) {
        if (pointerOnScrollbar) {
          intent(true);
        }
        // Ignore prepend / MVCP shifts where scrollHeight grew without reducing distance to the bottom.
        const isContentShiftOnly = heightDelta > 4 && !distDecreased;
        if (!isContentShiftOnly && currDist <= near && intendsDown) {
          pinned.current = true;
        }
      }
    };
    const content = el.firstElementChild ?? el;
    const ro = new ResizeObserver(() => {
      lastHeight = el.scrollHeight;
      lastDist = distance();
      if (!pinned.current) return;
      const top = maxScrollTop(el);
      markProgrammatic(top);
      if (snapRef.current) snapRef.current(el, top);
      else el.scrollTop = top;
      lastTopRef.current = el.scrollTop;
      lastHeight = el.scrollHeight;
      lastDist = distance();
    });
    el.addEventListener('wheel', onWheel, { passive: true, capture: true });
    el.addEventListener('touchstart', onTouchStart, { passive: true, capture: true });
    el.addEventListener('touchmove', onTouchMove, { passive: true, capture: true });
    el.addEventListener('mousedown', onPointerDown);
    window.addEventListener('mouseup', onPointerUp);
    el.addEventListener('keydown', onKey);
    el.addEventListener('scroll', onScroll, { passive: true });
    ro.observe(content);
    return () => {
      pinListeners.delete(pin);
      el.removeEventListener('wheel', onWheel, { capture: true });
      el.removeEventListener('touchstart', onTouchStart, { capture: true });
      el.removeEventListener('touchmove', onTouchMove, { capture: true });
      el.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('mouseup', onPointerUp);
      el.removeEventListener('keydown', onKey);
      el.removeEventListener('scroll', onScroll);
      ro.disconnect();
    };
  }, [near, element]);
}
