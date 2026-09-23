import { useState, useEffect, useRef, forwardRef } from 'react'
import { Events } from '@wailsio/runtime'
import * as VoiceService from '@bindings/voiceservice.js'
import * as FileService from '@bindings/fileservice.js'
import RefPicker from './RefPicker'

interface Person {
  id: string
  name: string
  caption: string
  seed: string
  refWavs: string[]
  created: string
  updated: string
}

interface Generated {
  path: string
  url: string
  seedUsed: string
  caption: string
  text: string
  personId: string
  personName: string
}

const emptyPerson = (): Person => ({
  id: '', name: '', caption: '', seed: '', refWavs: [], created: '', updated: '',
})

// 作成・更新日時はGo側で付けるため送らない（空文字は time.Time に変換できない）
const toPayload = ({ created, updated, ...p }: Person) => p

const VOLUME_KEY = 'mockrock.voice.volume'

const loadVolume = () => {
  try {
    const v = parseFloat(localStorage.getItem(VOLUME_KEY) ?? '')
    if (v >= 0 && v <= 1) return v
  } catch { /* 保存できない環境では既定値 */ }
  return 0.5
}

// 生成履歴の各プレイヤーで音量を共有する（どれかで変えると全体に反映）
const HistoryAudio = forwardRef<HTMLAudioElement, {
  src: string
  volume: number
  onVolumeChange: (v: number) => void
}>(({ src, volume, onVolumeChange }, ref) => {
  const localRef = useRef<HTMLAudioElement | null>(null)
  useEffect(() => {
    const a = localRef.current
    if (a && Math.abs(a.volume - volume) > 0.001) a.volume = volume
  }, [volume, src])
  return (
    <audio
      ref={el => {
        localRef.current = el
        if (el) el.volume = volume
        if (typeof ref === 'function') ref(el)
        else if (ref) ref.current = el
      }}
      src={src}
      controls
      onVolumeChange={e => onVolumeChange(e.currentTarget.volume)}
    />
  )
})

const baseName = (p: string) => p.split(/[\\/]/).pop() || p

