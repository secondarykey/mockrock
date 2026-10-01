import { useRef, useEffect, useImperativeHandle, forwardRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useVolume } from '../volume'
import Waveform from './Waveform'

interface Props {
  url: string
  fileName: string
  loop?: boolean
  loopGap?: number
  onPlayStateChange?: (playing: boolean) => void
  onEnded?: () => void
  // children はプレイヤーの下に置く再生の操作（自動再生など）
  children?: React.ReactNode
}

export interface PlayerHandle {
  play: () => void
  pause: () => void
  toggle: () => void
}

const Player = forwardRef<PlayerHandle, Props>(({ url, fileName, loop, loopGap, onPlayStateChange, onEnded: onEndedProp, children }, ref) => {
  const audioRef = useRef<HTMLAudioElement>(null)
  const gapTimerRef = useRef<number | null>(null)
  const { volume, setVolume } = useVolume()
  const { t } = useTranslation()

  useImperativeHandle(ref, () => ({
    play: () => { audioRef.current?.play() },
    pause: () => {
      audioRef.current?.pause()
      if (gapTimerRef.current != null) {
        clearTimeout(gapTimerRef.current)
        gapTimerRef.current = null
      }
    },
    toggle: () => {
      const el = audioRef.current
      if (!el) return
      if (el.paused) { el.play() } else {
        el.pause()
        if (gapTimerRef.current != null) {
          clearTimeout(gapTimerRef.current)
          gapTimerRef.current = null
        }
      }
    },
  }))

  useEffect(() => {
    if (audioRef.current && url) {
      audioRef.current.load()
    }
    return () => {
      if (gapTimerRef.current != null) {
        clearTimeout(gapTimerRef.current)
        gapTimerRef.current = null
      }
    }
  }, [url])

  useEffect(() => {
    if (audioRef.current) {
      if (Math.abs(audioRef.current.volume - volume) > 0.001) audioRef.current.volume = volume
    }
  }, [volume, url])

  useEffect(() => {
    const el = audioRef.current
    if (!el) return

    const onPlay = () => onPlayStateChange?.(true)
    const onPause = () => {
      if (gapTimerRef.current == null) {
        onPlayStateChange?.(false)
      }
    }
    const onEnded = () => {
      if (loop) {
        const gap = (loopGap ?? 2) * 1000
        gapTimerRef.current = window.setTimeout(() => {
          gapTimerRef.current = null
          el.currentTime = 0
          el.play()
        }, gap)
      } else {
        onPlayStateChange?.(false)
        onEndedProp?.()
      }
    }

    el.addEventListener('play', onPlay)
    el.addEventListener('pause', onPause)
    el.addEventListener('ended', onEnded)
    return () => {
      el.removeEventListener('play', onPlay)
      el.removeEventListener('pause', onPause)
      el.removeEventListener('ended', onEnded)
    }
  }, [onPlayStateChange, onEndedProp, url, loop, loopGap])

  if (!url) {
    return (
      <div className="player">
        <div className="player-empty">{t('player.empty')}</div>
        {children}
      </div>
    )
  }

  return (
    <div className="player">
      <div className="player-filename">{fileName}</div>
      <Waveform url={url} audioRef={audioRef} />
      <audio ref={audioRef} controls src={url} crossOrigin="anonymous" style={{ width: '100%' }}
        onVolumeChange={e => setVolume(e.currentTarget.volume)} />
      {children}
    </div>
  )
})

export default Player
