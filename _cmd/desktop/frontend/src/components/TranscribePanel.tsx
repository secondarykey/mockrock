import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as TranscribeService from '@bindings/transcribeservice.js'

interface Props {
  fileCount: number
  onTranscribeComplete: () => void
}

export default function TranscribePanel({ fileCount, onTranscribeComplete }: Props) {
  const [whisper, setWhisper] = useState('whisper-cli')
  const [model, setModel] = useState('')
  const [lang, setLang] = useState('ja')
  const [running, setRunning] = useState(false)
  const [progress, setProgress] = useState('')

  useEffect(() => {
    TranscribeService.GetConfig().then((cfg: any) => {
      setWhisper(cfg.whisper)
      setModel(cfg.model)
      setLang(cfg.lang)
    })

    Events.On('transcribe-progress', (event: any) => {
      const d = event.data
      setProgress(`[${d.index + 1}/${d.total}] ${d.file} - ${d.status}`)
    })

    Events.On('transcribe-complete', () => {
      setRunning(false)
      setProgress('Complete')
      onTranscribeComplete()
    })
  }, [])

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

  const handleTranscribeAll = async () => {
    await TranscribeService.SetConfig({ whisper, model, lang })
    setRunning(true)
    setProgress('Starting...')
    try {
      await TranscribeService.TranscribeAll()
    } catch (e: any) {
      setRunning(false)
      setProgress('Error: ' + e.message)
    }
  }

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
        <button
          onClick={handleTranscribeAll}
          disabled={running || fileCount === 0 || !model}
        >
          {running ? 'Processing...' : 'Transcribe All'}
        </button>
      </div>

      {progress && <div className="progress-text">{progress}</div>}
    </div>
  )
}
