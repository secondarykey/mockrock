import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import Modal from './Modal'
import { errorText } from './voice'

interface Props {
  // quit: ウィンドウを閉じる / open: 別のディレクトリを開く（溜めた編集は読み込み直しで消える）
  action: 'quit' | 'open'
  // 選ばれた方法で続ける。失敗したら投げる（ダイアログに出す）
  onConfirm: (save: boolean) => Promise<void>
  onClose: () => void
}

// 見つからないファイルがあるため保存していない編集があるとき、それが失われる操作の前に出す
export default function UnsavedConfirmDialog({ action, onConfirm, onClose }: Props) {
  const { t } = useTranslation()
  const [error, setError] = useState('')

  const confirm = async (save: boolean) => {
    try {
      await onConfirm(save)
    } catch (e) {
      setError(errorText(e))
    }
  }

  return (
    <Modal
      title={t('unsaved.title')}
      onClose={onClose}
      footer={<>
        <span className="modal-footer-spacer">
          {error && <span className="server-error">{t('common.error', { message: error })}</span>}
        </span>
        <button onClick={onClose}>{t('common.cancel')}</button>
        <button onClick={() => confirm(false)}>{t(`unsaved.${action}.discard`)}</button>
        <button className="primary" onClick={() => confirm(true)}>{t(`unsaved.${action}.save`)}</button>
      </>}
    >
      <p>{t('unsaved.message')}</p>
    </Modal>
  )
}