export default function VoiceView() {
  const [server, setServer] = useState('')
  const [outDir, setOutDir] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [serverStatus, setServerStatus] = useState<'unknown' | 'ok' | 'ng'>('unknown')

  const [persons, setPersons] = useState<Person[]>([])
  const [selectedId, setSelectedId] = useState('')
  const [draft, setDraft] = useState<Person>(emptyPerson())
  const [dirty, setDirty] = useState(false)
  const [deleteArmed, setDeleteArmed] = useState(false)

  const [text, setText] = useState('')
  const [caption, setCaption] = useState('')
  const [seconds, setSeconds] = useState('')
  const [running, setRunning] = useState(false)
  const [status, setStatus] = useState('')
  const [history, setHistory] = useState<Generated[]>([])
  const [volume, setVolume] = useState(loadVolume)
  const [listDir, setListDir] = useState('')
  const [pickerOpen, setPickerOpen] = useState(false)

  const pendingRef = useRef<{ text: string, personId: string, personName: string } | null>(null)
  const latestAudioRef = useRef<HTMLAudioElement>(null)

  const loadPersons = async () => {
    const list = (await VoiceService.ListPersons()) as Person[] | null
    setPersons(list ?? [])
    return list ?? []
  }

  useEffect(() => {
    VoiceService.GetConfig().then((cfg: any) => {
      setServer(cfg.server)
      setOutDir(cfg.outDir)
      setLoaded(true)
    })
    VoiceService.IsRunning().then(r => setRunning(r))
    FileService.GetDir().then(d => setListDir(d as string))
    loadPersons().then(list => {
      if (list.length > 0) selectPerson(list[0])
    })

    const off = Events.On('voice-complete', (event: any) => {
      const d = event.data
      setRunning(false)
      if (d.error) {
        setStatus('Error: ' + d.error)
        return
      }
      const r = d.result
      const p = pendingRef.current
      setStatus(`Saved: ${baseName(r.path)}`)
      setHistory(prev => [{
        ...r,
        text: p?.text ?? '',
        personId: p?.personId ?? '',
        personName: p?.personName ?? '',
      }, ...prev])
      setTimeout(() => latestAudioRef.current?.play(), 100)
    })
    return () => { off() }
  }, [])

  useEffect(() => {
    if (!loaded) return
    VoiceService.SetConfig({ server, outDir })
  }, [loaded, server, outDir])

  useEffect(() => {
    if (!loaded || !server) return
    const t = setTimeout(() => {
      VoiceService.CheckServer()
        .then(() => setServerStatus('ok'))
        .catch(() => setServerStatus('ng'))
    }, 400)
    return () => clearTimeout(t)
  }, [loaded, server])

  useEffect(() => {
    try { localStorage.setItem(VOLUME_KEY, String(volume)) } catch { /* 無視 */ }
  }, [volume])

  const selectPerson = (p: Person) => {
    setSelectedId(p.id)
    setDraft({ ...p, refWavs: p.refWavs ?? [] })
    setDirty(false)
    setDeleteArmed(false)
  }

  const handleNew = () => {
    setSelectedId('')
    setDraft(emptyPerson())
    setDirty(false)
    setDeleteArmed(false)
  }

  const updateDraft = (patch: Partial<Person>) => {
    setDraft(d => ({ ...d, ...patch }))
    setDirty(true)
  }

  const handleSavePerson = async () => {
    try {
      const saved = (await VoiceService.SavePerson(toPayload(draft) as any)) as Person
      await loadPersons()
      selectPerson(saved)
      setStatus(`Person saved: ${saved.name}`)
    } catch (e: any) {
      setStatus('Error: ' + (e?.message ?? e))
    }
  }

  const handleDeletePerson = async () => {
    if (!selectedId) return
    if (!deleteArmed) {
      setDeleteArmed(true)
      setTimeout(() => setDeleteArmed(false), 4000)
      return
    }
    try {
      await VoiceService.DeletePerson(selectedId)
      const list = await loadPersons()
      if (list.length > 0) selectPerson(list[0])
      else handleNew()
    } catch (e: any) {
      setStatus('Error: ' + (e?.message ?? e))
    }
  }

  const addRefs = (paths: string[]) => {
    const added = paths.filter(p => !draft.refWavs.includes(p))
    if (added.length > 0) updateDraft({ refWavs: [...draft.refWavs, ...added] })
  }

  const handleImportRef = async () => {
    try {
      const paths = (await VoiceService.SelectRefWavs()) as string[] | null
      if (paths) addRefs(paths)
    } catch (e) {
      console.error(e)
    }
  }

  const handlePickRef = (paths: string[]) => {
    setPickerOpen(false)
    addRefs(paths)
  }

  const handleRemoveRef = (i: number) => {
    updateDraft({ refWavs: draft.refWavs.filter((_, j) => j !== i) })
  }

  const handleSelectOutDir = async () => {
    try {
      const path = await VoiceService.SelectOutputDirectory()
      if (path) setOutDir(path as string)
    } catch (e) {
      console.error(e)
    }
  }

  // 生成時に使ったシードを人物に固定して、同じ声を再現しやすくする
  const handleKeepSeed = async (g: Generated) => {
    const p = persons.find(x => x.id === g.personId)
    if (!p) return
    try {
      const saved = (await VoiceService.SavePerson(toPayload({ ...p, seed: g.seedUsed }) as any)) as Person
      await loadPersons()
      if (saved.id === selectedId) selectPerson(saved)
      setStatus(`Seed ${g.seedUsed} fixed to ${saved.name}`)
    } catch (e: any) {
      setStatus('Error: ' + (e?.message ?? e))
    }
  }

  const handleGenerate = async () => {
    if (!selectedId) return
    try {
      if (dirty) await handleSavePerson()
      pendingRef.current = { text, personId: selectedId, personName: draft.name }
      setRunning(true)
      setStatus('Generating...')
      await VoiceService.Generate({ personId: selectedId, text, caption, seconds } as any)
    } catch (e: any) {
      setRunning(false)
      setStatus('Error: ' + (e?.message ?? e))
    }
  }

  const handleStop = () => {
    VoiceService.StopGenerate()
  }

  return (
    <div className="main-content voice-view">
      {pickerOpen && (
        <RefPicker volume={volume} onSelect={handlePickRef} onClose={() => setPickerOpen(false)} />
      )}
      <div className="voice-persons">
        <div className="voice-person-list">
          <div className="voice-section-header">
            <h3>Persons</h3>
            <button onClick={handleNew}>New</button>
          </div>
          <ul>
            {persons.map(p => (
              <li key={p.id}
                className={p.id === selectedId ? 'selected' : ''}
                onClick={() => selectPerson(p)}>
                <span className="voice-person-name">{p.name}</span>
                <span className="voice-person-caption">{p.caption}</span>
              </li>
            ))}
          </ul>
        </div>

        <div className="transcribe-panel voice-person-editor">
          <h3>{draft.id ? 'Edit Person' : 'New Person'}</h3>
          {draft.id && <div className="voice-person-id" title="UUID v7">{draft.id}</div>}

          <div className="form-row">
            <label>Name:</label>
            <input value={draft.name} onChange={e => updateDraft({ name: e.target.value })} />
          </div>

          <div className="form-row">
            <label>Voice caption:</label>
            <textarea rows={3} value={draft.caption}
              onChange={e => updateDraft({ caption: e.target.value })} />
          </div>

          <div className="form-row">
            <label>Seed:</label>
            <input value={draft.seed} onChange={e => updateDraft({ seed: e.target.value })}
              placeholder="random" />
          </div>

          <div className="form-row">
            <label>Reference audio:</label>
            <ul className="voice-ref-list">
              {draft.refWavs.map((p, i) => (
                <li key={i} title={p}>
                  <span>{baseName(p)}</span>
                  <button onClick={() => handleRemoveRef(i)}>x</button>
                </li>
              ))}
            </ul>
            <div className="voice-ref-actions">
              <button className="voice-small-btn" onClick={() => setPickerOpen(true)} disabled={!listDir}>Select...</button>
              <button className="voice-small-btn" onClick={handleImportRef}>Import...</button>
            </div>
          </div>

          <div className="voice-editor-actions">
            <button onClick={handleSavePerson} disabled={!draft.name.trim() || (!!draft.id && !dirty)}>
              {draft.id ? 'Save' : 'Create'}
            </button>
            {draft.id && (
              <button onClick={handleDeletePerson} className={deleteArmed ? 'danger-armed-btn' : ''}>
                {deleteArmed ? 'Confirm Delete?' : 'Delete'}
              </button>
            )}
          </div>
        </div>
      </div>

      <div className="voice-generate">
        <div className="transcribe-panel">
          <h3>Generate</h3>

          <div className="form-row">
            <label>Server:</label>
            <div className="input-with-btn">
              <input value={server} onChange={e => setServer(e.target.value)} />
              <span className={`voice-server-status ${serverStatus}`}
                title={serverStatus === 'ok' ? 'Connected' : serverStatus === 'ng' ? 'Not reachable' : ''} />
            </div>
          </div>

          <div className="form-row">
            <label>Output:</label>
            <div className="input-with-btn">
              <input value={outDir} onChange={e => setOutDir(e.target.value)} />
              <button onClick={handleSelectOutDir}>...</button>
            </div>
          </div>

          <div className="form-row">
            <label>Person:</label>
            <div className="voice-current-person">{draft.id ? draft.name : '-'}</div>
          </div>

          <div className="form-row">
            <label>Text:</label>
            <textarea rows={4} value={text} onChange={e => setText(e.target.value)} />
          </div>

          <div className="form-row">
            <label>Caption:</label>
            <textarea rows={2} value={caption} onChange={e => setCaption(e.target.value)} />
          </div>

          <div className="form-row voice-seconds">
            <label>Seconds:</label>
            <input value={seconds} onChange={e => setSeconds(e.target.value)} placeholder="auto" />
          </div>

          <div className="transcribe-actions">
            {running ? (
              <button className="stop-btn" onClick={handleStop}>Stop</button>
            ) : (
              <button onClick={handleGenerate} disabled={!draft.id || !text.trim()}>Generate</button>
            )}
          </div>

          {status && (
            <div className="transcribe-progress">
              <div className="progress-info"><span>{status}</span></div>
            </div>
          )}
        </div>

        <div className="voice-history">
          {history.map((g, i) => (
            <div key={g.path} className="voice-history-item">
              <div className="voice-history-head">
                <span className="voice-person-name">{g.personName}</span>
                <span className="voice-history-file" title={g.path}>{baseName(g.path)}</span>
              </div>
              <div className="voice-history-text">{g.text}</div>
              {g.caption && <div className="voice-history-caption">{g.caption}</div>}
              <HistoryAudio ref={i === 0 ? latestAudioRef : undefined} src={g.url}
                volume={volume} onVolumeChange={setVolume} />
              <div className="voice-history-foot">
                <span>seed {g.seedUsed}</span>
                {persons.find(p => p.id === g.personId)?.seed !== g.seedUsed && (
                  <button className="voice-small-btn" onClick={() => handleKeepSeed(g)}>Keep seed</button>
                )}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
