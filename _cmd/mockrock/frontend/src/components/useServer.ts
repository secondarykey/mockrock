import { useState, useEffect, useCallback } from 'react'
import { Events } from '@wailsio/runtime'
import * as VoiceService from '@bindings/voiceservice.js'
import { errorText } from './voice'

const MAX_LINES = 2000

export const SERVER_STATE_LABELS: Record<string, string> = {
  stopped: 'Stopped',
  syncing: 'Syncing',
  starting: 'Starting',
  running: 'Running',
  stopping: 'Stopping',
  external: 'Running (external)',
}

export interface ServerHandle {
  // state は Go 側の状態に加え、別途起動済みのサーバへ届く場合は external
  state: string
  error: string
  reachable: 'unknown' | 'ok' | 'ng'
  logs: string[]
  start: () => void
  stop: () => void
  sync: () => void
}

// Irodori-TTS サーバの状態・出力を購読する（入力欄の下のサーバ操作とサーバ設定画面で共有）
export function useServer(host: string, port: number, ready: boolean): ServerHandle {
  const [procState, setProcState] = useState('stopped')
  const [error, setError] = useState('')
  const [reachable, setReachable] = useState<'unknown' | 'ok' | 'ng'>('unknown')
  const [logs, setLogs] = useState<string[]>([])

  useEffect(() => {
    VoiceService.GetServerStatus().then((s: any) => setProcState(s.state))
    VoiceService.GetServerLog().then((l: any) => setLogs(l ?? []))

    const offLog = Events.On('voice-server-log', (event: any) => {
      setLogs(prev => {
        const next = [...prev, event.data as string]
        return next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next
      })
    })
    const offState = Events.On('voice-server-state', (event: any) => {
      const d = event.data
      setProcState(d.state)
      setError(d.error || '')
    })
    return () => { offLog(); offState() }
  }, [])

  // ホスト・ポートの変更や状態の変化で到達確認する
  useEffect(() => {
    if (!ready || !port) return
    const t = setTimeout(() => {
      VoiceService.CheckServer()
        .then(ok => setReachable(ok ? 'ok' : 'ng'))
        .catch(() => setReachable('ng'))
    }, 400)
    return () => clearTimeout(t)
  }, [ready, host, port, procState])

  // 届かない間は確認し直す（別途起動したサーバは procState が変わらないので、ここで気付く）
  useEffect(() => {
    if (!ready || !port || reachable !== 'ng') return
    const t = setInterval(() => {
      VoiceService.CheckServer().then(ok => { if (ok) setReachable('ok') }).catch(() => {})
    }, 3000)
    return () => clearInterval(t)
  }, [ready, host, port, reachable])

  const call = useCallback(async (fn: () => Promise<void>) => {
    setError('')
    try {
      await fn()
    } catch (e) {
      setError(errorText(e))
    }
  }, [])

  const state = procState === 'stopped' && reachable === 'ok' ? 'external' : procState

  return {
    state,
    error,
    reachable,
    logs,
    start: () => call(VoiceService.StartServer),
    stop: () => call(VoiceService.StopServer),
    sync: () => call(VoiceService.SyncServer),
  }
}
