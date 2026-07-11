import { useRef, useEffect, useState, useImperativeHandle, forwardRef } from 'react'

interface Props {
  url: string
  fileName: string
  loop?: boolean
  loopGap?: number
  onPlayStateChange?: (playing: boolean) => void
  onEnded?: () => void
}

export interface PlayerHandle {
  play: () => void
  pause: () => void
  toggle: () => void
}

const Player = forwardRef<PlayerHandle, Props>(({ url, fileName, loop, loopGap, onPlayStateChange, onEnded: onEndedProp }, ref) => {
  const audioRef = useRef<HTMLAudioElement>(null)
  const gapTimerRef = useRef<number | null>(null)
  const [volume, setVolume] = useState(0.5)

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
      audioRef.current.volume = volume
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

  const handleVolume = (e: React.ChangeEvent<HTMLInputElement>) => {
    setVolume(parseFloat(e.target.value))
  }

  if (!url) {
    return (
      <div className="player">
        <div className="player-empty">Select a file to play</div>
      </div>
    )
  }

  return (
    <div className="player">
      <div className="player-filename">{fileName}</div>
      <audio ref={audioRef} controls src={url} crossOrigin="anonymous" style={{ width: '100%' }} />
      <div className="volume-control">
        <span className="volume-icon">{volume === 0 ? '🔇' : volume < 0.5 ? '🔉' : '🔊'}</span>
        <input
          type="range"
          min="0"
          max="1"
          step="0.01"
          value={volume}
          onChange={handleVolume}
          className="volume-slider"
        />
        <span className="volume-label">{Math.round(volume * 100)}%</span>
      </div>
    </div>
  )
})

export default Player
