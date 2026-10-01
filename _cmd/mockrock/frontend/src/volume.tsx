import { createContext, useContext, useState, useEffect, useCallback, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

// アプリ全体の再生音量（マスタ）。すべての audio はこの値に従い、
// どのプレイヤーで音量を変えてもマスタへ反映する。

const VOLUME_KEY = 'mockrock.volume'
const LEGACY_KEYS = ['mockrock.voice.volume']

const loadVolume = () => {
  try {
    for (const key of [VOLUME_KEY, ...LEGACY_KEYS]) {
      const v = parseFloat(localStorage.getItem(key) ?? '')
      if (v >= 0 && v <= 1) return v
    }
  } catch { /* 保存できない環境では既定値 */ }
  return 0.5
}

interface VolumeState {
  volume: number
  setVolume: (v: number) => void
}

const VolumeContext = createContext<VolumeState>({ volume: 0.5, setVolume: () => {} })

export function VolumeProvider({ children }: { children: ReactNode }) {
  const [volume, setVolume] = useState(loadVolume)
  useEffect(() => {
    try { localStorage.setItem(VOLUME_KEY, String(volume)) } catch { /* 無視 */ }
  }, [volume])
  return <VolumeContext.Provider value={{ volume, setVolume }}>{children}</VolumeContext.Provider>
}

export const useVolume = () => useContext(VolumeContext)

// audio 要素をマスタ音量に結び付ける。ref と onVolumeChange をそのまま渡す
export function useAudioVolume() {
  const { volume, setVolume } = useVolume()
  const ref = useCallback((el: HTMLAudioElement | null) => {
    if (el && Math.abs(el.volume - volume) > 0.001) el.volume = volume
  }, [volume])
  const onVolumeChange = useCallback((e: React.SyntheticEvent<HTMLAudioElement>) => {
    setVolume(e.currentTarget.volume)
  }, [setVolume])
  return { ref, onVolumeChange, volume }
}

export function MasterVolume() {
  const { volume, setVolume } = useVolume()
  const { t } = useTranslation()
  return (
    <div className="volume-control master-volume" title={t('toolbar.masterVolume')}>
      <span className="volume-icon">{volume === 0 ? '🔇' : volume < 0.5 ? '🔉' : '🔊'}</span>
      <input
        type="range"
        min="0"
        max="1"
        step="0.01"
        value={volume}
        onChange={e => setVolume(parseFloat(e.target.value))}
        className="volume-slider"
      />
      <span className="volume-label">{Math.round(volume * 100)}%</span>
    </div>
  )
}
