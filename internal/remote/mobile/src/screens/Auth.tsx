import { useState, useRef, useEffect } from 'react'
import jsQR from 'jsqr'
import { api, applyScannedLink, getBase, getToken } from '../api'
import { buildStamp } from '../buildInfo'
import { runDiagnostics, maskToken, DiagResult } from '../debug'
import { GlassPill, GlassSquircle } from '../ui'

export default function AuthScreen({ onDone }: { onDone: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [paste, setPaste] = useState('')
  const [scanning, setScanning] = useState(false)
  const [scanSupported, setScanSupported] = useState(false)
  const [showManual, setShowManual] = useState(false)
  const [showDiag, setShowDiag] = useState(false)
  const [diagRunning, setDiagRunning] = useState(false)
  const [diagResults, setDiagResults] = useState<DiagResult[] | null>(null)
  const [copied, setCopied] = useState(false)
  const videoRef = useRef<HTMLVideoElement>(null)
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const streamRef = useRef<MediaStream | null>(null)
  const scanLoop = useRef<number>(0)
  const stoppedRef = useRef(false)

  useEffect(() => {
    const supported =
      typeof navigator !== 'undefined' &&
      !!navigator.mediaDevices?.getUserMedia
    setScanSupported(supported)
    if (!supported) {
      setShowManual(true)
    }
    return () => stopScan()
  }, [])

  const verify = async () => {
    setBusy(true)
    setError(null)
    try {
      const s = await api.status()
      if (s.authenticated === false) {
        setError('That code did not work. Generate a fresh QR on your PC and try again.')
        setShowManual(true)
      } else {
        onDone()
        return
      }
    } catch (e) {
      setError(`Connection failed: ${e instanceof Error ? e.message : String(e)}`)
      setShowManual(true)
    } finally {
      setBusy(false)
    }
  }

  const runDiag = async () => {
    setDiagRunning(true)
    setDiagResults(null)
    try {
      setDiagResults(await runDiagnostics(getBase(), getToken()))
    } finally {
      setDiagRunning(false)
    }
  }

  const copyDiag = async () => {
    const payload = JSON.stringify({
      server: getBase(),
      token: maskToken(getToken()),
      results: diagResults,
    }, null, 2)
    try {
      await navigator.clipboard.writeText(payload)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      setError('Clipboard blocked. Screenshot this screen instead.')
    }
  }

  const handleLink = async (link: string) => {
    if (!applyScannedLink(link)) {
      setError('Could not read that QR. Try pasting the full link instead.')
      setShowManual(true)
      return
    }
    if (typeof navigator !== 'undefined' && 'vibrate' in navigator) {
      try { navigator.vibrate(50) } catch { /* ignore */ }
    }
    stopScan()
    await verify()
  }

  const stopScan = () => {
    stoppedRef.current = true
    cancelAnimationFrame(scanLoop.current)
    streamRef.current?.getTracks().forEach(t => t.stop())
    streamRef.current = null
    setScanning(false)
  }

  useEffect(() => {
    if (!scanning) return
    const video = videoRef.current
    const stream = streamRef.current
    if (!video || !stream) return
    video.srcObject = stream
    void video.play().catch(() => undefined)
  }, [scanning])

  const startScan = async () => {
    setError(null)
    stoppedRef.current = false
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: 'environment' },
        audio: false,
      })
      streamRef.current = stream
      setScanning(true)
      const tick = async () => {
        if (stoppedRef.current) return
        const videoEl = videoRef.current
        const canvas = canvasRef.current
        if (videoEl && canvas && videoEl.readyState === videoEl.HAVE_ENOUGH_DATA) {
          const w = videoEl.videoWidth
          const h = videoEl.videoHeight
          if (w > 0 && h > 0) {
            canvas.width = w
            canvas.height = h
            const ctx = canvas.getContext('2d', { willReadFrequently: true })
            if (ctx) {
              ctx.drawImage(videoEl, 0, 0, w, h)
              try {
                const frame = ctx.getImageData(0, 0, w, h)
                const code = jsQR(frame.data, w, h)
                if (code?.data) {
                  await handleLink(code.data)
                  return
                }
              } catch { /* keep scanning */ }
            }
          }
        }
        scanLoop.current = requestAnimationFrame(() => void tick())
      }
      scanLoop.current = requestAnimationFrame(() => void tick())
    } catch {
      setError('Camera access unavailable. Enter the link from your PC instead.')
      setShowManual(true)
    }
  }

  const title = busy ? 'Connecting' : scanning ? 'Looking for the code' : 'Connect your PC'
  const hint = busy ? 'One moment.' : scanning ? 'Keep it in frame.' : 'Just scan its code.'

  return (
    <div className="screen pair-screen">
      <div className="scroll pair-scroll">
        <GlassSquircle radius={48} fill="var(--pair-stage)" className="pair-stage" data-live={scanning}>
          <div className="pair-view">
            <div className="pair-dots" aria-hidden />
            {scanning ? <video ref={videoRef} playsInline muted autoPlay aria-label="Camera preview for scanning" /> : null}
            <svg className="pair-frame" viewBox="0 0 100 100" fill="none" aria-hidden>
              <path d="M2 24V16A14 14 0 0 1 16 2H24M76 2H84A14 14 0 0 1 98 16V24M98 76V84A14 14 0 0 1 84 98H76M24 98H16A14 14 0 0 1 2 84V76" />
            </svg>
          </div>
        </GlassSquircle>

        <div className="pair-copy" aria-live="polite">
          <h1>
            {title}
            <span>{hint}</span>
          </h1>
          <p>Find it in Settings, under Remote access.</p>
        </div>

        {error ? (
          <div className="pair-err" role="alert">
            {error}
          </div>
        ) : null}

        <div className="pair-actions">
          {scanSupported ? (
            scanning ? (
              <GlassPill as="button" height={54} fill="var(--glass-control)" className="pair-btn" onClick={stopScan}>
                Cancel
              </GlassPill>
            ) : (
              <GlassPill as="button" height={54} fill="var(--fg)" border={false} className="pair-btn pair-btn-main" onClick={() => void startScan()} disabled={busy}>
                Scan code
              </GlassPill>
            )
          ) : null}

          {showManual && !scanning ? (
            <GlassPill height={54} fill="var(--composer-fill)" className="pair-link">
              <input
                value={paste}
                onChange={(e) => setPaste(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleLink(paste)
                }}
                inputMode="url"
                autoCapitalize="off"
                autoCorrect="off"
                aria-label="Link from your PC"
                placeholder="Paste the link from your PC"
              />
              {paste.trim() ? (
                <button type="button" onClick={() => void handleLink(paste)} disabled={busy}>
                  Connect
                </button>
              ) : null}
            </GlassPill>
          ) : null}
        </div>

        <div className="pair-more" style={scanning ? { visibility: 'hidden' } : undefined}>
          {showManual ? null : (
            <button type="button" onClick={() => setShowManual(true)}>
              Use a link
            </button>
          )}
          <button
            type="button"
            aria-expanded={showDiag}
            onClick={() => {
              setShowDiag((v) => !v)
              if (!showDiag && !diagResults) void runDiag()
            }}
          >
            {showDiag ? 'Hide check' : 'Check connection'}
          </button>
        </div>

        {showDiag && !scanning ? (
          <div className="pair-diag">
            <div>Server: {getBase() || 'none saved'}</div>
            <div>Token: {maskToken(getToken())}</div>
            {diagRunning ? <div className="when">Running checks…</div> : null}
            {diagResults?.map((r, i) => (
              <div key={i}>
                <span style={{ color: r.ok ? 'var(--ok)' : 'var(--fault)', fontWeight: 600 }}>{r.ok ? 'Passed' : 'Failed'}</span> {r.name}
                <div className="when">{r.detail}</div>
              </div>
            ))}
            <div className="pair-more">
              <button type="button" onClick={() => void runDiag()} disabled={diagRunning}>
                Run again
              </button>
              {diagResults ? (
                <button type="button" onClick={() => void copyDiag()}>
                  {copied ? 'Copied' : 'Copy results'}
                </button>
              ) : null}
            </div>
          </div>
        ) : null}

        <p className="pair-build">{buildStamp()}</p>
        <canvas ref={canvasRef} style={{ display: 'none' }} />
      </div>
    </div>
  )
}
