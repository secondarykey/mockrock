import { useRef, useEffect, useState, RefObject } from 'react'
import { themeColor, onThemeChange } from '../theme'

interface Props {
  url: string
  audioRef: RefObject<HTMLAudioElement>
}

// ピークは固定の分割数で一度だけ計算し、描画時に表示幅へ寄せる
const BUCKETS = 2000


interface Peaks {
  min: Float32Array
  max: Float32Array
  duration: number
}

let sharedCtx: AudioContext | null = null
// デコードだけに使うので、再生していなくても suspended のままで構わない
function audioContext(): AudioContext {
  if (!sharedCtx) sharedCtx = new AudioContext()
  return sharedCtx
}

function computePeaks(buf: AudioBuffer): Peaks {
  const min = new Float32Array(BUCKETS)
  const max = new Float32Array(BUCKETS)
  const len = buf.length
  for (let ch = 0; ch < buf.numberOfChannels; ch++) {
    const data = buf.getChannelData(ch)
    for (let b = 0; b < BUCKETS; b++) {
      const start = Math.floor(b * len / BUCKETS)
      const end = Math.max(start + 1, Math.floor((b + 1) * len / BUCKETS))
      let lo = min[b], hi = max[b]
      for (let i = start; i < end && i < len; i++) {
        const v = data[i]
        if (v < lo) lo = v
        if (v > hi) hi = v
      }
      min[b] = lo
      max[b] = hi
    }
  }
  return { min, max, duration: buf.duration }
}

export default function Waveform({ url, audioRef }: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const [peaks, setPeaks] = useState<Peaks | null>(null)

  // 音声を取得してピークを計算する（URL が変わったら前の取得は捨てる）
  useEffect(() => {
    setPeaks(null)
    if (!url) return
    const abort = new AbortController()
    fetch(url, { signal: abort.signal })
      .then(r => {
        if (!r.ok) throw new Error(r.statusText)
        return r.arrayBuffer()
      })
      .then(ab => audioContext().decodeAudioData(ab))
      .then(buf => {
        if (!abort.signal.aborted) setPeaks(computePeaks(buf))
      })
      .catch(err => {
        if (!abort.signal.aborted) console.warn('waveform:', err)
      })
    return () => abort.abort()
  }, [url])

  // 波形と再生位置を描く。再生中だけ毎フレーム描き直す
  useEffect(() => {
    const canvas = canvasRef.current
    const el = audioRef.current
    if (!canvas || !el) return

    const draw = () => {
      const dpr = window.devicePixelRatio || 1
      const w = Math.max(1, Math.round(canvas.clientWidth * dpr))
      const h = Math.max(1, Math.round(canvas.clientHeight * dpr))
      if (canvas.width !== w) canvas.width = w
      if (canvas.height !== h) canvas.height = h
      const g = canvas.getContext('2d')
      if (!g) return
      g.clearRect(0, 0, w, h)
      // 色は配色（app.css の --wave-*）に合わせる
      const colorWave = themeColor('--wave')
      const colorPlayed = themeColor('--wave-played')

      const mid = h / 2
      g.fillStyle = themeColor('--wave-axis')
      g.fillRect(0, Math.floor(mid), w, Math.max(1, Math.round(dpr)))
      if (!peaks) return

      const duration = peaks.duration || el.duration || 0
      const pos = duration > 0 ? Math.min(1, el.currentTime / duration) : 0
      const headX = pos * w
      const amp = mid * 0.95
      for (let x = 0; x < w; x++) {
        const b0 = Math.floor(x * BUCKETS / w)
        const b1 = Math.max(b0 + 1, Math.floor((x + 1) * BUCKETS / w))
        let lo = 0, hi = 0
        for (let b = b0; b < b1 && b < BUCKETS; b++) {
          if (peaks.min[b] < lo) lo = peaks.min[b]
          if (peaks.max[b] > hi) hi = peaks.max[b]
        }
        const top = mid - hi * amp
        const height = Math.max(1, (hi - lo) * amp)
        g.fillStyle = x < headX ? colorPlayed : colorWave
        g.fillRect(x, top, 1, height)
      }
      if (pos > 0) {
        g.fillStyle = themeColor('--wave-head')
        g.fillRect(Math.min(w - 1, Math.floor(headX)), 0, Math.max(1, Math.round(dpr)), h)
      }
    }

    let frame: number | null = null
    const loop = () => {
      draw()
      frame = requestAnimationFrame(loop)
    }
    const start = () => { if (frame == null) loop() }
    const stop = () => {
      if (frame != null) cancelAnimationFrame(frame)
      frame = null
      draw()
    }

    const ro = new ResizeObserver(draw)
    ro.observe(canvas)
    const offTheme = onThemeChange(draw)
    el.addEventListener('play', start)
    el.addEventListener('pause', stop)
    el.addEventListener('ended', stop)
    el.addEventListener('seeked', draw)
    el.addEventListener('loadedmetadata', draw)
    if (el.paused) draw(); else start()
    return () => {
      ro.disconnect()
      offTheme()
      el.removeEventListener('play', start)
      el.removeEventListener('pause', stop)
      el.removeEventListener('ended', stop)
      el.removeEventListener('seeked', draw)
      el.removeEventListener('loadedmetadata', draw)
      if (frame != null) cancelAnimationFrame(frame)
    }
  }, [peaks, audioRef, url])

  // クリック・ドラッグでシーク
  const seek = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const el = audioRef.current
    const duration = peaks?.duration || el?.duration || 0
    if (!el || !(duration > 0)) return
    const rect = e.currentTarget.getBoundingClientRect()
    const ratio = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width))
    el.currentTime = ratio * duration
  }

  return (
    <canvas ref={canvasRef} className="waveform"
      onPointerDown={e => { e.currentTarget.setPointerCapture(e.pointerId); seek(e) }}
      onPointerMove={e => { if (e.currentTarget.hasPointerCapture(e.pointerId)) seek(e) }} />
  )
}
