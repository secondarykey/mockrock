import { useTranslation } from 'react-i18next'
import { SERVER_STATES } from './useServer'

const isKnown = (s: string): s is typeof SERVER_STATES[number] => (SERVER_STATES as readonly string[]).includes(s)

// サーバの状態のバッジ（入力欄の下とサーバ画面で同じ見た目にする）
export default function ServerState({ state }: { state: string }) {
  const { t } = useTranslation()
  return <span className={`server-state ${state}`}>{isKnown(state) ? t(`server.state.${state}`) : state}</span>
}
