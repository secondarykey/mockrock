import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import * as FileService from '@bindings/fileservice.js'
import Modal from './Modal'
import { errorText } from './voice'

interface Props {
  onClose: () => void
}

// 見つからないファイルがあるため保存していない編集があるとき、ウィンドウを閉じる前に出す
export default function CloseConfirmDialog({ onClose }: Props) {
  const { t } = useTranslation()
  const [error, setError] = useState('')

  const quit = async (save: boolean) => {
    try {
      await FileService.Quit(save)
    } catch (e) {
      setError(errorText(e))
    }
  }

  return (
    <Modal
      title={t('closeConfirm.title')}
      onClose={onClose}
      footer={<>
        <span className="modal-footer-spacer">
          {error && <span className="server-error">{t('common.error', { message: error })}</span>}
        </span>
        <button onClick={onClose}>{t('common.cancel')}</button>
        <button onClick={() => quit(false)}>{t('closeConfirm.discard')}</button>
        <button className="primary" onClick={() => quit(true)}>{t('closeConfirm.save')}</button>
      </>}
    >
      <p>{t('closeConfirm.message')}</p>
    </Modal>
  )
}
