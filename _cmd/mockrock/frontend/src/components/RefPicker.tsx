import { useState, useEffect, useMemo, useRef } from 'react'
import * as FileService from '@bindings/fileservice.js'
import { useAudioVolume } from '../volume'

interface FileInfo {
  index: number
  fileName: string
  value: string
  duration: number
  favorite: boolean
}

interface Props {
  onSelect: (paths: string[]) => void
  onClose: () => void
}

const formatDuration = (sec: number) => sec > 0 ? sec.toFixed(1) + 's' : ''

// mockrock で開いている一覧から参照音声を選ぶ
export default function RefPicker({ onSelect, onClose }: Props) {
  const [files, setFiles] = useState<FileInfo[]>([])
  const [dir, setDir] = useState('')
  const [filter, setFilter] = useState('')
  const [favOnly, setFavOnly] = useState(false)
  const [checked, setChecked] = useState<Set<number>>(new Set())
  const [playing, setPlaying] = useState(-1)
  const audioRef = useRef<HTMLAudioElement | null>(null)
  const vol = useAudioVolume()

  useEffect(() => {
    FileService.GetDir().then(d => setDir(d as string))
    FileService.GetFiles().then((r: any) => setFiles(r ?? []))
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const shown = useMemo(() => {
    const q = filter.toLowerCase()
    return files.filter(f =>
      (!favOnly || f.favorite) &&
      (!q || f.value.toLowerCase().includes(q) || f.fileName.toLowerCase().includes(q))
    )
  }, [files, filter, favOnly])

  const toggle = (index: number) => {
    setChecked(prev => {
      const next = new Set(prev)
      if (next.has(index)) next.delete(index)
      else next.add(index)
      return next
    })
  }

  const handlePlay = async (index: number) => {
    const a = audioRef.current
    if (!a) return
    if (playing === index) {
      a.pause()
      setPlaying(-1)
      return
    }
    try {
      a.src = await FileService.GetFileURL(index)
      await a.play()
      setPlaying(index)
    } catch (e) {
      console.error(e)
    }
  }

  const handleOK = async () => {
    // 一覧の並び順で渡す（参照音声は表示順に連結されるため）
    const indexes = files.map(f => f.index).filter(i => checked.has(i))
    try {
      const paths = (await FileService.FilePaths(indexes)) as string[]
      onSelect(paths ?? [])
    } catch (e) {
      console.error(e)
    }
  }

  return (
    <div className="modal-overlay" onMouseDown={e => { if (e.target === e.currentTarget) onClose() }}>
      <div className="modal ref-picker">
        <div className="ref-picker-header">
          <h3>Select Reference Audio</h3>
          <span className="ref-picker-dir" title={dir}>{dir || 'No directory opened'}</span>
        </div>
        <div className="ref-picker-filter">
          <input value={filter} onChange={e => setFilter(e.target.value)} placeholder="Search..." autoFocus />
          <label>
            <input type="checkbox" checked={favOnly} onChange={e => setFavOnly(e.target.checked)} />
            ★
          </label>
        </div>
        <div className="ref-picker-list">
          <table>
            <tbody>
              {shown.map(f => (
                <tr key={f.index}
                  className={checked.has(f.index) ? 'selected' : ''}
                  onClick={() => toggle(f.index)}>
                  <td className="ref-picker-check">
                    <input type="checkbox" checked={checked.has(f.index)} readOnly />
                  </td>
                  <td className="ref-picker-play">
                    <button onClick={e => { e.stopPropagation(); handlePlay(f.index) }}>
                      {playing === f.index ? '■' : '▶'}
                    </button>
                  </td>
                  <td className="ref-picker-fav">{f.favorite ? '★' : ''}</td>
                  <td className="ref-picker-text">
                    <div>{f.value || f.fileName}</div>
                    {f.value && <div className="ref-picker-name">{f.fileName}</div>}
                  </td>
                  <td className="ref-picker-dur">{formatDuration(f.duration)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="ref-picker-footer">
          <span>{checked.size > 0 ? `${checked.size} selected` : ''}</span>
          <button onClick={onClose}>Cancel</button>
          <button className="primary" onClick={handleOK} disabled={checked.size === 0}>Add</button>
        </div>
        <audio ref={el => { audioRef.current = el; vol.ref(el) }}
          onVolumeChange={vol.onVolumeChange} onEnded={() => setPlaying(-1)} />
      </div>
    </div>
  )
}
