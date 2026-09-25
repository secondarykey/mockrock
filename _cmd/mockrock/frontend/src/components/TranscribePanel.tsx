import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as TranscribeService from '@bindings/transcribeservice.js'
import { toolsReady } from './ToolsDialog'

interface Props {
  fileCount: number
  selectedIndex: number
  onTranscribeComplete: () => void
  onSelectIndex: (index: number) => void
  onOpenTools: () => void
}

export default function TranscribePanel({ fileCount, selectedIndex, onTranscribeComplete, onSelectIndex, onOpenTools }: Props) {
  const [running, setRunning] = useState(false)
  const [currentIndex, setCurrentIndex] = useState(0)
  const [total, setTotal] = useState(0)
  const [startFrom, setStartFrom] = useState(0)
  const [currentFile, setCurrentFile] = useState('')
  const [status, setStatus] = useState('')

  useEffect(() => {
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

  // 設定（Tools）が済んでいなければ、先に設定を開く
  const handleTranscribe = async () => {
    if (!(await toolsReady())) {
      onOpenTools()
      return
    }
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
      <div className="panel-head">
        <h3>Transcribe</h3>
        <button className="panel-head-btn" onClick={onOpenTools} title="Tools (whisper.cpp / ffmpeg)">⚙</button>
      </div>

      <div className="transcribe-actions">
        {running ? (
          <button className="stop-btn" onClick={handleStop}>
            Stop
          </button>
        ) : (
          <button
            onClick={handleTranscribe}
            disabled={fileCount === 0}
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
