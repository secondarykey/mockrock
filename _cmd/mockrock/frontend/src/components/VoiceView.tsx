import { useState, useEffect, useRef, forwardRef } from 'react'
import { Events } from '@wailsio/runtime'
import { useTranslation } from 'react-i18next'
import { TFunction } from 'i18next'
import * as VoiceService from '@bindings/voiceservice.js'
import * as FileService from '@bindings/fileservice.js'
import { useAudioVolume } from '../volume'
import PersonDialog from './PersonDialog'
import Waveform from './Waveform'
import EmojiPalette from './EmojiPalette'
import ServerDialog from './ServerDialog'
import { useServer } from './useServer'
import { useReadiness } from './useReadiness'
import NotReady from './NotReady'
import ServerState from './ServerState'
import { Person, VoiceConfig, toPayload, baseName, errorText } from './voice'

// 生成を遅くしているもの（VoiceService の voice-warning / 結果の warnings）
interface LoadWarning {
  kind: 'spill' | 'gpu' | 'cpu'
  process?: string
  // spill のとき、process が持っている VRAM（バイト）
  memory?: number
}

const warningMessage = (t: TFunction, w: LoadWarning) => {
  switch (w.kind) {
    case 'spill':
      // VRAM を持っている他のアプリが分かれば、それを空けてから Clear cache するよう伝える
      // （空けずに Clear cache しても、読み直したモデルがまたあふれる）
      return w.process && w.memory
        ? t('voice.warning.spillProcess', { process: w.process, memory: (w.memory / 2 ** 30).toFixed(1) })
        : t('voice.warning.spill')
    case 'gpu':
      return t('voice.warning.gpu', { process: w.process || t('voice.warning.anotherApp') })
    case 'cpu':
      return w.process ? t('voice.warning.cpuProcess', { process: w.process }) : t('voice.warning.cpu')
  }
}

interface Generated {
  path: string
  url: string
  seedUsed: string
  caption: string
  text: string
  personId: string
  personName: string
  // warnings は生成中に見つかった、生成を遅くしていたもの（遅かった可能性がある）
  warnings?: LoadWarning[] | null
  elapsedMs: number
  // listed は一覧へ追加したときのファイル名
  listed?: string
}

// 生成履歴のプレイヤー（音量はマスタに従う）
const HistoryAudio = forwardRef<HTMLAudioElement, { src: string }>(({ src }, ref) => {
  const vol = useAudioVolume()
  const audioRef = useRef<HTMLAudioElement | null>(null)
  return (
    <>
      <Waveform url={src} audioRef={audioRef} />
      <audio
        ref={el => {
          audioRef.current = el
          vol.ref(el)
          if (typeof ref === 'function') ref(el)
          else if (ref) ref.current = el
        }}
        src={src}
        controls
        onVolumeChange={vol.onVolumeChange}
      />
    </>
  )
})

const PERSON_KEY = 'mockrock.voice.person'

