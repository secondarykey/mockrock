import { useState, useEffect, useRef } from 'react'
import { Events } from '@wailsio/runtime'
import { useTranslation } from 'react-i18next'
import * as SplitService from '@bindings/splitservice.js'
import Modal from './Modal'
import { useReadiness, getReadiness } from './useReadiness'
import NotReady from './NotReady'

interface Props {
  // onImported は切り出しが終わったとき。出力先を Open Directory と同じように開く
  onImported: (outDir: string) => void
  onOpenSettings: () => void
  onClose: () => void
}

// split-progress の stage（movieImport.stage.* に訳がある）
const STAGES = ['extract', 'transcribe', 'silence', 'write'] as const
type Stage = typeof STAGES[number]
const isStage = (s: string): s is Stage => (STAGES as readonly string[]).includes(s)

// フッタに出す状態。言語を切り替えても訳し直せるよう、文ではなく種類で持つ
type Status = { key: 'stopped' | 'stopping' } | { error: string } | null

// 動画から台詞ごとの WAV と list.tsv を作り、そのディレクトリを開く（Open Directory の取り込み版）
export default function MovieImportDialog({ onImported, onOpenSettings, onClose }: Props) {
  const { t } = useTranslation()
  const readiness = useReadiness('movieImport')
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
  const [status, setStatus] = useState<Status>(null)
  // stoppingRef は Stop を押した（中断のエラーは Stopped と出す）
  const stoppingRef = useRef(false)

  useEffect(() => {
    SplitService.GetConfig().then((cfg: any) => {
      setPad(cfg.pad)
      setMinDuration(cfg.minDuration)
      setDedup(cfg.dedup)
      setSeq(cfg.seq)
    })
    SplitService.IsRunning().then(r => setRunning(r))

    const offProgress = Events.On('split-progress', (event: any) => {
      const d = event.data
      setStage(d.stage)
      setPercent(d.percent)
      setCurrentFile(d.file || '')
    })

    const offComplete = Events.On('split-complete', (event: any) => {
      const d = event.data
      setRunning(false)
      setCurrentFile('')
      if (d.error) {
        setStatus(stoppingRef.current ? { key: 'stopped' } : { error: d.error })
        return
      }
      onImported(d.result.outDir)
    })

    return () => { offProgress(); offComplete() }
  }, [])

  const handleSelectMovie = async () => {
    try {
      const path = await SplitService.SelectMovieFile()
      if (!path) return
      setMovie(path as string)
      setStatus(null)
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

  // 設定が済んでいなければ、先に設定を開く
  const handleImport = async () => {
    try {
      if (!(await getReadiness('movieImport')).ready) {
        onOpenSettings()
        return
      }
      // ffmpeg のパスは設定画面で決めたものをそのまま使う
      const cfg: any = await SplitService.GetConfig()
      await SplitService.SetConfig({ ...cfg, pad, minDuration, dedup, seq })

      // 出力先に前回の結果が残っていると連番・時系列が混ざるため確認する
      const existing = await SplitService.ExistingOutputCount(outDir)
      let force = false
      if (existing > 0) {
        const ok = window.confirm(t('movieImport.confirmReplace', { count: existing }))
        if (!ok) return
        force = true
      }

      stoppingRef.current = false
      setRunning(true)
      setStatus(null)
      setStage('')
      setPercent(0)
      await SplitService.SplitMovie(movie, outDir, force)
    } catch (e: any) {
      setRunning(false)
      setStatus({ error: String(e?.message ?? e) })
    }
  }

  const handleStop = () => {
    stoppingRef.current = true
    SplitService.StopSplit()
    setStatus({ key: 'stopping' })
  }

  const stageLabel = isStage(stage) ? t(`movieImport.stage.${stage}`) : stage
  const statusText = !status ? ''
    : 'error' in status ? t('common.error', { message: status.error })
    : t(`movieImport.${status.key}`)

  // 実行中は閉じない（止めるときは Stop）
  const handleClose = () => { if (!running) onClose() }

  return (
    <Modal
      className="movie-import-dialog"
      title={t('movieImport.title')}
      onClose={handleClose}
      footer={<>
        <span className="modal-footer-spacer movie-import-status">
          {running ? (currentFile || statusText) : statusText}
        </span>
        {running ? (
          <button className="stop-btn" onClick={handleStop}>{t('common.stop')}</button>
        ) : (
          <>
            <NotReady show={readiness?.ready === false} />
            <button onClick={onClose}>{t('common.cancel')}</button>
            <button className="primary" onClick={handleImport} disabled={!movie}>{t('movieImport.import')}</button>
          </>
        )}
      </>}
    >
      <div className="movie-import-body">
        <div className="form-row">
          <label>{t('movieImport.movie')}</label>
          <div className="input-with-btn">
            <input value={movie} onChange={e => setMovie(e.target.value)} placeholder={t('movieImport.moviePlaceholder')}
              disabled={running} />
            <button onClick={handleSelectMovie} disabled={running}>...</button>
          </div>
        </div>

        <div className="form-row">
          <label>{t('movieImport.output')}</label>
          <div className="input-with-btn">
            <input value={outDir} onChange={e => setOutDir(e.target.value)} placeholder={t('movieImport.outputPlaceholder')}
              disabled={running} />
            <button onClick={handleSelectOutDir} disabled={running}>...</button>
          </div>
        </div>

        <div className="form-row split-numbers">
          <div>
            <label>{t('movieImport.padding')}</label>
            <input type="number" step="0.05" min="0" value={pad} disabled={running}
              onChange={e => setPad(Number(e.target.value))} />
          </div>
          <div>
            <label>{t('movieImport.minLength')}</label>
            <input type="number" step="0.05" min="0" value={minDuration} disabled={running}
              onChange={e => setMinDuration(Number(e.target.value))} />
          </div>
        </div>

        <div className="split-options">
          <label>
            <input type="checkbox" checked={dedup} disabled={running} onChange={e => setDedup(e.target.checked)} />
            {t('movieImport.dedup')}
          </label>
          <label>
            <input type="checkbox" checked={seq} disabled={running} onChange={e => setSeq(e.target.checked)} />
            {t('movieImport.seq')}
          </label>
        </div>

        {/* 表示の有無でダイアログの高さが変わらないよう、常に置いておく */}
        <div className="movie-import-progress">
          <div className="progress-bar-container">
            <div className="progress-bar-fill" style={{ width: `${running ? percent : 0}%` }} />
          </div>
          <div className="progress-info">
            <span>{running && stageLabel ? `${stageLabel} ${percent}%` : ''}</span>
          </div>
        </div>
      </div>
    </Modal>
  )
}
