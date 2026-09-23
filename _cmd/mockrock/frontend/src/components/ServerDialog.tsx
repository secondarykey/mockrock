import { useEffect, useRef } from 'react'
import * as VoiceService from '@bindings/voiceservice.js'
import Modal from './Modal'
import { VoiceConfig } from './voice'
import { ServerHandle, SERVER_STATE_LABELS } from './useServer'

interface Props {
  config: VoiceConfig
  onChange: (patch: Partial<VoiceConfig>) => void
  server: ServerHandle
  onClose: () => void
}

// Irodori-TTS サーバの設定・起動停止・出力、および音声の出力先
export default function ServerDialog({ config, onChange, server, onClose }: Props) {
  const logRef = useRef<HTMLDivElement>(null)
  const stickRef = useRef(true)

  // 末尾を見ているときだけ自動で追従する
  useEffect(() => {
    const el = logRef.current
    if (el && stickRef.current) el.scrollTop = el.scrollHeight
  }, [server.logs])

  const handleLogScroll = () => {
    const el = logRef.current
    if (!el) return
    stickRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24
  }

  const pick = async (fn: () => Promise<string>, key: keyof VoiceConfig) => {
    try {
      const path = await fn()
      if (path) onChange({ [key]: path } as Partial<VoiceConfig>)
    } catch (e) {
      console.error(e)
    }
  }

  const { state } = server
  const busy = state !== 'stopped' && state !== 'external'
  const locked = state !== 'stopped'

  return (
    <Modal
      className="server-dialog"
      title={<>Server <span className={`server-state ${state}`}>{SERVER_STATE_LABELS[state] ?? state}</span></>}
      onClose={onClose}
    >
      <div className="server-dialog-body">
        <div className="server-settings">
          <div className="form-row server-addr-row">
            <div className="server-host">
              <label>Host:</label>
              <input value={config.host} onChange={e => onChange({ host: e.target.value })} disabled={locked} />
            </div>
            <div className="server-port">
              <label>Port:</label>
              <input type="number" min={1} max={65535} value={config.port || ''}
                onChange={e => onChange({ port: parseInt(e.target.value, 10) || 0 })} disabled={locked} />
            </div>
          </div>

          <div className="form-row">
            <label>Irodori-TTS:</label>
            <div className="input-with-btn">
              <input value={config.serverDir} onChange={e => onChange({ serverDir: e.target.value })} disabled={locked} />
              <button onClick={() => pick(VoiceService.SelectServerDirectory, 'serverDir')} disabled={locked}>...</button>
            </div>
          </div>

          <div className="form-row server-uv-row">
            <div className="server-uv">
              <label>uv:</label>
              <div className="input-with-btn">
                <input value={config.uv} onChange={e => onChange({ uv: e.target.value })}
                  placeholder="auto" disabled={locked} />
                <button onClick={() => pick(VoiceService.SelectUVBinary, 'uv')} disabled={locked}>...</button>
              </div>
            </div>
            <div className="server-extra">
              <label>Extra:</label>
              <input value={config.syncExtra} onChange={e => onChange({ syncExtra: e.target.value })} disabled={locked} />
            </div>
          </div>

          <div className="server-actions">
            {busy ? (
              <button className="stop-btn" onClick={server.stop} disabled={state === 'stopping'}>Stop</button>
            ) : (
              <button className="primary" onClick={server.start}
                disabled={!config.serverDir || state === 'external'}>Start</button>
            )}
            <button onClick={server.sync} disabled={locked || !config.serverDir}>Sync</button>
          </div>

          {server.error && <div className="server-error">{server.error}</div>}

          <div className="form-row server-outdir">
            <label>Output:</label>
            <div className="input-with-btn">
              <input value={config.outDir} onChange={e => onChange({ outDir: e.target.value })} />
              <button onClick={() => pick(VoiceService.SelectOutputDirectory, 'outDir')}>...</button>
            </div>
          </div>
        </div>

        <div className="server-log" ref={logRef} onScroll={handleLogScroll}>
          {server.logs.map((l, i) => <div key={i}>{l}</div>)}
        </div>
      </div>
    </Modal>
  )
}