// active でないとき（List タブ）は隠すだけで、状態（生成履歴など）は残す
// listDir は開いている一覧のディレクトリ（未オープンなら空）。一覧への追加先になる
// onOpenSettings は起動に要る準備・設定が済んでいないときに設定画面を開く
export default function VoiceView({ active, listDir, onOpenSettings }: { active: boolean, listDir: string, onOpenSettings: () => void }) {
  const { t } = useTranslation()
  const [config, setConfig] = useState<VoiceConfig>({ host: '', port: 0, outDir: '', managed: false, serverDir: '', uv: '', syncExtra: '',
    autoRelease: false, autoReleaseMinutes: 0 })
  const [loaded, setLoaded] = useState(false)
  const server = useServer(config.host, config.port, loaded)
  // 起動に要るもの: Mockrock が用意する方式なら準備済み、自分で用意する方式なら Irodori-TTS と uv が見つかること
  const readiness = useReadiness('voice')
  const canStart = !!readiness?.ready

  const [persons, setPersons] = useState<Person[]>([])
  const [personId, setPersonId] = useState('')
  // 人物ごとに、起動してから固定したことのあるシード（新しい順）。保存はしない
  // ランダムで生成したときのシードは入れない
  const [seedHistory, setSeedHistory] = useState<Record<string, string[]>>({})

  const [text, setText] = useState('')
  const [caption, setCaption] = useState('')
  const [seconds, setSeconds] = useState('')
  const [running, setRunning] = useState(false)
  // status は直前の操作のエラー（空なら無し）
  const [status, setStatus] = useState('')
  const [warnings, setWarnings] = useState<LoadWarning[]>([])
  const [clearing, setClearing] = useState(false)
  const [history, setHistory] = useState<Generated[]>([])

  const [personDialog, setPersonDialog] = useState(false)
  const [serverDialog, setServerDialog] = useState(false)

  const pendingRef = useRef<{ text: string, personId: string, personName: string } | null>(null)
  const latestAudioRef = useRef<HTMLAudioElement>(null)
  const textRef = useRef<HTMLTextAreaElement>(null)
  const activeRef = useRef(active)
  activeRef.current = active

  const person = persons.find(p => p.id === personId)

  const loadPersons = async () => {
    const list = ((await VoiceService.ListPersons()) as Person[] | null) ?? []
    setPersons(list)
    // 生成結果のシードのボタン・この画面の選択・Persons での編集のどれで固定しても、ここで覚える
    setSeedHistory(prev => {
      let next = prev
      for (const p of list) {
        if (!p.seed || prev[p.id]?.includes(p.seed)) continue
        if (next === prev) next = { ...prev }
        next[p.id] = [p.seed, ...(prev[p.id] ?? [])]
      }
      return next
    })
    return list
  }

  useEffect(() => {
    VoiceService.GetConfig().then((cfg: any) => {
      setConfig(cfg as VoiceConfig)
      setLoaded(true)
    })
    VoiceService.IsRunning().then(r => setRunning(r))
    loadPersons().then(list => {
      let saved = ''
      try { saved = localStorage.getItem(PERSON_KEY) ?? '' } catch { /* 無視 */ }
      const p = list.find(x => x.id === saved) ?? list[0]
      if (p) setPersonId(p.id)
    })

    const off = Events.On('voice-complete', (event: any) => {
      const d = event.data
      setRunning(false)
      setWarnings([])
      if (d.error) {
        setStatus(d.error)
        return
      }
      const r = d.result
      const p = pendingRef.current
      setStatus('')
      setHistory(prev => [{
        ...r,
        text: p?.text ?? '',
        personId: p?.personId ?? '',
        personName: p?.personName ?? '',
      }, ...prev])
      // List タブを見ている間は鳴らさない（見えない所で再生が始まるため）
      if (activeRef.current) setTimeout(() => latestAudioRef.current?.play(), 100)
    })
    // 参照音声のパスが Rename Files や生成時の引き当てで更新されたとき
    const offPersons = Events.On('persons-changed', () => { loadPersons() })

    const offWarning = Events.On('voice-warning', (event: any) => {
      const w = event.data as LoadWarning
      setWarnings(prev => prev.some(x => x.kind === w.kind) ? prev : [...prev, w])
    })

    // 設定画面（⚙）でホスト・ポートなどが変わったとき
    const offConfig = Events.On('voice-config-changed', (event: any) => setConfig(event.data as VoiceConfig))

    return () => { off(); offPersons(); offWarning(); offConfig() }
  }, [])

  useEffect(() => {
    if (!personId) return
    try { localStorage.setItem(PERSON_KEY, personId) } catch { /* 無視 */ }
  }, [personId])

  // 人物の保存・削除のあと。新しく作った人物はそのまま選択する
  const handlePersonsChanged = async (saved?: Person) => {
    const list = await loadPersons()
    if (saved && (!personId || !persons.some(p => p.id === saved.id))) {
      setPersonId(saved.id)
    } else if (!list.some(p => p.id === personId)) {
      setPersonId(list[0]?.id ?? '')
    }
  }

  // 生成時に使ったシードを人物に固定して、同じ声を再現しやすくする
  // 既に別のシードを固定しているときは、置き換えてよいか確かめる
  const handleSetSeed = async (g: Generated) => {
    const p = persons.find(x => x.id === g.personId)
    if (!p || p.seed === g.seedUsed) return
    if (p.seed && !window.confirm(t('voice.confirmSeed', { name: p.name }))) return
    await saveSeed(p, g.seedUsed)
  }

  const saveSeed = async (p: Person, seed: string) => {
    try {
      await VoiceService.SavePerson(toPayload({ ...p, seed }) as any)
      await loadPersons()
    } catch (e) {
      setStatus(errorText(e))
    }
  }

  // 開いている一覧のディレクトリへコピーし、生成したテキストを文字起こしとして登録する
  const handleAddToList = async (g: Generated) => {
    try {
      const info: any = await FileService.AddFile(g.path, g.text)
      setHistory(prev => prev.map(h => h.path === g.path ? { ...h, listed: info?.fileName ?? '' } : h))
    } catch (e) {
      setStatus(errorText(e))
    }
  }

  // カードを消し、音声ファイルはごみ箱へ移す
  const handleDelete = async (g: Generated) => {
    try {
      await VoiceService.DeleteVoice(g.path)
      setHistory(prev => prev.filter(h => h.path !== g.path))
    } catch (e) {
      setStatus(errorText(e))
    }
  }

  // サーバが応答するまでは押せない（起動中に押すと参照音声の送信で接続を拒否される）
  const canGenerate = !!person && !!text.trim() && !running && server.reachable === 'ok'

  const handleGenerate = async () => {
    if (!person || !canGenerate) return
    try {
      pendingRef.current = { text, personId: person.id, personName: person.name }
      setRunning(true)
      setWarnings([])
      setStatus('')
      await VoiceService.Generate({ personId: person.id, text, caption, seconds } as any)
    } catch (e) {
      setRunning(false)
      setStatus(errorText(e))
    }
  }

  const handleComposeKey = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      handleGenerate()
    }
  }

  const handleClearCache = async () => {
    setClearing(true)
    try {
      await VoiceService.ClearCache()
    } catch (e) {
      setStatus(errorText(e))
    } finally {
      setClearing(false)
    }
  }

  const serverBusy = server.state === 'starting' || server.state === 'syncing' || server.state === 'stopping' || server.state === 'settingup'

  return (
    <div className={`main-content voice-view${active ? '' : ' voice-view-hidden'}`}>
      {personDialog && (
        <PersonDialog persons={persons} initialId={personId}
          onChanged={handlePersonsChanged} onClose={() => setPersonDialog(false)} />
      )}
      {serverDialog && (
        <ServerDialog server={server} canStart={canStart} managed={config.managed} onClose={() => setServerDialog(false)} />
      )}

      <div className="voice-compose">
        <div className="action-bar voice-compose-person">
          <select className="voice-person-select" value={personId}
            onChange={e => setPersonId(e.target.value)} disabled={persons.length === 0}>
            {persons.length === 0 && <option value="">-</option>}
            {persons.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          {/* 選び直しても元のシードは一覧に残るので、生成結果のボタンと違い確認しない */}
          <select className="voice-seed-select" value={person?.seed ?? ''} title={t('voice.seed')}
            onChange={e => person && saveSeed(person, e.target.value)} disabled={!person}>
            <option value="">{t('voice.random')}</option>
            {(person ? seedHistory[person.id] ?? [] : []).map(s => <option key={s} value={s}>{s}</option>)}
          </select>
          <button onClick={() => setPersonDialog(true)}>{t('voice.persons')}</button>
          {person?.caption && <span className="voice-person-caption" title={person.caption}>{person.caption}</span>}
        </div>

        <div className="voice-field voice-field-text">
          <div className="voice-field-head">
            <label>{t('voice.text')}</label>
            <EmojiPalette target={textRef} value={text} onChange={setText} />
          </div>
          <textarea ref={textRef} value={text} onChange={e => setText(e.target.value)} onKeyDown={handleComposeKey} autoFocus />
        </div>

        <div className="voice-field voice-field-caption">
          <label>{t('voice.caption')}</label>
          <textarea value={caption} onChange={e => setCaption(e.target.value)} onKeyDown={handleComposeKey} />
        </div>

        <div className="voice-compose-actions">
          <div className="voice-seconds">
            <label>{t('voice.seconds')}</label>
            <input value={seconds} onChange={e => setSeconds(e.target.value)} placeholder={t('common.auto')} />
          </div>
          {running ? (
            <button className="voice-generate-btn stop-btn" onClick={() => VoiceService.StopGenerate()}>{t('common.cancel')}</button>
          ) : (
            <button className="voice-generate-btn" onClick={handleGenerate} disabled={!canGenerate}
              title="Ctrl+Enter">{t('voice.generate')}</button>
          )}
        </div>

        {/* 表示の有無で上の入力欄が伸縮してボタンが動かないよう、常に同じ高さで置いておく */}
        <div className="voice-status">
          {running ? (
            <>
              <div className="progress-bar-container"><div className="progress-bar-fill indeterminate" /></div>
              {warnings.map(w => <div key={w.kind} className="voice-warning">{warningMessage(t, w)}</div>)}
            </>
          ) : (
            status && <span>{t('common.error', { message: status })}</span>
          )}
        </div>

        <div className="action-bar voice-compose-server">
          <ServerState state={server.state} />
          <button className="voice-console-btn" onClick={() => setServerDialog(true)} title={t('voice.console')}>
            <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor"
              strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <rect x="1.5" y="2.5" width="13" height="11" rx="1.5" />
              <path d="M4.5 6l2 2-2 2M8.5 10.5h3" />
            </svg>
          </button>
          {server.reachable === 'ok' && (
            <button onClick={handleClearCache} disabled={running || clearing}
              title={t('voice.clearCacheTitle')}>
              {clearing ? t('voice.clearing') : t('voice.clearCache')}
            </button>
          )}
          {/* 起動・停止は他の操作から離して右端に置く */}
          {server.state === 'stopped' && (<>
            <NotReady show={readiness?.ready === false} />
            <button className="voice-server-toggle primary" onClick={canStart ? server.start : onOpenSettings}>{t('common.start')}</button>
          </>)}
          {(server.state === 'running' || serverBusy) && (
            <button className="voice-server-toggle stop-btn" onClick={server.stop} disabled={server.state === 'stopping'}>{t('common.stop')}</button>
          )}
        </div>
      </div>

      <div className="voice-history">
        {history.map((g, i) => {
          const owner = persons.find(p => p.id === g.personId)
          const kept = !!owner && owner.seed === g.seedUsed
          return (
            <div key={g.path} className="voice-history-item">
              <div className="voice-history-head">
                <span className="voice-person-name">{g.personName}</span>
                <span className="voice-history-file" title={g.path}>{baseName(g.path)}</span>
                <button className="voice-history-delete" onClick={() => handleDelete(g)} title={t('common.delete')}>×</button>
              </div>
              <div className="voice-history-text">{g.text}</div>
              {g.caption && <div className="voice-history-caption">{g.caption}</div>}
              <HistoryAudio ref={i === 0 ? latestAudioRef : undefined} src={g.url} />
              <div className="voice-history-foot">
                <span className="voice-history-seed">
                  <button className={`voice-seed-btn${kept ? ' kept' : ''}`} onClick={() => handleSetSeed(g)}
                    disabled={!owner || kept || !g.seedUsed}
                    title={!owner ? '' : kept ? t('voice.seedOf', { name: owner.name }) : t('voice.useSeedFor', { name: owner.name })}>
                    {t('voice.seedButton', { seed: g.seedUsed })}
                  </button>
                </span>
                <span className="voice-history-elapsed" title={t('voice.generationTime')}>{(g.elapsedMs / 1000).toFixed(1)} s</span>
                {g.warnings?.map(w => (
                  <span key={w.kind} className="voice-history-warning" title={warningMessage(t, w)}>{t(`voice.warningLabel.${w.kind}`)}</span>
                ))}
                {g.listed !== undefined ? (
                  <span className="voice-history-listed" title={g.listed}>{t('voice.listed')}</span>
                ) : (
                  <button className="voice-small-btn" onClick={() => handleAddToList(g)}
                    disabled={!listDir} title={listDir}>{t('voice.addToList')}</button>
                )}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
