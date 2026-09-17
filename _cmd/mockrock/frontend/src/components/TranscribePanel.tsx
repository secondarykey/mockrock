import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as TranscribeService from '@bindings/transcribeservice.js'

interface Props {
  fileCount: number
  selectedIndex: number
  onTranscribeComplete: () => void
  onSelectIndex: (index: number) => void
}

export default function TranscribePanel({ fileCount, selectedIndex, onTranscribeComplete, onSelectIndex }: Props) {
  const [whisper, setWhisper] = useState('whisper-cli')
  const [model, setModel] = useState('')
  const [lang, setLang] = useState('ja')
  const [running, setRunning] = useState(false)
  const [currentIndex, setCurrentIndex] = useState(0)
  const [total, setTotal] = useState(0)
  const [startFrom, setStartFrom] = useState(0)
  const [currentFile, setCurrentFile] = useState('')
  const [status, setStatus] = useState('')

  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    TranscribeService.GetConfig().then((cfg: any) => {
      setWhisper(cfg.whisper)
      setModel(cfg.model)
      setLang(cfg.lang)
      setLoaded(true)
    })

    Events.On('transcribe-progress', (event: any) => {
      const d = event.data
      setCurrentIndex(d.index)
      setTotal(d.total)
      setCurrentFile(d.file)
      if (d.status === 'stopped') {
        setStatus('Stopped')
        setRunning(false)
      } else if (d.status === 'error') {
        setStatus(`Error: ${d.error}`)
      } else if (d.status === 'processing') {
        setStatus('processing')
        onSelectIndex(d.index)
      } else if (d.status === 'done') {
        setStatus('done')
      }
    })

    Events.On('transcribe-complete', () => {
      setRunning(false)
      setStatus('Complete')
      onTranscribeComplete()
    })
  }, [])

  // Movie Split も同じ whisper 設定を使うため、変更のたびにGo側へ反映する
  useEffect(() => {
    if (!loaded) return
    TranscribeService.SetConfig({ whisper, model, lang })
  }, [loaded, whisper, model, lang])

  const handleSelectModel = async () => {
    try {
      const path = await TranscribeService.SelectModelFile()
      if (path) setModel(path as string)
    } catch (e) {
      console.error(e)
    }
  }

  const handleSelectWhisper = async () => {
    try {
      const path = await TranscribeService.SelectWhisperBinary()
      if (path) setWhisper(path as string)
    } catch (e) {
      console.error(e)
    }
  }

  const handleTranscribe = async () => {
    await TranscribeService.SetConfig({ whisper, model, lang })
    const start = selectedIndex >= 0 ? selectedIndex : 0
    setRunning(true)
    setStartFrom(start)
    setCurrentIndex(start)
    setTotal(fileCount)
    setStatus('Starting...')
    try {
      await TranscribeService.TranscribeFrom(start)
    } catch (e: any) {
      setRunning(false)
      setStatus('Error: ' + e.message)
    }
  }

  const handleStop = () => {
    TranscribeService.StopTranscribe()
  }

  const processed = total > 0 ? currentIndex - startFrom + (status === 'done' || status === 'Complete' ? 1 : 0) : 0
  const remaining = total - startFrom
  const progress = remaining > 0 ? processed / remaining : 0
  const progressPercent = Math.min(Math.round(progress * 100), 100)

  return (
    <div className="transcribe-panel">
      <h3>Whisper Settings</h3>

      <div className="form-row">
        <label>Whisper CLI:</label>
        <div className="input-with-btn">
          <input value={whisper} onChange={e => setWhisper(e.target.value)} />
          <button onClick={handleSelectWhisper}>...</button>
        </div>
      </div>

      <div className="form-row">
        <label>Model:</label>
        <div className="input-with-btn">
          <input value={model} onChange={e => setModel(e.target.value)} placeholder="Path to .bin model file" />
          <button onClick={handleSelectModel}>...</button>
        </div>
      </div>

      <div className="form-row">
        <label>Language:</label>
        <input value={lang} onChange={e => setLang(e.target.value)} style={{ width: '80px' }} />
      </div>

      <div className="transcribe-actions">
        {running ? (
          <button className="stop-btn" onClick={handleStop}>
            Stop
          </button>
        ) : (
          <button
            onClick={handleTranscribe}
            disabled={fileCount === 0 || !model}
          >
            {selectedIndex >= 0 ? `Transcribe from #${selectedIndex + 1}` : 'Transcribe All'}
          </button>
        )}
      </div>

      {(running || status) && total > 0 && (
        <div className="transcribe-progress">
          <div className="progress-bar-container">
            <div className="progress-bar-fill" style={{ width: `${progressPercent}%` }} />
          </div>
          <div className="progress-info">
            <span>{processed} / {remaining} ({progressPercent}%)</span>
            {currentFile && status === 'processing' && (
              <span className="progress-current">{currentFile}</span>
            )}
            {status === 'Complete' && <span className="progress-done">Complete</span>}
            {status === 'Stopped' && <span className="progress-stopped">Stopped</span>}
          </div>
        </div>
      )}
    </div>
  )
}
