import { SERVER_STATE_LABELS } from './useServer'

// サーバの状態のバッジ（入力欄の下とサーバ画面で同じ見た目にする）
export default function ServerState({ state }: { state: string }) {
  return <span className={`server-state ${state}`}>{SERVER_STATE_LABELS[state] ?? state}</span>
}
