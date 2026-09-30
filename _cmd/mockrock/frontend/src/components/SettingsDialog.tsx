import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as TranscribeService from '@bindings/transcribeservice.js'
import * as SplitService from '@bindings/splitservice.js'
import * as VoiceService from '@bindings/voiceservice.js'
import Modal from './Modal'
import { VoiceConfig } from './voice'

interface TranscribeConfig {
  whisper: string
  model: string
  lang: string
}

// 文字起こし・動画の取り込みに要る設定が揃っているか（whisper のモデルが要る）
export async function toolsReady(): Promise<boolean> {
  const cfg = (await TranscribeService.GetConfig()) as TranscribeConfig
  return !!cfg.model
}

interface Props {
  onClose: () => void
}

// アプリの設定（ツールバーの ⚙）。一度決めれば変えないものなので普段は隠しておき、
// 変わるたびに Go 側へ送って保存する（settings.json の transcribe / split / voice）
export default function SettingsDialog({ onClose }: Props) {
  const [tc, setTc] = useState<TranscribeConfig | null>(null)
  const [split, setSplit] = useState<any>(null)
  const [voice, setVoice] = useState<VoiceConfig | null>(null)
  // serverState はこのアプリから起動したサーバの状態。止まっている間だけ起動の設定を変えられる
  const [serverState, setServerState] = useState('stopped')

  useEffect(() => {
    TranscribeService.GetConfig().then(cfg => setTc(cfg as TranscribeConfig))
    SplitService.GetConfig().then(cfg => setSplit(cfg))
    VoiceService.GetConfig().then(cfg => setVoice(cfg as VoiceConfig))
    VoiceService.GetServerStatus().then((s: any) => setServerState(s.state))
    return Events.On('voice-server-state', (event: any) => setServerState(event.data.state))
  }, [])

  useEffect(() => {
    if (tc) TranscribeService.SetConfig(tc as any).catch(console.error)
  }, [tc])

  useEffect(() => {
    if (split) SplitService.SetConfig(split).catch(console.error)
  }, [split])

  useEffect(() => {
    if (voice) VoiceService.SetConfig(voice as any).catch(console.error)
  }, [voice])

  const patchTc = (p: Partial<TranscribeConfig>) => setTc(c => c && { ...c, ...p })
  const setFfmpeg = (ffmpeg: string) => setSplit((c: any) => c && { ...c, ffmpeg })
  const patchVoice = (p: Partial<VoiceConfig>) => setVoice(c => c && { ...c, ...p })

  const pick = async (fn: () => Promise<string>, apply: (path: string) => void) => {
    try {
      const path = await fn()
      if (path) apply(path)
    } catch (e) {
      console.error(e)
    }
  }

  const locked = serverState !== 'stopped'

  return (
    <Modal className="settings-dialog" title="Settings" onClose={onClose}>
      {tc && split && voice && (
        <div className="settings-dialog-body">
          <section className="settings-section">
            <h4>Transcribe</h4>
            <div className="form-row">
              <label>Whisper CLI:</label>
              <div className="input-with-btn">
                <input value={tc.whisper} onChange={e => patchTc({ whisper: e.target.value })} />
                <button onClick={() => pick(TranscribeService.SelectWhisperBinary, p => patchTc({ whisper: p }))}>...</button>
              </div>
            </div>

            <div className="form-row">
              <label>Model:</label>
              <div className="input-with-btn">
                <input value={tc.model} onChange={e => patchTc({ model: e.target.value })}
                  placeholder="Path to .bin model file" autoFocus={!tc.model} />
                <button onClick={() => pick(TranscribeService.SelectModelFile, p => patchTc({ model: p }))}>...</button>
              </div>
            </div>

            <div className="form-row">
              <label>Language:</label>
              <input value={tc.lang} onChange={e => patchTc({ lang: e.target.value })} style={{ width: '80px' }} />
            </div>
          </section>

          <section className="settings-section">
            <h4>Movie Import</h4>
            <div className="form-row">
              <label>FFmpeg:</label>
              <div className="input-with-btn">
                <input value={split.ffmpeg} onChange={e => setFfmpeg(e.target.value)} />
                <button onClick={() => pick(SplitService.SelectFFmpegBinary, setFfmpeg)}>...</button>
              </div>
            </div>
          </section>

          <section className="settings-section">
            <h4>TTS Server</h4>
            <div className="form-row server-addr-row">
              <div className="server-host">
                <label>Host:</label>
                <input value={voice.host} onChange={e => patchVoice({ host: e.target.value })} disabled={locked} />
              </div>
              <div className="server-port">
                <label>Port:</label>
                <input type="number" min={1} max={65535} value={voice.port || ''}
                  onChange={e => patchVoice({ port: parseInt(e.target.value, 10) || 0 })} disabled={locked} />
              </div>
            </div>

            <div className="form-row">
              <label>Irodori-TTS:</label>
              <div className="input-with-btn">
                <input value={voice.serverDir} onChange={e => patchVoice({ serverDir: e.target.value })} disabled={locked} />
                <button onClick={() => pick(VoiceService.SelectServerDirectory, p => patchVoice({ serverDir: p }))}
                  disabled={locked}>...</button>
              </div>
            </div>

            <div className="form-row server-uv-row">
              <div className="server-uv">
                <label>uv:</label>
                <div className="input-with-btn">
                  <input value={voice.uv} onChange={e => patchVoice({ uv: e.target.value })}
                    placeholder="auto" disabled={locked} />
                  <button onClick={() => pick(VoiceService.SelectUVBinary, p => patchVoice({ uv: p }))}
                    disabled={locked}>...</button>
                </div>
              </div>
              <div className="server-extra">
                <label>Extra:</label>
                <input value={voice.syncExtra} onChange={e => patchVoice({ syncExtra: e.target.value })} disabled={locked} />
              </div>
            </div>

            <div className="form-row">
              <label>Auto release:</label>
              <div className="auto-release" title="Stop the server started here this many minutes after the last Generate">
                <input type="checkbox" checked={voice.autoRelease}
                  onChange={e => patchVoice({ autoRelease: e.target.checked })} />
                <input type="number" min={1} value={voice.autoReleaseMinutes || ''} disabled={!voice.autoRelease}
                  onChange={e => patchVoice({ autoReleaseMinutes: parseInt(e.target.value, 10) || 0 })}
                  onBlur={() => patchVoice({ autoReleaseMinutes: Math.max(1, voice.autoReleaseMinutes) })} />
                <span>min</span>
              </div>
            </div>

            <div className="form-row">
              <label>Output:</label>
              <div className="input-with-btn">
                <input value={voice.outDir} onChange={e => patchVoice({ outDir: e.target.value })} />
                <button onClick={() => pick(VoiceService.SelectOutputDirectory, p => patchVoice({ outDir: p }))}>...</button>
              </div>
            </div>
          </section>
        </div>
      )}
    </Modal>
  )
}
