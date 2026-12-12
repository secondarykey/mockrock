// 音声作成画面で共有する型と小物

// 参照音声。ハッシュとサイズは Go 側で保存時に補う（リネーム・移動の追跡用）
export interface RefWav {
  path: string
  hash: string
  size: number
}

export interface Person {
  id: string
  name: string
  caption: string
  seed: string
  refWavs: RefWav[]
  created: string
  updated: string
}

export interface VoiceConfig {
  host: string
  port: number
  outDir: string
  // managed なら Mockrock が用意した Irodori-TTS を使う（false なら serverDir / uv / syncExtra）
  managed: boolean
  serverDir: string
  uv: string
  syncExtra: string
  // 最後の Generate から autoReleaseMinutes 分たったら、このアプリから起動したサーバを止める
  autoRelease: boolean
  autoReleaseMinutes: number
}

export const emptyPerson = (): Person => ({
  id: '', name: '', caption: '', seed: '', refWavs: [], created: '', updated: '',
})

// 作成・更新日時はGo側で付けるため送らない（空文字は time.Time に変換できない）
export const toPayload = ({ created, updated, ...p }: Person) => p

export const baseName = (p: string) => p.split(/[\\/]/).pop() || p

export const errorText = (e: any) => e?.message ?? String(e)
