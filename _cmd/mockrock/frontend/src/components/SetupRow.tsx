import { useTranslation } from 'react-i18next'
import { SetupProgress, isSetupStep } from './useSetup'

interface Props {
  // text は状態の表示（未準備・準備済み・更新があります など）
  text: string
  ready: boolean
  running: boolean
  // installed なら「更新」、まだなら「準備」
  installed: boolean
  // canStart は準備を始められるか（環境が対応していない・ほかの処理の実行中なら false）
  canStart: boolean
  title?: string
  // missing はこの準備が済んでいないために機能を始められないか（状態を目立たせる）
  missing?: boolean
  progress: SetupProgress | null
  error: string
  onStart: () => void
  onCancel: () => void
}

const mb = (b: number) => (b / 2 ** 20).toFixed(1) + ' MB'

// Mockrock が用意する環境の状態と準備（設定画面の Irodori-TTS・文字起こしのツールで共通）
export default function SetupRow({ text, ready, running, installed, canStart, title, missing, progress, error, onStart, onCancel }: Props) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <div className="setup-row">
        <span className={`setup-status${ready && !running ? ' ready' : missing && !running ? ' missing' : ''}`} title={title}>{text}</span>
        {running ? (
          <button className="stop-btn" onClick={onCancel}>{t('common.stop')}</button>
        ) : !ready && (
          <button className="primary" onClick={onStart} disabled={!canStart}>
            {installed ? t('settings.setupUpdate') : t('settings.setup')}
          </button>
        )}
      </div>
      {running && progress && (
        <div className="setup-progress">
          <div className="progress-bar-container">
            <div className={`progress-bar-fill${progress.total > 0 ? '' : ' indeterminate'}`}
              style={{ width: progress.total > 0 ? `${Math.min(100, progress.done / progress.total * 100)}%` : '100%' }} />
          </div>
          <div className="progress-info">
            <span>{isSetupStep(progress.step) ? t(`setup.step.${progress.step}`) : progress.step}</span>
            <span>{progress.total > 0 ? `${mb(progress.done)} / ${mb(progress.total)}` : ''}</span>
          </div>
        </div>
      )}
      {error && <div className="server-error">{error}</div>}
    </div>
  )
}
