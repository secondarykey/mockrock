import { useState, useEffect } from 'react'
import * as TranscribeService from '@bindings/transcribeservice.js'
import * as SplitService from '@bindings/splitservice.js'
import Modal from './Modal'

interface TranscribeConfig {
  whisper: string
  model: string
  lang: string
}

// ツールの設定が揃っているか（文字起こし・動画の切り出しに whisper のモデルが要る）
export async function toolsReady(): Promise<boolean> {
  const cfg = (await TranscribeService.GetConfig()) as TranscribeConfig
  return !!cfg.model
}

interface Props {
  onClose: () => void
}

// whisper.cpp と ffmpeg の設定。一度決めれば変えないものなので普段は隠しておき、
// 変わるたびに Go 側へ送って保存する（settings.json の transcribe / split）
export default function ToolsDialog({ onClose }: Props) {
  const [tc, setTc] = useState<TranscribeConfig | null>(null)
  const [split, setSplit] = useState<any>(null)

  useEffect(() => {
    TranscribeService.GetConfig().then(cfg => setTc(cfg as TranscribeConfig))
    SplitService.GetConfig().then(cfg => setSplit(cfg))
  }, [])

  useEffect(() => {
    if (tc) TranscribeService.SetConfig(tc as any).catch(console.error)
  }, [tc])

  useEffect(() => {
    if (split) SplitService.SetConfig(split).catch(console.error)
  }, [split])

  const patch = (p: Partial<TranscribeConfig>) => setTc(c => c && { ...c, ...p })
  const setFfmpeg = (ffmpeg: string) => setSplit((c: any) => c && { ...c, ffmpeg })

  const pick = async (fn: () => Promise<string>, apply: (path: string) => void) => {
    try {
      const path = await fn()
      if (path) apply(path)
    } catch (e) {
      console.error(e)
    }
  }

  return (
    <Modal className="tools-dialog" title="Tools" onClose={onClose}>
      {tc && split && (
        <div className="tools-dialog-body">
          <div className="form-row">
            <label>Whisper CLI:</label>
            <div className="input-with-btn">
              <input value={tc.whisper} onChange={e => patch({ whisper: e.target.value })} />
              <button onClick={() => pick(TranscribeService.SelectWhisperBinary, p => patch({ whisper: p }))}>...</button>
            </div>
          </div>

          <div className="form-row">
            <label>Model:</label>
            <div className="input-with-btn">
              <input value={tc.model} onChange={e => patch({ model: e.target.value })}
                placeholder="Path to .bin model file" autoFocus={!tc.model} />
              <button onClick={() => pick(TranscribeService.SelectModelFile, p => patch({ model: p }))}>...</button>
            </div>
          </div>

          <div className="form-row">
            <label>Language:</label>
            <input value={tc.lang} onChange={e => patch({ lang: e.target.value })} style={{ width: '80px' }} />
          </div>

          <div className="form-row">
            <label>FFmpeg:</label>
            <div className="input-with-btn">
              <input value={split.ffmpeg} onChange={e => setFfmpeg(e.target.value)} />
              <button onClick={() => pick(SplitService.SelectFFmpegBinary, setFfmpeg)}>...</button>
            </div>
          </div>
        </div>
      )}
    </Modal>
  )
}
