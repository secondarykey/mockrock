import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import * as FileService from '@bindings/fileservice.js'

interface FileInfo {
  index: number
  fileName: string
  value: string
  hash: string
  duration: number
  favorite: boolean
}

function formatDuration(sec: number): string {
  if (!sec) return ''
  const m = Math.floor(sec / 60)
  const s = Math.floor(sec % 60)
  return m > 0 ? `${m}:${s.toString().padStart(2, '0')}` : `${s}s`
}

export type SortKey = 'no' | 'name' | 'dur' | 'text' | 'fav'
export type SortDir = 'asc' | 'desc'

interface Props {
  files: FileInfo[]
  sortedFiles: FileInfo[]
  selectedIndex: number
  playingIndex: number
  sortKey: SortKey
  sortDir: SortDir
  onSortChange: (key: SortKey) => void
  onSelect: (index: number) => void
  onPlay: (index: number) => void
  onValueChange: (index: number, value: string) => void
  onFavoriteChange: (index: number, favorite: boolean) => void
}

export default function FileList({
  sortedFiles, selectedIndex, playingIndex,
  sortKey, sortDir, onSortChange,
  onSelect, onPlay, onValueChange, onFavoriteChange,
}: Props) {
  const { t } = useTranslation()
  const [editingIndex, setEditingIndex] = useState<number>(-1)
  const [editValue, setEditValue] = useState<string>('')

  const sortIndicator = (key: SortKey) => {
    if (sortKey !== key) return ''
    return sortDir === 'asc' ? ' ▲' : ' ▼'
  }

  const startEdit = (index: number, currentValue: string) => {
    setEditingIndex(index)
    setEditValue(currentValue)
  }

  const commitEdit = (index: number) => {
    onValueChange(index, editValue)
    setEditingIndex(-1)
  }

  const handleToggleFavorite = async (e: React.MouseEvent, index: number) => {
    e.stopPropagation()
    try {
      const newState = await FileService.ToggleFavorite(index)
      onFavoriteChange(index, newState as boolean)
    } catch (err) {
      console.error(err)
    }
  }

  if (sortedFiles.length === 0) {
    return <div className="file-list-empty">{t('list.empty')}</div>
  }

  return (
    <div className="file-list">
      <table>
        <thead>
          <tr>
            <th className="col-play"></th>
            <th className="col-fav sortable" onClick={() => onSortChange('fav')}>{sortIndicator('fav')}</th>
            <th className="col-no sortable" onClick={() => onSortChange('no')}>{t('list.colNo')}{sortIndicator('no')}</th>
            <th className="col-name sortable" onClick={() => onSortChange('name')}>{t('list.colFile')}{sortIndicator('name')}</th>
            <th className="col-dur sortable" onClick={() => onSortChange('dur')}>{t('list.colDur')}{sortIndicator('dur')}</th>
            <th className="col-value sortable" onClick={() => onSortChange('text')}>{t('list.colText')}{sortIndicator('text')}</th>
          </tr>
        </thead>
        <tbody>
          {sortedFiles.map((file) => (
            <tr
              key={file.index}
              className={`${file.index === selectedIndex ? 'selected' : ''} ${file.favorite ? 'favorited' : ''}`}
              onClick={() => onSelect(file.index)}
            >
              <td className="col-play" onClick={(e) => { e.stopPropagation(); onPlay(file.index) }}>
                {playingIndex === file.index ? '⏸' : '▶'}
              </td>
              <td className="col-fav" onClick={(e) => handleToggleFavorite(e, file.index)}>
                {file.favorite ? '★' : '☆'}
              </td>
              <td className="col-no">{file.index + 1}</td>
              <td className="col-name" title={file.fileName}>
                {file.fileName}
              </td>
              <td className="col-dur">{formatDuration(file.duration)}</td>
              <td className="col-value" onDoubleClick={() => startEdit(file.index, file.value)}>
                {editingIndex === file.index ? (
                  <input
                    className="edit-input"
                    value={editValue}
                    onChange={(e) => setEditValue(e.target.value)}
                    onBlur={() => commitEdit(file.index)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') commitEdit(file.index)
                      if (e.key === 'Escape') setEditingIndex(-1)
                    }}
                    autoFocus
                    onClick={(e) => e.stopPropagation()}
                  />
                ) : (
                  <span className={file.value === 'not entered yet.' ? 'placeholder-text' : ''}>
                    {file.value}
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
