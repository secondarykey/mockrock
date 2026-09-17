import { useState, useEffect } from 'react'
import { Events } from '@wailsio/runtime'
import * as SplitService from '@bindings/splitservice.js'

interface Props {
  onComplete: (outDir: string) => void
}

const STAGE_LABELS: Record<string, string> = {
  extract: 'Extracting audio',
  transcribe: 'Transcribing',
  silence: 'Detecting silence',
  write: 'Writing files',
}

export default function SplitPanel({ onComplete }: Props) {
  const [ffmpeg, setFfmpeg] = useState('ffmpeg')
  const [pad, setPad] = useState(0.1)
  const [minDuration, setMinDuration] = useState(0.2)
  const [dedup, setDedup] = useState(false)
  const [seq, setSeq] = useState(false)

  const [movie, setMovie] = useState('')
  const [outDir, setOutDir] = useState('')

  const [running, setRunning] = useState(false)
  const [stage, setStage] = useState('')
  const [percent, setPercent] = useState(0)
  const [currentFile, setCurrentFile] = useState('')
  const [status, setStatus] = useState('')

  useEffect(() => {
    SplitService.GetConfig().then((cfg: any) => {
      setFfmpeg(cfg.ffmpeg)
      setPad(cfg.pad)
      setMinDuration(cfg.minDuration)
      setDedup(cfg.dedup)
      setSeq(cfg.seq)
    })

    Events.On('split-progress', (event: any) => {
      const d = event.data
      setStage(d.stage)
      setPercent(d.percent)
      setCurrentFile(d.file || '')
    })

    Events.On('split-complete', (event: any) => {
      const d = event.data
      setRunning(false)
      setCurrentFile('')
      if (d.error) {
        setStatus('Error: ' + d.error)
        return
      }
      const r = d.result
      const repeated = r.repeated > 0 ? ` (${r.repeated} repeated)` : ''
      setStatus(`Done: ${r.count} files${repeated}`)
      setStage('')
      setPercent(100)
      onComplete(r.outDir)
    })
  }, [])

  const handleSelectMovie = async () => {
    try {
      const path = await SplitService.SelectMovieFile()
      if (!path) return
      setMovie(path as string)
      setStatus('')
      const def = await SplitService.DefaultOutputDir(path as string)
      setOutDir(def as string)
    } catch (e) {
      console.error(e)
    }
  }

  const handleSelectOutDir = async () => {
    try {
      const path = await SplitService.SelectOutputDirectory()
      if (path) setOutDir(path as string)
    } catch (e) {
      console.error(e)
    }
  }

  const handleSelectFfmpeg = async () => {
    try {
      const path = await SplitService.SelectFFmpegBinary()
      if (path) setFfmpeg(path as string)
    } catch (e) {
      console.error(e)
    }
  }

  const handleSplit = async () => {
    try {
      await SplitService.SetConfig({ ffmpeg, pad, minDuration, dedup, seq } as any)

      // 出力先に前回の結果が残っていると連番・時系列が混ざるため確認する
      const existing = await SplitService.ExistingOutputCount(outDir)
      let force = false
      if (existing > 0) {
        const ok = window.confirm(
          `The output directory already contains ${existing} file(s).\n` +
          `Replace them?`
        )
        if (!ok) return
        force = true
      }

      setRunning(true)
      setStatus('Starting...')
      setStage('')
      setPercent(0)
      await SplitService.SplitMovie(movie, outDir, force)
    } catch (e: any) {
      setRunning(false)
      setStatus('Error: ' + (e?.message ?? e))
    }
  }

  const handleStop = () => {
    SplitService.StopSplit()
    setStatus('Stopping...')
  }

  const stageLabel = stage ? (STAGE_LABELS[stage] ?? stage) : ''

  return (
    <div className="transcribe-panel split-panel">
      <h3>Movie Split</h3>

      <div className="form-row">
        <label>FFmpeg:</label>
        <div className="input-with-btn">
          <input value={ffmpeg} onChange={e => setFfmpeg(e.target.value)} />
          <button onClick={handleSelectFfmpeg}>...</button>
        </div>
      </div>

      <div className="form-row">
        <label>Movie:</label>
        <div className="input-with-btn">
          <input value={movie} onChange={e => setMovie(e.target.value)} placeholder="Path to a movie file" />
          <button onClick={handleSelectMovie}>...</button>
        </div>
      </div>

      <div className="form-row">
        <label>Output:</label>
        <div className="input-with-btn">
          <input value={outDir} onChange={e => setOutDir(e.target.value)} placeholder="<movie>_wav" />
          <button onClick={handleSelectOutDir}>...</button>
        </div>
      </div>

      <div className="form-row split-numbers">
        <div>
          <label>Padding (s):</label>
          <input type="number" step="0.05" min="0" value={pad}
            onChange={e => setPad(Number(e.target.value))} />
        </div>
        <div>
          <label>Min length (s):</label>
          <input type="number" step="0.05" min="0" value={minDuration}
            onChange={e => setMinDuration(Number(e.target.value))} />
        </div>
      </div>

      <div className="split-options">
        <label>
          <input type="checkbox" checked={dedup} onChange={e => setDedup(e.target.checked)} />
          Drop repeated text
        </label>
        <label>
          <input type="checkbox" checked={seq} onChange={e => setSeq(e.target.checked)} />
          Sequential numbering
        </label>
      </div>

      <div className="transcribe-actions">
        {running ? (
          <button className="stop-btn" onClick={handleStop}>Stop</button>
        ) : (
          <button onClick={handleSplit} disabled={!movie}>Split Movie</button>
        )}
      </div>

      {(running || status) && (
        <div className="transcribe-progress">
          {running && (
            <div className="progress-bar-container">
              <div className="progress-bar-fill" style={{ width: `${percent}%` }} />
            </div>
          )}
          <div className="progress-info">
            <span>{running ? `${stageLabel} ${percent}%` : status}</span>
            {currentFile && <span className="progress-current">{currentFile}</span>}
          </div>
        </div>
      )}
    </div>
  )
}
