import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import { useTranslation } from 'react-i18next'
import * as TranscribeService from '@bindings/transcribeservice.js'
import { useReadiness, getReadiness } from './useReadiness'
import NotReady from './NotReady'

interface Props {
  fileCount: number
  selectedIndex: number
  onTranscribeComplete: () => void
  onSelectIndex: (index: number) => void
  onOpenSettings: () => void
  // 一括文字起こしの実行中かを知らせる（実行中は一覧の行を消せない）
  onRunningChange: (running: boolean) => void
}

export default function TranscribePanel({ fileCount, selectedIndex, onTranscribeComplete, onSelectIndex, onOpenSettings, onRunningChange }: Props) {
  const { t } = useTranslation()
  const readiness = useReadiness('transcribe')
  const [running, setRunning] = useState(false)
  const [currentIndex, setCurrentIndex] = useState(0)
  const [total, setTotal] = useState(0)
  const [startFrom, setStartFrom] = useState(0)
  const [currentFile, setCurrentFile] = useState('')
  const [status, setStatus] = useState('')

  useEffect(() => { onRunningChange(running) }, [running])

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

  // 設定が済んでいなければ、先に設定を開く
  const handleTranscribe = async () => {
    if (!(await getReadiness('transcribe')).ready) {
      onOpenSettings()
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
      <h3>{t('transcribe.title')}</h3>

      <div className="transcribe-actions">
        {running ? (
          <button className="stop-btn" onClick={handleStop}>
            {t('common.stop')}
          </button>
        ) : (
          <button
            onClick={handleTranscribe}
            disabled={fileCount === 0}
          >
            {selectedIndex >= 0 ? t('transcribe.from', { no: selectedIndex + 1 }) : t('transcribe.all')}
          </button>
        )}
        {!running && <NotReady show={readiness?.ready === false} />}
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
            {status === 'Complete' && <span className="progress-done">{t('transcribe.complete')}</span>}
            {status === 'Stopped' && <span className="progress-stopped">{t('transcribe.stopped')}</span>}
          </div>
        </div>
      )}
    </div>
  )
}
