// 音声作成画面で共有する型と小物

export interface Person {
  id: string
  name: string
  caption: string
  seed: string
  refWavs: string[]
  created: string
  updated: string
}

export interface VoiceConfig {
  host: string
  port: number
  outDir: string
  serverDir: string
  uv: string
  syncExtra: string
}

export const emptyPerson = (): Person => ({
  id: '', name: '', caption: '', seed: '', refWavs: [], created: '', updated: '',
})

// 作成・更新日時はGo側で付けるため送らない（空文字は time.Time に変換できない）
export const toPayload = ({ created, updated, ...p }: Person) => p

export const baseName = (p: string) => p.split(/[\\/]/).pop() || p

export const errorText = (e: any) => e?.message ?? String(e)
