import { useEffect, useRef } from 'react'
import Modal from './Modal'
import { ServerHandle, SERVER_STATE_LABELS } from './useServer'

interface Props {
  server: ServerHandle
  // canStart は起動に要る設定（Irodori-TTS のディレクトリ）があるか
  canStart: boolean
  onClose: () => void
}

// Irodori-TTS サーバの状態・起動停止と出力（コンソール）。設定は設定画面（⚙）で行う
export default function ServerDialog({ server, canStart, onClose }: Props) {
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
        <div className="server-actions">
          {busy ? (
            <button className="stop-btn" onClick={server.stop} disabled={state === 'stopping'}>Stop</button>
          ) : (
            <button className="primary" onClick={server.start}
              disabled={!canStart || state === 'external'}>Start</button>
          )}
          <button onClick={server.sync} disabled={locked || !canStart}>Sync</button>
          {server.error && <span className="server-error">{server.error}</span>}
        </div>

        <div className="server-log" ref={logRef} onScroll={handleLogScroll}>
          {server.logs.map((l, i) => <div key={i}>{l}</div>)}
        </div>
      </div>
    </Modal>
  )
}
