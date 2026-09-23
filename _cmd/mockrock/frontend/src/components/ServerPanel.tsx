import { useState, useEffect, useRef } from 'react'
import { Events } from '@wailsio/runtime'
import * as VoiceService from '@bindings/voiceservice.js'

export interface VoiceConfig {
  host: string
  port: number
  outDir: string
  serverDir: string
  uv: string
  syncExtra: string
}

interface Props {
  config: VoiceConfig
  onChange: (patch: Partial<VoiceConfig>) => void
}

const MAX_LINES = 2000
const LOG_OPEN_KEY = 'mockrock.voice.serverLogOpen'

const STATE_LABELS: Record<string, string> = {
  stopped: 'Stopped',
  syncing: 'Syncing',
  starting: 'Starting',
  running: 'Running',
  stopping: 'Stopping',
}

const loadLogOpen = () => {
  try { return localStorage.getItem(LOG_OPEN_KEY) !== '0' } catch { return true }
}

// Irodori-TTS サーバの起動・停止と出力の表示
export default function ServerPanel({ config, onChange }: Props) {
  const [state, setState] = useState('stopped')
  const [error, setError] = useState('')
  const [reachable, setReachable] = useState<'unknown' | 'ok' | 'ng'>('unknown')
  const [logs, setLogs] = useState<string[]>([])
  const [logOpen, setLogOpen] = useState(loadLogOpen)
  const logRef = useRef<HTMLDivElement>(null)
  const stickRef = useRef(true)

  useEffect(() => {
    VoiceService.GetServerStatus().then((s: any) => setState(s.state))
    VoiceService.GetServerLog().then((l: any) => setLogs(l ?? []))

    const offLog = Events.On('voice-server-log', (event: any) => {
      setLogs(prev => {
        const next = [...prev, event.data as string]
        return next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next
      })
    })
    const offState = Events.On('voice-server-state', (event: any) => {
      const d = event.data
      setState(d.state)
      setError(d.error || '')
    })
    return () => { offLog(); offState() }
  }, [])

  useEffect(() => {
    try { localStorage.setItem(LOG_OPEN_KEY, logOpen ? '1' : '0') } catch { /* 無視 */ }
  }, [logOpen])

  // 起動中は running になるまで、それ以外はホスト・ポートの変更や状態の変化で到達確認する
  useEffect(() => {
    if (!config.port) return
    const t = setTimeout(() => {
      VoiceService.CheckServer()
        .then(() => setReachable('ok'))
        .catch(() => setReachable('ng'))
    }, 400)
    return () => clearTimeout(t)
  }, [config.host, config.port, state])

  // 末尾を見ているときだけ自動で追従する
  useEffect(() => {
    const el = logRef.current
    if (el && stickRef.current) el.scrollTop = el.scrollHeight
  }, [logs, logOpen])

  const handleLogScroll = () => {
    const el = logRef.current
    if (!el) return
    stickRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24
  }

  const call = async (fn: () => Promise<void>) => {
    setError('')
    try {
      await fn()
    } catch (e: any) {
      setError(e?.message ?? String(e))
    }
  }

  const handleSelectDir = async () => {
    try {
      const path = await VoiceService.SelectServerDirectory()
      if (path) onChange({ serverDir: path as string })
    } catch (e) {
      console.error(e)
    }
  }

  const handleSelectUV = async () => {
    try {
      const path = await VoiceService.SelectUVBinary()
      if (path) onChange({ uv: path as string })
    } catch (e) {
      console.error(e)
    }
  }

  const busy = state !== 'stopped'
  const external = !busy && reachable === 'ok'
  const statusLabel = external ? 'Running (external)' : (STATE_LABELS[state] ?? state)

  return (
    <div className="transcribe-panel server-panel">
      <div className="voice-section-header server-header">
        <h3>Server</h3>
        <span className={`server-state ${external ? 'external' : state}`}>{statusLabel}</span>
      </div>

      <div className="form-row server-addr-row">
        <div className="server-host">
          <label>Host:</label>
          <input value={config.host} onChange={e => onChange({ host: e.target.value })} disabled={busy} />
        </div>
        <div className="server-port">
          <label>Port:</label>
          <input type="number" min={1} max={65535} value={config.port || ''}
            onChange={e => onChange({ port: parseInt(e.target.value, 10) || 0 })} disabled={busy} />
        </div>
        <span className={`voice-server-status ${reachable}`}
          title={reachable === 'ok' ? 'Connected' : reachable === 'ng' ? 'Not reachable' : ''} />
      </div>

      <div className="form-row">
        <label>Irodori-TTS:</label>
        <div className="input-with-btn">
          <input value={config.serverDir} onChange={e => onChange({ serverDir: e.target.value })} disabled={busy} />
          <button onClick={handleSelectDir} disabled={busy}>...</button>
        </div>
      </div>

      <div className="form-row server-uv-row">
        <div className="server-uv">
          <label>uv:</label>
          <div className="input-with-btn">
            <input value={config.uv} onChange={e => onChange({ uv: e.target.value })}
              placeholder="auto" disabled={busy} />
            <button onClick={handleSelectUV} disabled={busy}>...</button>
          </div>
        </div>
        <div className="server-extra">
          <label>Extra:</label>
          <input value={config.syncExtra} onChange={e => onChange({ syncExtra: e.target.value })} disabled={busy} />
        </div>
      </div>

      <div className="server-actions">
        {state === 'stopped' ? (
          <button className="primary" onClick={() => call(VoiceService.StartServer)}
            disabled={!config.serverDir || external}>Start</button>
        ) : (
          <button className="stop-btn" onClick={() => call(VoiceService.StopServer)}
            disabled={state === 'stopping'}>Stop</button>
        )}
        <button onClick={() => call(VoiceService.SyncServer)} disabled={busy || !config.serverDir}>Sync</button>
        <button className={logOpen ? 'active' : ''} onClick={() => setLogOpen(v => !v)}>Log</button>
      </div>

      {error && <div className="server-error">{error}</div>}

      {logOpen && (
        <div className="server-log" ref={logRef} onScroll={handleLogScroll}>
          {logs.map((l, i) => <div key={i}>{l}</div>)}
        </div>
      )}
    </div>
  )
}
