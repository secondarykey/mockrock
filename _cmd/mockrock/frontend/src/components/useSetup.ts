import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as VoiceService from '@bindings/voiceservice.js'
import * as TranscribeService from '@bindings/transcribeservice.js'

// Mockrock が用意する Irodori-TTS 一式の状態（Go の SetupStatus）
export interface SetupStatus {
  supported: boolean
  // gpu は見つかった NVIDIA の GPU 名（空なら無い）
  gpu: string
  ready: boolean
  // installed は一度でも準備したか（ready でなければ更新がある）
  installed: boolean
  version: string
  dir: string
}

// 準備の進み具合（Go の SetupProgress）。total が 0 なら量は分からない
export interface SetupProgress {
  step: string
  done: number
  total: number
}

// 準備の段階（setup.step.* に訳がある）
export const SETUP_STEPS = ['gpu', 'git', 'uv', 'irodori', 'sync', 'model', 'clean', 'whisper', 'whisperModel', 'ffmpeg'] as const
export const isSetupStep = (s: string): s is typeof SETUP_STEPS[number] => (SETUP_STEPS as readonly string[]).includes(s)

// 準備の状態と進み具合を購読する。準備が終わる（settingup から抜ける）たびに状態を読み直す
export function useSetup() {
  const [status, setStatus] = useState<SetupStatus | null>(null)
  const [progress, setProgress] = useState<SetupProgress | null>(null)

  useEffect(() => {
    const load = () => VoiceService.GetSetupStatus().then(s => setStatus(s as SetupStatus)).catch(console.error)
    load()
    const offState = Events.On('voice-server-state', (event: any) => {
      if (event.data.state === 'settingup') return
      setProgress(null)
      load()
    })
    const offProgress = Events.On('voice-setup-progress', (event: any) => setProgress(event.data as SetupProgress))
    return () => { offState(); offProgress() }
  }, [])

  return { status, progress }
}

// Mockrock が用意する文字起こしのツールの状態（Go の ToolsStatus）
export interface ToolsStatus {
  supported: boolean
  ready: boolean
  installed: boolean
  running: boolean
  version: string
  dir: string
  // ffmpeg は動画の取り込みに使う ffmpeg のパス
  ffmpeg: string
}

// ツールの準備の状態・進み具合・失敗の理由を購読する
export function useToolsSetup() {
  const [status, setStatus] = useState<ToolsStatus | null>(null)
  const [progress, setProgress] = useState<SetupProgress | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    const load = () => TranscribeService.GetToolsStatus().then(s => setStatus(s as ToolsStatus)).catch(console.error)
    load()
    const offState = Events.On('tools-setup-state', (event: any) => {
      if (event.data.running) {
        setError('')
      } else {
        setProgress(null)
        setError(event.data.error || '')
      }
      load()
    })
    const offProgress = Events.On('tools-setup-progress', (event: any) => setProgress(event.data as SetupProgress))
    return () => { offState(); offProgress() }
  }, [])

  return { status, progress, error, setError }
}
