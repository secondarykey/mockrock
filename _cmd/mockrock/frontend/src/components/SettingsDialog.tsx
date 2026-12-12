import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import { useTranslation } from 'react-i18next'
import * as TranscribeService from '@bindings/transcribeservice.js'
import * as SplitService from '@bindings/splitservice.js'
import * as VoiceService from '@bindings/voiceservice.js'
import * as UIService from '@bindings/uiservice.js'
import Modal from './Modal'
import { VoiceConfig, errorText } from './voice'
import { useSetup, useToolsSetup } from './useSetup'
import SetupRow from './SetupRow'
import { useReadiness, Readiness } from './useReadiness'
import i18n, { languages } from '../i18n'
import { themes, applyTheme } from '../theme'

interface TranscribeConfig {
  managed: boolean
  whisper: string
  model: string
  lang: string
}

// 設定画面のタブ（ツールごと）
export type SettingsTab = 'general' | 'transcribe' | 'movieImport' | 'voice'
const TABS: SettingsTab[] = ['general', 'transcribe', 'movieImport', 'voice']

interface Props {
  // tab は開いているタブ（閉じても App が覚えておき、次も同じタブで開く）
  tab: SettingsTab
  onTabChange: (tab: SettingsTab) => void
  onClose: () => void
}

// アプリの設定（ツールバーの ⚙）。一度決めれば変えないものなので普段は隠しておき、
// 変わるたびに Go 側へ送って保存する（settings.json の ui / transcribe / split / voice）
export default function SettingsDialog({ tab, onTabChange, onClose }: Props) {
  const { t } = useTranslation()
  // language は表示言語の設定（空ならシステムに合わせる）
  const [language, setLanguage] = useState<string | null>(null)
  // theme は配色の設定（空ならシステムに合わせる）
  const [theme, setTheme] = useState<string | null>(null)
  const [tc, setTc] = useState<TranscribeConfig | null>(null)
  const [split, setSplit] = useState<any>(null)
  const [voice, setVoice] = useState<VoiceConfig | null>(null)
  // serverState はこのアプリから起動したサーバの状態。止まっている間だけ起動の設定を変えられる
  const [serverState, setServerState] = useState('stopped')
  // serverError はサーバの異常終了・準備の失敗の理由
  const [serverError, setServerError] = useState('')
  const { status: setup, progress } = useSetup()
  const tools = useToolsSetup()
  // 機能ごとの足りないもの（タブの印と、欄の強調に使う）
  const readiness: Record<SettingsTab, Readiness | null> = {
    general: null,
    transcribe: useReadiness('transcribe'),
    movieImport: useReadiness('movieImport'),
    voice: useReadiness('voice'),
  }
  const missing = (tab: SettingsTab, name: string) => !!readiness[tab]?.missing.includes(name)
  // 動画の取り込みのタブで直せるのは ffmpeg だけ（whisper は文字起こしのタブ）
  const tabNeedsAttention = (k: SettingsTab) =>
    k === 'movieImport' ? missing(k, 'ffmpeg') : readiness[k]?.ready === false
  const cls = (on: boolean) => on ? 'missing' : undefined

  // 空欄（自動）のときに実際に使う実行ファイルのパス。足りないものが変わるたび（設定の変更・ウィンドウに戻ったとき）に読み直す
  const [resolved, setResolved] = useState({ whisper: '', ffmpeg: '', uv: '' })
  useEffect(() => {
    Promise.all([TranscribeService.ResolvedWhisper(), SplitService.ResolvedFFmpeg(), VoiceService.ResolvedUV()])
      .then(([whisper, ffmpeg, uv]) => setResolved({ whisper, ffmpeg, uv }))
      .catch(console.error)
  }, [readiness.transcribe, readiness.movieImport, readiness.voice])
  // 空欄の薄い字: 見つかればそのパス、無ければ「自動」だけ
  const autoText = (path: string) => path ? t('settings.autoFound', { path }) : t('common.auto')

  useEffect(() => {
    UIService.GetLanguage().then(info => setLanguage(info.setting))
    UIService.GetTheme().then(setTheme)
    TranscribeService.GetConfig().then(cfg => setTc(cfg as TranscribeConfig))
    SplitService.GetConfig().then(cfg => setSplit(cfg))
    VoiceService.GetConfig().then(cfg => setVoice(cfg as VoiceConfig))
    VoiceService.GetServerStatus().then((s: any) => setServerState(s.state))
    return Events.On('voice-server-state', (event: any) => {
      setServerState(event.data.state)
      setServerError(event.data.error || '')
    })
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

  const changeLanguage = async (lang: string) => {
    setLanguage(lang)
    try {
      const info = await UIService.SetLanguage(lang)
      await i18n.changeLanguage(info.effective)
    } catch (e) {
      console.error(e)
    }
  }

  const changeTheme = async (value: string) => {
    setTheme(value)
    applyTheme(value)
    try {
      await UIService.SetTheme(value)
    } catch (e) {
      console.error(e)
    }
  }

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
  const settingUp = serverState === 'settingup'

  const startSetup = async () => {
    setServerError('')
    try {
      await VoiceService.Setup()
    } catch (e) {
      setServerError(errorText(e))
    }
  }

  // 準備の状態の表示
  const setupText = () => {
    if (!setup) return ''
    if (!setup.supported) return t('setup.unsupported')
    if (settingUp) return t('setup.running')
    if (setup.ready) return t('setup.ready', { version: setup.version })
    if (!setup.gpu) return t('setup.noGpu')
    return setup.installed ? t('setup.outdated') : t('setup.notReady')
  }

  const startToolsSetup = async () => {
    tools.setError('')
    try {
      await TranscribeService.SetupTools()
    } catch (e) {
      tools.setError(errorText(e))
    }
  }

  const toolsText = () => {
    const st = tools.status
    if (!st) return ''
    if (!st.supported) return t('setup.unsupported')
    if (st.running) return t('setup.running')
    if (st.ready) return t('setup.ready', { version: st.version })
    return st.installed ? t('setup.outdated') : t('setup.notReady')
  }

  return (
    <Modal className="settings-dialog" title={t('settings.title')} onClose={onClose}>
      {language !== null && theme !== null && tc && split && voice && (
        <>
        <div className="settings-tabs">
          {TABS.map(k => (
            <button key={k} className={tab === k ? 'active' : ''} onClick={() => onTabChange(k)}>
              {t(`settings.${k}`)}
              {tabNeedsAttention(k) && <span className="tab-attention" title={t('setup.notReady')} />}
            </button>
          ))}
        </div>
        <div className="settings-dialog-body">
          {tab === 'general' && <section className="settings-section">
            <div className="form-row">
              <label>{t('settings.uiLanguage')}</label>
              <select value={language} onChange={e => changeLanguage(e.target.value)}>
                <option value="">{t('settings.system')}</option>
                {/* 言語名はその言語で出す（今の表示言語が読めなくても選べるように） */}
                {languages.map(l => <option key={l} value={l}>{t('code', { lng: l })}</option>)}
              </select>
            </div>
            <div className="form-row">
              <label>{t('settings.theme')}</label>
              <select value={theme} onChange={e => changeTheme(e.target.value)}>
                <option value="">{t('settings.system')}</option>
                {themes.map(th => (
                  <option key={th} value={th}>{t(th === 'light' ? 'settings.themeLight' : 'settings.themeDark')}</option>
                ))}
              </select>
            </div>
          </section>}

          {tab === 'transcribe' && <section className="settings-section">
            <div className="form-row">
              <label>{t('settings.tools')}</label>
              <select value={tc.managed ? 'managed' : 'manual'} disabled={!!tools.status?.running}
                onChange={e => patchTc({ managed: e.target.value === 'managed' })}>
                <option value="managed">{t('settings.managed')}</option>
                <option value="manual">{t('settings.manual')}</option>
              </select>
            </div>

            {tc.managed ? (tools.status && (
              <SetupRow text={toolsText()} ready={tools.status.ready} running={tools.status.running}
                installed={tools.status.installed} canStart={tools.status.supported} title={tools.status.dir}
                missing={missing('transcribe', 'setup')}
                progress={tools.progress} error={tools.error}
                onStart={startToolsSetup} onCancel={() => TranscribeService.CancelToolsSetup()} />
            )) : (<>
            <div className="form-row">
              <label>{t('settings.whisper')}</label>
              <div className="input-with-btn">
                <input value={tc.whisper} onChange={e => patchTc({ whisper: e.target.value })}
                  className={cls(missing('transcribe', 'whisper'))}
                  placeholder={autoText(resolved.whisper)} title={tc.whisper ? undefined : resolved.whisper} />
                <button onClick={() => pick(TranscribeService.SelectWhisperBinary, p => patchTc({ whisper: p }))}>...</button>
              </div>
            </div>

            <div className="form-row">
              <label>{t('settings.model')}</label>
              <div className="input-with-btn">
                <input value={tc.model} onChange={e => patchTc({ model: e.target.value })}
                  className={cls(missing('transcribe', 'model'))}
                  placeholder={t('settings.modelPlaceholder')} autoFocus={!tc.model} />
                <button onClick={() => pick(TranscribeService.SelectModelFile, p => patchTc({ model: p }))}>...</button>
              </div>
            </div>
            </>)}

            <div className="form-row">
              <label>{t('settings.language')}</label>
              <input value={tc.lang} onChange={e => patchTc({ lang: e.target.value })} style={{ width: '80px' }} />
            </div>
          </section>}

          {tab === 'movieImport' && <section className="settings-section">
            <div className="form-row">
              <label>{t('settings.ffmpeg')}</label>
              {/* ツールを Mockrock で用意するなら、ffmpeg も用意したものを使う */}
              {tc.managed ? (
                <input value={tools.status?.ffmpeg ?? ''} disabled title={t('settings.managed')} />
              ) : (
                <div className="input-with-btn">
                  <input value={split.ffmpeg} onChange={e => setFfmpeg(e.target.value)}
                    className={cls(missing('movieImport', 'ffmpeg'))}
                    placeholder={autoText(resolved.ffmpeg)} title={split.ffmpeg ? undefined : resolved.ffmpeg} />
                  <button onClick={() => pick(SplitService.SelectFFmpegBinary, setFfmpeg)}>...</button>
                </div>
              )}
            </div>
          </section>}

          {tab === 'voice' && <section className="settings-section">
            <div className="form-row server-addr-row">
              <div className="server-host">
                <label>{t('settings.host')}</label>
                <input value={voice.host} onChange={e => patchVoice({ host: e.target.value })} disabled={locked} />
              </div>
              <div className="server-port">
                <label>{t('settings.port')}</label>
                <input type="number" min={1} max={65535} value={voice.port || ''}
                  onChange={e => patchVoice({ port: parseInt(e.target.value, 10) || 0 })} disabled={locked} />
              </div>
            </div>

            <div className="form-row">
              <label>{t('settings.irodori')}</label>
              <select value={voice.managed ? 'managed' : 'manual'} disabled={locked}
                onChange={e => patchVoice({ managed: e.target.value === 'managed' })}>
                <option value="managed">{t('settings.managed')}</option>
                <option value="manual">{t('settings.manual')}</option>
              </select>
            </div>

            {voice.managed ? (setup && (
              <SetupRow text={setupText()} ready={setup.ready} running={settingUp} installed={setup.installed}
                canStart={!locked && setup.supported && !!setup.gpu}
                missing={missing('voice', 'setup')}
                title={setup.gpu ? `${setup.gpu}\n${setup.dir}` : setup.dir}
                progress={progress} error={serverError}
                onStart={startSetup} onCancel={() => VoiceService.CancelSetup()} />
            )) : (<>
            <div className="form-row">
              <label>{t('settings.irodoriDir')}</label>
              <div className="input-with-btn">
                <input value={voice.serverDir} onChange={e => patchVoice({ serverDir: e.target.value })} disabled={locked}
                  className={cls(missing('voice', 'serverDir'))} />
                <button onClick={() => pick(VoiceService.SelectServerDirectory, p => patchVoice({ serverDir: p }))}
                  disabled={locked}>...</button>
              </div>
            </div>

            <div className="form-row server-uv-row">
              <div className="server-uv">
                <label>{t('settings.uv')}</label>
                <div className="input-with-btn">
                  <input value={voice.uv} onChange={e => patchVoice({ uv: e.target.value })}
                    className={cls(missing('voice', 'uv'))}
                    placeholder={autoText(resolved.uv)} title={voice.uv ? undefined : resolved.uv} disabled={locked} />
                  <button onClick={() => pick(VoiceService.SelectUVBinary, p => patchVoice({ uv: p }))}
                    disabled={locked}>...</button>
                </div>
              </div>
              <div className="server-extra">
                <label>{t('settings.extra')}</label>
                <input value={voice.syncExtra} onChange={e => patchVoice({ syncExtra: e.target.value })} disabled={locked} />
              </div>
            </div>
            </>)}

            <div className="form-row">
              <label>{t('settings.autoRelease')}</label>
              <div className="auto-release" title={t('settings.autoReleaseTitle')}>
                <input type="checkbox" checked={voice.autoRelease}
                  onChange={e => patchVoice({ autoRelease: e.target.checked })} />
                <input type="number" min={1} value={voice.autoReleaseMinutes || ''} disabled={!voice.autoRelease}
                  onChange={e => patchVoice({ autoReleaseMinutes: parseInt(e.target.value, 10) || 0 })}
                  onBlur={() => patchVoice({ autoReleaseMinutes: Math.max(1, voice.autoReleaseMinutes) })} />
                <span>{t('settings.minutes')}</span>
              </div>
            </div>

            <div className="form-row">
              <label>{t('settings.output')}</label>
              <div className="input-with-btn">
                <input value={voice.outDir} onChange={e => patchVoice({ outDir: e.target.value })} />
                <button onClick={() => pick(VoiceService.SelectOutputDirectory, p => patchVoice({ outDir: p }))}>...</button>
              </div>
            </div>
          </section>}
        </div>
        </>
      )}
    </Modal>
  )
}
