import { useState, useRef, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

interface FileInfo {
  index: number
  fileName: string
  value: string
  duration: number
}

interface Props {
  files: FileInfo[]
  sortedIndexes: number[]
  currentIndex: number
  loopGap: number
  onLoopGapChange: (gap: number) => void
  onCommit: (index: number, text: string) => void
  onCurrentChange: (index: number) => void
  onExit: () => void
}

export default function ContinuousInput({
  files, sortedIndexes, currentIndex, loopGap,
  onLoopGapChange, onCommit, onCurrentChange, onExit,
}: Props) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const current = files.find(f => f.index === currentIndex)

  useEffect(() => {
    setText(current?.value || '')
    setTimeout(() => {
      inputRef.current?.focus()
      inputRef.current?.select()
    }, 0)
  }, [currentIndex])

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  const navigate = (direction: number): number | null => {
    const pos = sortedIndexes.indexOf(currentIndex)
    if (pos < 0) return sortedIndexes[0] ?? null
    const next = pos + direction
    if (next < 0 || next >= sortedIndexes.length) return null
    return sortedIndexes[next]
  }

  const currentPos = sortedIndexes.indexOf(currentIndex)

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      onCommit(currentIndex, text)
      const next = navigate(1)
      if (next != null) {
        onCurrentChange(next)
      } else {
        onExit()
      }
    } else if (e.key === 'Escape') {
      e.preventDefault()
      onExit()
    } else if (e.key === 'ArrowUp' && e.ctrlKey) {
      e.preventDefault()
      const prev = navigate(-1)
      if (prev != null) {
        onCommit(currentIndex, text)
        onCurrentChange(prev)
      }
    } else if (e.key === 'ArrowDown' && e.ctrlKey) {
      e.preventDefault()
      const next = navigate(1)
      if (next != null) {
        onCommit(currentIndex, text)
        onCurrentChange(next)
      }
    }
  }

  const done = files.filter(f => f.value && f.value !== '').length

  return (
    <div className="continuous-input">
      <div className="ci-header">
        <span className="ci-title">{t('continuous.title')}</span>
        <span className="ci-progress">{t('continuous.progress', { pos: currentPos + 1, total: sortedIndexes.length, done })}</span>
        <button className="ci-exit" onClick={onExit}>{t('continuous.exit')}</button>
      </div>

      <div className="ci-gap-setting">
        <label>{t('continuous.repeatGap')}</label>
        <input
          type="number"
          min="0"
          max="10"
          step="0.5"
          value={loopGap}
          onChange={e => onLoopGapChange(parseFloat(e.target.value) || 0)}
          className="ci-gap-input"
        />
        <span>{t('continuous.seconds')}</span>
      </div>

      <div className="ci-current">
        <span className="ci-filename">{current?.fileName || ''}</span>
      </div>

      <input
        ref={inputRef}
        className="ci-text-input"
        value={text}
        onChange={e => setText(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder={t('continuous.placeholder')}
      />

      <div className="ci-help">
        {t('continuous.help')}
      </div>
    </div>
  )
}
