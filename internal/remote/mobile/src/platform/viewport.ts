const KEYBOARD_THRESHOLD = 120
const GLIDE_MS = 320
const GLIDE_EASE = 'cubic-bezier(0.22, 0.9, 0.3, 1)'
const HEAL_DELAY = 140

function insideScroller(target: EventTarget | null): boolean {
  let el = target instanceof Element ? target : null
  while (el && el !== document.body) {
    const style = getComputedStyle(el)
    if (/(auto|scroll)/.test(style.overflowY) && el.scrollHeight > el.clientHeight + 1) return true
    if (/(auto|scroll)/.test(style.overflowX) && el.scrollWidth > el.clientWidth + 1) return true
    el = el.parentElement
  }
  return false
}

function editableTarget(target: EventTarget | null): boolean {
  const el = target instanceof Element ? target.closest('textarea, input, [contenteditable="true"]') : null
  return el !== null && el === document.activeElement
}

function selecting(): boolean {
  const active = document.activeElement
  if (active instanceof HTMLTextAreaElement || active instanceof HTMLInputElement) {
    try {
      if (active.selectionStart !== null && active.selectionStart !== active.selectionEnd) return true
    } catch {
      return false
    }
  }
  const selection = document.getSelection()
  return Boolean(selection && !selection.isCollapsed)
}

function panLock() {
  let allow = true
  const onStart = (e: TouchEvent) => {
    allow = insideScroller(e.target) || editableTarget(e.target)
  }
  const onMove = (e: TouchEvent) => {
    if (!allow && e.cancelable && !selecting()) e.preventDefault()
  }
  return {
    on() {
      document.addEventListener('touchstart', onStart, { passive: true })
      document.addEventListener('touchmove', onMove, { passive: false })
    },
    off() {
      document.removeEventListener('touchstart', onStart)
      document.removeEventListener('touchmove', onMove)
    },
  }
}

function currentShift(el: HTMLElement): number {
  const transform = getComputedStyle(el).transform
  if (!transform || transform === 'none') return 0
  return new DOMMatrixReadOnly(transform).m42
}

function glide(selector: string, from: number) {
  if (Math.abs(from) < 1) return
  document.querySelectorAll<HTMLElement>(selector).forEach((el) => {
    const start = from + currentShift(el)
    el.getAnimations().forEach((a) => {
      if (a.id === 'kb-glide') a.cancel()
    })
    const anim = el.animate([{ transform: `translateY(${start}px)` }, { transform: 'translateY(0px)' }], {
      duration: GLIDE_MS,
      easing: GLIDE_EASE,
    })
    anim.id = 'kb-glide'
  })
}

function healViewport() {
  const root = document.getElementById('root')
  if (!root) return
  const scrollers = Array.from(document.querySelectorAll<HTMLElement>('.chat-scroll'))
  const positions = scrollers.map((s) => s.scrollTop)
  root.style.display = 'none'
  void root.offsetHeight
  root.style.display = ''
  scrollers.forEach((s, i) => {
    s.scrollTop = positions[i]
  })
}

function isStandalone(): boolean {
  const nav = navigator as Navigator & { standalone?: boolean }
  if (nav.standalone === true) return true
  if (typeof matchMedia === 'function') {
    return matchMedia('(display-mode: standalone)').matches || matchMedia('(display-mode: fullscreen)').matches
  }
  return false
}

export function trackVisualViewport(): () => void {
  const vv = window.visualViewport
  const root = document.documentElement
  const standalone = isStandalone()
  root.dataset.standalone = standalone ? 'true' : 'false'
  if (!vv) return () => undefined
  const lock = panLock()
  let resting = Math.max(vv.height, window.innerHeight)
  let width = vv.width
  let open = false
  let top = vv.offsetTop
  let height = vv.height
  let healTimer = 0
  let healedThisCycle = false
  const settleTimers: number[] = []

  const clearSettleTimers = () => {
    while (settleTimers.length > 0) window.clearTimeout(settleTimers.pop())
  }

  const write = () => {
    if (open) {
      root.style.setProperty('--app-h', `${height}px`)
      root.style.setProperty('--app-y', `${top}px`)
    } else {
      root.style.removeProperty('--app-h')
      root.style.removeProperty('--app-y')
    }
  }

  const reconcileShell = (resetResting = false) => {
    if (open || vv.scale > 1.01) return
    window.scrollTo(0, 0)
    const measured = Math.max(vv.height, window.innerHeight)
    resting = resetResting ? measured : Math.max(resting, measured)
    write()
    if (!standalone || healedThisCycle) return
    const shell = document.querySelector<HTMLElement>('.shell')
    if (!shell) return
    const shellHeight = shell.getBoundingClientRect().height
    if (measured - shellHeight > 4) {
      healedThisCycle = true
      healViewport()
    }
  }

  const scheduleReconcile = () => {
    clearSettleTimers()
    healedThisCycle = false
    requestAnimationFrame(() => reconcileShell())
    settleTimers.push(window.setTimeout(() => reconcileShell(), 150))
    settleTimers.push(window.setTimeout(() => reconcileShell(), 450))
  }

  const apply = () => {
    if (vv.scale > 1.01) return
    const rotated = Math.abs(vv.width - width) > 1
    if (rotated) {
      width = vv.width
      resting = Math.max(vv.height, window.innerHeight)
      healedThisCycle = false
    }
    resting = Math.max(resting, vv.height, window.innerHeight)
    const nextTop = vv.offsetTop
    const nextHeight = vv.height
    const bottomShift = top + height - nextTop - nextHeight
    const topShift = top - nextTop
    top = nextTop
    height = nextHeight
    if (!rotated) {
      glide('[data-kb-follow="bottom"]', bottomShift)
      glide('[data-kb-follow="top"]', topShift)
    }
    const next = resting - vv.height > KEYBOARD_THRESHOLD
    if (next !== open) {
      open = next
      root.classList.toggle('kb-open', open)
      if (open) {
        window.clearTimeout(healTimer)
        healedThisCycle = false
        lock.on()
      } else {
        lock.off()
        window.scrollTo(0, 0)
        healTimer = window.setTimeout(() => {
          if (resting - vv.height > 4) healViewport()
        }, HEAL_DELAY)
      }
    }
    write()
  }

  const onVisible = () => {
    if (document.visibilityState !== 'visible') return
    apply()
    scheduleReconcile()
  }

  const onPageShow = () => {
    apply()
    scheduleReconcile()
  }

  const onFocus = () => {
    if (!open) reconcileShell()
  }

  const onOrientation = () => {
    requestAnimationFrame(() => {
      apply()
      reconcileShell(true)
    })
  }

  vv.addEventListener('resize', apply)
  vv.addEventListener('scroll', apply)
  window.addEventListener('resize', apply)
  window.addEventListener('pageshow', onPageShow)
  window.addEventListener('focus', onFocus)
  window.addEventListener('orientationchange', onOrientation)
  document.addEventListener('visibilitychange', onVisible)
  write()
  scheduleReconcile()
  return () => {
    vv.removeEventListener('resize', apply)
    vv.removeEventListener('scroll', apply)
    window.removeEventListener('resize', apply)
    window.removeEventListener('pageshow', onPageShow)
    window.removeEventListener('focus', onFocus)
    window.removeEventListener('orientationchange', onOrientation)
    document.removeEventListener('visibilitychange', onVisible)
    lock.off()
    window.clearTimeout(healTimer)
    clearSettleTimers()
  }
}
