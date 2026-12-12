import { useTranslation } from 'react-i18next'

// 機能のそばに出す「未準備」（状態の表示。押すと設定画面が開くのはそばのボタン）
export default function NotReady({ show }: { show: boolean }) {
  const { t } = useTranslation()
  return show ? <span className="not-ready">{t('setup.notReady')}</span> : null
}
