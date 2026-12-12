import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as TranscribeService from '@bindings/transcribeservice.js'
import * as SplitService from '@bindings/splitservice.js'
import * as VoiceService from '@bindings/voiceservice.js'

// 準備が要る機能
export type Feature = 'transcribe' | 'movieImport' | 'voice'

// 機能を始められるか（Go の Readiness）。missing は足りないもの（設定画面で強調する欄の名前:
// setup / whisper / model / ffmpeg / serverDir / uv）
export interface Readiness {
  ready: boolean
  missing: string[]
}

const fetchers: Record<Feature, () => Promise<any>> = {
  transcribe: TranscribeService.GetReadiness,
  movieImport: SplitService.GetReadiness,
  voice: VoiceService.GetReadiness,
}

// getReadiness はその時点で始められるかを読む（押したときの確認用）
export const getReadiness = (f: Feature) => fetchers[f]() as Promise<Readiness>

// 読み直すきっかけ: 設定・準備の変化と、ウィンドウに戻ったとき（外でツールを入れたり消したりした場合）
const EVENTS = ['readiness-changed', 'tools-setup-state', 'voice-config-changed', 'voice-server-state', 'window-focus']

// useReadiness は機能を始められるかを購読する（読み込む前は null）
export function useReadiness(f: Feature): Readiness | null {
  const [r, setR] = useState<Readiness | null>(null)
  useEffect(() => {
    let alive = true
    const load = () => getReadiness(f).then(v => { if (alive) setR(v) }).catch(console.error)
    load()
    const offs = EVENTS.map(e => Events.On(e, load))
    return () => { alive = false; offs.forEach(off => off()) }
  }, [f])
  return r
}
