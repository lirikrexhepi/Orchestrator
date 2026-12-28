import { useEffect, useState } from 'react'
import { Activity, Coffee, Power, Unplug } from '../../icons'
import { SheetList, SheetNote, SheetRow } from '../../components/sheet'
import { ICON_STROKE } from '../../components/chrome/BarButton'
import { MorphButtons } from '../../ui/glass/MorphButtons'
import { api, getBase, setBase, setToken } from '../../api'
import { useStore } from '../../store'
import { GlassSwitch } from '../../ui'
import { setKeepAwake, useKeepAwake } from '../../keepAwake'
import { clearRoute } from '../../platform/route'
import desktopImg from '../../assets/devices/desktop.webp'
import laptopImg from '../../assets/devices/laptop.webp'
import phoneImg from '../../assets/devices/phone.webp'

function computerImage(name?: string, os?: string): string {
  const n = (name || '').toLowerCase()
  const o = (os || '').toLowerCase()
  if (/laptop|macbook|book|thinkpad|xps|surface|air|notebook/.test(n)) return laptopImg
  if (/desktop|imac|studio|mini|tower|workstation|\bpc\b/.test(n)) return desktopImg
  return o === 'darwin' ? laptopImg : desktopImg
}

export function PcSection({ onOpenStats }: { onOpenStats?: () => void }) {
  const connection = useStore((s) => s.connection)
  const base = (getBase() || window.location.origin).replace(/^https?:\/\//, '')
  const [canPowerOff, setCanPowerOff] = useState(false)
  const [deviceName, setDeviceName] = useState('')
  const [deviceOS, setDeviceOS] = useState('')
  const [power, setPower] = useState<'idle' | 'sending' | 'done' | string>('idle')
  const keepAwake = useKeepAwake()

  useEffect(() => {
    api
      .status()
      .then((s) => {
        setCanPowerOff(Boolean(s.canPowerOff))
        if (s.deviceName) setDeviceName(s.deviceName)
        if (s.deviceOS) setDeviceOS(s.deviceOS)
      })
      .catch(() => setCanPowerOff(false))
  }, [])

  const shutdown = () => {
    setPower('sending')
    api
      .shutdownPC()
      .then(() => setPower('done'))
      .catch((e: unknown) => setPower(e instanceof Error ? e.message : 'Shutdown failed'))
  }

  const disconnect = () => {
    setToken('')
    setBase('')
    clearRoute()
    window.location.reload()
  }

  const powerLabel = power === 'sending' ? 'Shutting down' : power === 'done' ? 'PC is off' : 'Shut down PC'
  const powerError = power !== 'idle' && power !== 'sending' && power !== 'done' ? power : null
  const status = connection === 'live' ? 'Connected' : connection === 'connecting' ? 'Connecting' : 'Offline'

  return (
    <>
      <div className="device-grid">
        <div className="device-card">
          <div className="device-card-media">
            <img src={computerImage(deviceName, deviceOS)} alt="" draggable={false} className="device-card-img" />
          </div>
          <div className="device-card-meta">
            <span className="device-card-name">{deviceName || 'This PC'}</span>
            <span className="device-card-status">
              <span className={`device-card-dot${connection === 'live' ? ' online' : ''}`} />
              {status}
            </span>
          </div>
        </div>
        <div className="device-card">
          <div className="device-card-media">
            <img src={phoneImg} alt="" draggable={false} className="device-card-img" />
          </div>
          <div className="device-card-meta">
            <span className="device-card-name">This phone</span>
            <span className="device-card-status">
              <span className={`device-card-dot${connection === 'live' ? ' online' : ''}`} />
              {connection === 'live' ? 'Connected' : 'Offline'}
            </span>
          </div>
        </div>
      </div>

      <SheetList>
        {onOpenStats ? (
          <SheetRow
            icon={Activity}
            label="CPU & RAM telemetry"
            chevron
            onClick={onOpenStats}
          />
        ) : null}
        <SheetRow
          icon={Coffee}
          label="Keep awake while open"
          trailing={<GlassSwitch label="Keep the PC awake while this app is open" checked={keepAwake} onChange={setKeepAwake} />}
        />
      </SheetList>
      <SheetList>
        {canPowerOff ? (
          <SheetRow
            icon={Power}
            label={powerLabel}
            tone="danger"
            trailing={
              <MorphButtons
                className="row-morph"
                size={36}
                anchor="end"
                inset={18}
                items={[
                  {
                    id: 'shutdown',
                    label: 'Shut down PC',
                    icon: <Power size={20} strokeWidth={ICON_STROKE} />,
                    tone: 'danger',
                    disabled: power === 'sending' || power === 'done',
                    actions: [
                      { id: 'shutdown', label: 'Shut down', tone: 'danger', onSelect: shutdown },
                      { id: 'cancel', label: 'Cancel', dismiss: true },
                    ],
                  },
                ]}
              />
            }
          />
        ) : null}
        <SheetRow
          icon={Unplug}
          label="Disconnect this phone"
          tone="danger"
          trailing={
            <MorphButtons
              className="row-morph"
              size={36}
              anchor="end"
              inset={18}
              items={[
                {
                  id: 'disconnect',
                  label: 'Disconnect this phone',
                  icon: <Unplug size={20} strokeWidth={ICON_STROKE} />,
                  tone: 'danger',
                  actions: [
                    { id: 'disconnect', label: 'Disconnect', tone: 'danger', onSelect: disconnect },
                    { id: 'cancel', label: 'Cancel', dismiss: true },
                  ],
                },
              ]}
            />
          }
        />
      </SheetList>
      <SheetNote tone={powerError ? 'error' : undefined}>{powerError ?? `${status} · ${base}`}</SheetNote>
    </>
  )
}
