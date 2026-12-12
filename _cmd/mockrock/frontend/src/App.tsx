import { useState, useEffect, useCallback, useRef, useMemo } from 'react'
import { Events } from '@wailsio/runtime'
import { useTranslation } from 'react-i18next'
import * as FileService from '@bindings/fileservice.js'
import FileList, { SortKey, SortDir } from './components/FileList'
import Player, { PlayerHandle } from './components/Player'
import TranscribePanel from './components/TranscribePanel'
import MovieImportDialog from './components/MovieImportDialog'
import ContinuousInput from './components/ContinuousInput'
import VoiceView from './components/VoiceView'
import SettingsDialog, { SettingsTab } from './components/SettingsDialog'
import UnsavedConfirmDialog from './components/UnsavedConfirmDialog'
import { MasterVolume } from './volume'
import './app.css'

interface FileInfo {
  index: number
  fileName: string
  value: string
  hash: string
  duration: number
  favorite: boolean
}

function sortFiles(files: FileInfo[], key: SortKey, dir: SortDir): FileInfo[] {
  const sorted = [...files]
  const d = dir === 'asc' ? 1 : -1
  sorted.sort((a, b) => {
    switch (key) {
      case 'no':    return (a.index - b.index) * d
      case 'name':  return a.fileName.localeCompare(b.fileName) * d
      case 'dur':   return ((a.duration || 0) - (b.duration || 0)) * d
      case 'text':  return a.value.localeCompare(b.value) * d
      case 'fav':   return ((a.favorite ? 1 : 0) - (b.favorite ? 1 : 0)) * d
      default:      return 0
    }
  })
  return sorted
}

