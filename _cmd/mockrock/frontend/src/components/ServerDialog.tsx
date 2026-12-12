import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import * as VoiceService from '@bindings/voiceservice.js'
import Modal from './Modal'
import { ServerHandle } from './useServer'
import ServerState from './ServerState'
import NotReady from './NotReady'

interface Props {
  server: ServerHandle
  // canStart は起動に要るもの（準備・Irodori-TTS のディレクトリ・uv）が揃っているか
  canStart: boolean
  // managed なら Mockrock が用意した環境なので、同期（uv sync）は準備に任せて出さない
  managed: boolean
  onClose: () => void
}

interface ProcessInfo {
  pid: number
  name: string
  dedicated: number
  shared: number
  hasMemory: boolean
}

interface ServerInfo {
  url: string
  dir: string
  model: string
  process: ProcessInfo | null
}

// 生成中にこれ以上の割合でメインメモリ側に置かれていると遅くなる（tts.SpillRatio と同じ）
const SPILL_RATIO = 0.22

// これより少なければモデルを読み込んでいない（割合が大きく出るので色を付けない。tts.minLoaded と同じ）
const MIN_LOADED = 2 ** 30

// 情報（プロセス・GPU メモリ）を読み直す間隔
const INFO_INTERVAL = 2000

const gb = (b: number) => (b / 2 ** 30).toFixed(2) + ' GB'

// Irodori-TTS サーバの状態・起動停止と出力（コンソール）。設定は設定画面（⚙）で行う
export default function ServerDialog({ server, canStart, managed, onClose }: Props) {
  const { t } = useTranslation()
  const logRef = useRef<HTMLDivElement>(null)
  const stickRef = useRef(true)
  const [info, setInfo] = useState<ServerInfo | null>(null)

  // 開いている間はプロセスと GPU メモリを読み直す（別途起動したサーバも同じように見える）
  useEffect(() => {
    let alive = true
    const load = () => VoiceService.GetServerInfo().then((i: any) => { if (alive) setInfo(i as ServerInfo) })
    load()
    const t = setInterval(load, INFO_INTERVAL)
    return () => { alive = false; clearInterval(t) }
  }, [])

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
      title={<>{t('server.title')} <ServerState state={state} /></>}
      onClose={onClose}
    >
      <div className="server-dialog-body">
        <div className="server-actions">
          {busy ? (
            <button className="stop-btn" onClick={server.stop} disabled={state === 'stopping'}>{t('common.stop')}</button>
          ) : (
            <button className="primary" onClick={server.start}
              disabled={!canStart || state === 'external'}>{t('common.start')}</button>
          )}
          {!managed && <button onClick={server.sync} disabled={locked || !canStart}>{t('server.sync')}</button>}
          <NotReady show={!busy && !canStart} />
          {server.error && <span className="server-error">{server.error}</span>}
        </div>

        {info && <ServerInfoView info={info} />}

        <div className="server-log" ref={logRef} onScroll={handleLogScroll}>
          {server.logs.map((l, i) => <div key={i}>{l}</div>)}
        </div>
      </div>
    </Modal>
  )
}

function ServerInfoView({ info }: { info: ServerInfo }) {
  const { t } = useTranslation()
  const p = info.process
  const total = p ? p.dedicated + p.shared : 0
  const ratio = total > 0 ? p!.shared / total : 0
  return (
    <dl className="server-info">
      <dt>{t('server.url')}</dt>
      <dd>{info.url}</dd>
      <dt>{t('server.directory')}</dt>
      <dd title={info.dir}>{info.dir || '-'}</dd>
      <dt>{t('server.model')}</dt>
      <dd>{info.model}</dd>
      <dt>{t('server.process')}</dt>
      <dd>{p ? t('server.processValue', { name: p.name, pid: p.pid }) : '-'}</dd>
      <dt>{t('server.gpuMemory')}</dt>
      <dd>
        {p?.hasMemory ? (
          <>
            {t('server.memoryValue', { dedicated: gb(p.dedicated), shared: gb(p.shared) })}{' '}
            <span className={total >= MIN_LOADED && ratio >= SPILL_RATIO ? 'server-info-spill' : undefined}
              title={t('server.spillTitle')}>
              ({Math.round(ratio * 100)}%)
            </span>
          </>
        ) : '-'}
      </dd>
    </dl>
  )
}