function App() {
  const { t } = useTranslation()
  const [files, setFiles] = useState<FileInfo[]>([])
  const [selectedIndex, setSelectedIndex] = useState<number>(-1)
  const [playingIndex, setPlayingIndex] = useState<number>(-1)
  const [audioURL, setAudioURL] = useState<string>('')
  const [dir, setDir] = useState<string>('')
  const [continuousMode, setContinuousMode] = useState(false)
  const [voiceMode, setVoiceMode] = useState(false)
  // TTS タブは一度開いたら隠すだけにする（タブを行き来しても生成履歴を残すため）
  const [voiceOpened, setVoiceOpened] = useState(false)
  const [autoPlayMode, setAutoPlayMode] = useState(false)
  const [loopGap, setLoopGap] = useState(2)
  const [sortKey, setSortKey] = useState<SortKey>('no')
  const [sortDir, setSortDir] = useState<SortDir>('asc')
  const [filterText, setFilterText] = useState('')
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('general')
  // openSettings は設定画面を開く。tab を渡せばそのタブ、無ければ前に開いていたタブ
  const openSettings = (tab?: SettingsTab) => {
    if (tab) setSettingsTab(tab)
    setSettingsOpen(true)
  }
  const [movieImportOpen, setMovieImportOpen] = useState(false)
  // 見つからないファイルがあるため保存を見送っている編集があるか（Go の list-unsaved）
  const [unsaved, setUnsaved] = useState(false)
  // 溜めた編集が失われる操作（終了・別のディレクトリを開く）の前の確認
  const [unsavedConfirm, setUnsavedConfirm] = useState<{ action: 'quit' } | { action: 'open', path: string } | null>(null)
  const playerRef = useRef<PlayerHandle>(null)

  const filteredFiles = useMemo(() => {
    if (!filterText) return files
    const q = filterText.toLowerCase()
    return files.filter(f =>
      f.value.toLowerCase().includes(q) || f.fileName.toLowerCase().includes(q)
    )
  }, [files, filterText])

  const sortedFiles = useMemo(() => sortFiles(filteredFiles, sortKey, sortDir), [filteredFiles, sortKey, sortDir])
  const sortedIndexes = useMemo(() => sortedFiles.map(f => f.index), [sortedFiles])

  const sortKeyRef = useRef(sortKey)
  useEffect(() => { sortKeyRef.current = sortKey }, [sortKey])

  const handleSortChange = useCallback((key: SortKey) => {
    if (sortKeyRef.current === key) {
      setSortDir(d => d === 'asc' ? 'desc' : 'asc')
    } else {
      setSortKey(key)
      setSortDir('asc')
    }
  }, [])

  // 開いた・読み直したときに増えた／見つからないファイルの数（言語を切り替えても訳し直せるよう数で持つ）
  const [notice, setNotice] = useState({ newFiles: 0, lostFiles: 0 })

  const applyRefreshResult = (result: any) => {
    setFiles((result?.files ?? []) as any)
    setNotice({ newFiles: result?.newFiles?.length ?? 0, lostFiles: result?.lostFiles?.length ?? 0 })
  }

  const noticeText = [
    notice.newFiles ? t('list.newFiles', { count: notice.newFiles }) : '',
    notice.lostFiles ? t('list.missingFiles', { count: notice.lostFiles }) : '',
  ].filter(Boolean).join(' / ')

  const resetSelection = () => {
    setSelectedIndex(-1)
    setPlayingIndex(-1)
    setAudioURL('')
  }

  const openDirectory = useCallback(async (path: string) => {
    try {
      const result = await FileService.OpenDirectory(path)
      applyRefreshResult(result)
      setDir(path)
      resetSelection()
      FileService.FillDurations().then((updated: any) => {
        if (updated) setFiles(updated)
      })
    } catch (e) {
      console.error(e)
    }
  }, [])

  // 開き直すと溜めた編集は読み込み直した list.tsv で置き換わるので、先に確認する
  const requestOpenDirectory = (path: string) => {
    if (unsaved) {
      setUnsavedConfirm({ action: 'open', path })
      return
    }
    openDirectory(path)
  }

  const handleSelectDir = async () => {
    const selected = await FileService.SelectDirectory()
    if (!selected) return
    requestOpenDirectory(selected as string)
  }

  const handleUnsavedConfirm = async (save: boolean) => {
    if (!unsavedConfirm) return
    if (unsavedConfirm.action === 'quit') {
      await FileService.Quit(save)
      return
    }
    if (save) await FileService.Save()
    setUnsavedConfirm(null)
    await openDirectory(unsavedConfirm.path)
  }

  const handleRefresh = async () => {
    try {
      const result = await FileService.Refresh()
      applyRefreshResult(result)
      resetSelection()
      FileService.FillDurations().then((updated: any) => {
        if (updated) setFiles(updated)
      })
    } catch (e) {
      console.error(e)
    }
  }

  const [renameArmed, setRenameArmed] = useState(false)

  const handleRename = async () => {
    if (!renameArmed) {
      setRenameArmed(true)
      setTimeout(() => setRenameArmed(false), 4000)
      return
    }
    setRenameArmed(false)
    try {
      const result = await FileService.RenameFiles()
      if (result) setFiles(result as any)
      resetSelection()
      setSaveMessage('renamed')
      setTimeout(() => setSaveMessage(''), 2000)
    } catch (e) {
      console.error(e)
      setSaveMessage('renameFailed')
      setTimeout(() => setSaveMessage(''), 3000)
    }
  }

  const selectedIndexRef = useRef(selectedIndex)
  useEffect(() => { selectedIndexRef.current = selectedIndex }, [selectedIndex])

  const selectAndLoad = useCallback(async (index: number) => {
    setSelectedIndex(index)
    setPlayingIndex(-1)
    try {
      const url = await FileService.GetFileURL(index)
      setAudioURL(url)
      return url
    } catch (e) {
      console.error(e)
      return ''
    }
  }, [])

  const handleSelect = useCallback(async (index: number) => {
    await selectAndLoad(index)
  }, [selectAndLoad])

  const handlePlay = useCallback(async (index: number) => {
    if (index === selectedIndex && playingIndex === index) {
      playerRef.current?.toggle()
      return
    }
    if (index === selectedIndex) {
      playerRef.current?.play()
      return
    }
    await selectAndLoad(index)
    setTimeout(() => playerRef.current?.play(), 100)
  }, [selectedIndex, playingIndex, selectAndLoad])

  const handlePlayStateChange = useCallback((playing: boolean) => {
    setPlayingIndex(playing ? selectedIndexRef.current : -1)
  }, [])

  const sortedIndexesRef = useRef(sortedIndexes)
  useEffect(() => { sortedIndexesRef.current = sortedIndexes }, [sortedIndexes])

  const autoPlayModeRef = useRef(autoPlayMode)
  useEffect(() => { autoPlayModeRef.current = autoPlayMode }, [autoPlayMode])

  const handleTrackEnded = useCallback(async () => {
    if (!autoPlayModeRef.current) return
    const indexes = sortedIndexesRef.current
    const currentPos = indexes.indexOf(selectedIndexRef.current)
    if (currentPos < 0 || currentPos >= indexes.length - 1) {
      setAutoPlayMode(false)
      return
    }
    const nextIndex = indexes[currentPos + 1]
    await selectAndLoad(nextIndex)
    setTimeout(() => playerRef.current?.play(), 100)
  }, [selectAndLoad])

  const toggleAutoPlay = () => {
    if (autoPlayMode) {
      setAutoPlayMode(false)
      return
    }
    setAutoPlayMode(true)
    if (playingIndex < 0) {
      const start = selectedIndex >= 0 ? selectedIndex : (sortedIndexes.length > 0 ? sortedIndexes[0] : -1)
      if (start >= 0) {
        selectAndLoad(start).then(() => setTimeout(() => playerRef.current?.play(), 100))
      }
    }
  }

  const handleValueChange = useCallback(async (index: number, value: string) => {
    await FileService.UpdateValue(index, value)
    setFiles(prev => prev.map(f => f.index === index ? { ...f, value } : f))
  }, [])

  const handleFavoriteChange = useCallback((index: number, favorite: boolean) => {
    setFiles(prev => prev.map(f => f.index === index ? { ...f, favorite } : f))
  }, [])

  // 保存・リネーム・削除の結果（list.* のキー）
  const [saveMessage, setSaveMessage] = useState<'' | 'saved' | 'saveFailed' | 'renamed' | 'renameFailed' | 'deleted' | 'deleteFailed'>('')

  // 一括文字起こしの実行中は行を消さない（文字起こしは開始時の番号で結果を書くため）
  const [transcribing, setTranscribing] = useState(false)
  const [deleteArmed, setDeleteArmed] = useState(false)

  // 選んでいるファイルをごみ箱へ移し、一覧から外す。続けて並び順で次（無ければ前）の行を選ぶ
  const handleDelete = async () => {
    if (selectedIndex < 0) return
    if (!deleteArmed) {
      setDeleteArmed(true)
      setTimeout(() => setDeleteArmed(false), 4000)
      return
    }
    setDeleteArmed(false)
    const target = selectedIndex
    const pos = sortedIndexes.indexOf(target)
    const neighbor = pos >= 0 ? (sortedFiles[pos + 1] ?? sortedFiles[pos - 1]) : undefined
    // 再生中のファイルを手放してから消す
    setAutoPlayMode(false)
    playerRef.current?.pause()
    resetSelection()
    try {
      const result = ((await FileService.DeleteFile(target)) ?? []) as FileInfo[]
      setFiles(result)
      // 番号は詰まるので、ファイル名で引き直す
      const next = neighbor && result.find(f => f.fileName === neighbor.fileName)
      if (next) selectAndLoad(next.index)
      setSaveMessage('deleted')
      setTimeout(() => setSaveMessage(''), 2000)
    } catch (e) {
      console.error(e)
      selectAndLoad(target)
      setSaveMessage('deleteFailed')
      setTimeout(() => setSaveMessage(''), 3000)
    }
  }

  // 保存ボタンが意味を持つのは、見つからないファイルがあって自動保存を見送っている間だけ
  const canSave = notice.lostFiles > 0 || unsaved

  const handleSave = async () => {
    try {
      await FileService.Save()
      // 見つからないファイルの記録は保存で手放したので、知らせも消す
      setNotice(n => ({ ...n, lostFiles: 0 }))
      setSaveMessage('saved')
      setTimeout(() => setSaveMessage(''), 2000)
    } catch (e) {
      console.error(e)
      setSaveMessage('saveFailed')
      setTimeout(() => setSaveMessage(''), 3000)
    }
  }

  // --- Continuous Input Mode ---

  const enterContinuousMode = () => {
    let startIndex: number
    if (selectedIndex >= 0) {
      startIndex = selectedIndex
    } else if (sortedIndexes.length > 0) {
      startIndex = sortedIndexes[0]
    } else {
      return
    }
    setContinuousMode(true)
    startContinuousAt(startIndex)
  }

  const startContinuousAt = async (index: number) => {
    await selectAndLoad(index)
    setTimeout(() => playerRef.current?.play(), 100)
  }

  const handleContinuousCommit = useCallback(async (index: number, text: string) => {
    await FileService.UpdateValue(index, text)
    setFiles(prev => prev.map(f => f.index === index ? { ...f, value: text } : f))
  }, [])

  const handleContinuousCurrentChange = useCallback(async (index: number) => {
    await selectAndLoad(index)
    setTimeout(() => playerRef.current?.play(), 100)
  }, [selectAndLoad])

  const exitContinuousMode = useCallback(() => {
    setContinuousMode(false)
    playerRef.current?.pause()
  }, [])

  const handleTranscribeSelectIndex = useCallback((index: number) => {
    setSelectedIndex(index)
  }, [])

  useEffect(() => {
    Events.On('transcribe-progress', (event: any) => {
      const data = event.data
      if (data.status === 'done') {
        setFiles(prev => prev.map(f =>
          f.index === data.index ? { ...f, value: data.text } : f
        ))
      }
    })

    // 音声作成の結果が一覧に追加されたとき
    Events.On('list-changed', () => {
      FileService.GetFiles().then((result: any) => {
        if (result) setFiles(result)
      })
    })

    Events.On('list-unsaved', (event: any) => {
      setUnsaved(!!event.data)
    })

    // 保存していない編集があるままウィンドウを閉じようとしたとき（main.go の WindowClosing のフック）
    Events.On('close-requested', () => {
      setUnsavedConfirm({ action: 'quit' })
    })

    Events.On('transcribe-complete', () => {
      FileService.GetFiles().then((result: any) => {
        if (result) setFiles(result)
      })
    })
  }, [])

  return (
    <div className="app">
      <header className="toolbar">
        <nav className="mode-tabs">
          <button className={voiceMode ? '' : 'active'} onClick={() => setVoiceMode(false)}>{t('toolbar.list')}</button>
          <button className={voiceMode ? 'active' : ''} disabled={continuousMode}
            onClick={() => { setVoiceMode(true); setVoiceOpened(true) }}>{t('toolbar.tts')}</button>
        </nav>
        <MasterVolume />
        <button className="settings-btn" onClick={() => openSettings()} title={t('toolbar.settings')}>⚙</button>
      </header>

      {voiceOpened && <VoiceView active={voiceMode} listDir={dir} onOpenSettings={() => openSettings('voice')} />}
      {!voiceMode && (
      <div className="main-content">
        {movieImportOpen && (
          <MovieImportDialog
            onImported={outDir => { setMovieImportOpen(false); requestOpenDirectory(outDir) }}
            onOpenSettings={() => openSettings('transcribe')}
            onClose={() => setMovieImportOpen(false)}
          />
        )}
        <div className="left-panel">
          {/* 一覧の操作: 上に読み込み・絞り込み、下にファイルへの書き込み */}
          <div className="action-bar list-bar">
            <button onClick={handleSelectDir}>{t('list.openDirectory')}</button>
            <button onClick={() => setMovieImportOpen(true)} disabled={continuousMode}>{t('list.movieImport')}</button>
            <button onClick={handleRefresh} disabled={!dir}>{t('list.refresh')}</button>
            <span className="dir-path" title={dir}>{dir || t('list.noDirectory')}</span>
            {noticeText && <span className="notice">{noticeText}</span>}
            <div className="search-box">
              <input
                type="text"
                placeholder={t('common.search')}
                value={filterText}
                onChange={e => setFilterText(e.target.value)}
              />
              {filterText && (
                <button className="search-clear" onClick={() => setFilterText('')}>x</button>
              )}
            </div>
          </div>
          <div className="list-scroll">
            <FileList
              files={files}
              sortedFiles={sortedFiles}
              selectedIndex={selectedIndex}
              playingIndex={playingIndex}
              sortKey={sortKey}
              sortDir={sortDir}
              onSortChange={handleSortChange}
              onSelect={handleSelect}
              onPlay={handlePlay}
              onValueChange={handleValueChange}
              onFavoriteChange={handleFavoriteChange}
            />
          </div>
          <div className="action-bar list-footer">
            {!continuousMode && (
              <button onClick={handleRename} disabled={files.length === 0}
                className={renameArmed ? 'danger-armed-btn' : ''}>
                {renameArmed ? t('list.confirmRename') : t('list.renameFiles')}
              </button>
            )}
            {!continuousMode && (
              <button onClick={handleDelete} disabled={selectedIndex < 0 || transcribing}
                className={deleteArmed ? 'danger-armed-btn' : ''}>
                {deleteArmed ? t('list.confirmDelete') : t('common.delete')}
              </button>
            )}
            <span className="toolbar-spacer" />
            {saveMessage && <span className="save-message">{t(`list.${saveMessage}`)}</span>}
            <button onClick={handleSave} disabled={!canSave} className={canSave ? 'primary' : ''}>
              {t('common.save')}
            </button>
          </div>
        </div>
        <div className="right-panel">
          <Player
            ref={playerRef}
            url={audioURL}
            fileName={selectedIndex >= 0 ? files.find(f => f.index === selectedIndex)?.fileName || '' : ''}
            loop={continuousMode}
            loopGap={loopGap}
            onPlayStateChange={handlePlayStateChange}
            onEnded={handleTrackEnded}
          >
            {!continuousMode && (
              <div className="action-bar">
                <button onClick={toggleAutoPlay} disabled={files.length === 0}
                  className={autoPlayMode ? 'active-mode-btn' : ''}>
                  {autoPlayMode ? t('player.autoPlayOn') : t('player.autoPlay')}
                </button>
                <button onClick={enterContinuousMode} disabled={files.length === 0}>
                  {t('player.continuousInput')}
                </button>
              </div>
            )}
          </Player>
          {continuousMode ? (
            <ContinuousInput
              files={files}
              sortedIndexes={sortedIndexes}
              currentIndex={selectedIndex}
              loopGap={loopGap}
              onLoopGapChange={setLoopGap}
              onCommit={handleContinuousCommit}
              onCurrentChange={handleContinuousCurrentChange}
              onExit={exitContinuousMode}
            />
          ) : (
            <TranscribePanel
              fileCount={files.length}
              selectedIndex={selectedIndex}
              onSelectIndex={handleTranscribeSelectIndex}
              onOpenSettings={() => openSettings('transcribe')}
              onRunningChange={setTranscribing}
              onTranscribeComplete={() => {
                FileService.GetFiles().then((result: any) => {
                  if (result) setFiles(result)
                })
              }}
            />
          )}
        </div>
      </div>
      )}

      {/* Movie Import から開くこともあるので、その上に重なるよう最後に置く */}
      {settingsOpen && <SettingsDialog tab={settingsTab} onTabChange={setSettingsTab} onClose={() => setSettingsOpen(false)} />}
      {unsavedConfirm && (
        <UnsavedConfirmDialog
          action={unsavedConfirm.action}
          onConfirm={handleUnsavedConfirm}
          onClose={() => setUnsavedConfirm(null)}
        />
      )}
    </div>
  )
}

export default App
