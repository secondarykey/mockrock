import { useState, useEffect, useCallback, useRef, useMemo } from 'react'
import { Events } from '@wailsio/runtime'
import * as FileService from '@bindings/fileservice.js'
import FileList, { SortKey, SortDir } from './components/FileList'
import Player, { PlayerHandle } from './components/Player'
import TranscribePanel from './components/TranscribePanel'
import ContinuousInput from './components/ContinuousInput'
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
  const [files, setFiles] = useState<FileInfo[]>([])
  const [selectedIndex, setSelectedIndex] = useState<number>(-1)
  const [playingIndex, setPlayingIndex] = useState<number>(-1)
  const [audioURL, setAudioURL] = useState<string>('')
  const [dir, setDir] = useState<string>('')
  const [continuousMode, setContinuousMode] = useState(false)
  const [loopGap, setLoopGap] = useState(2)
  const [sortKey, setSortKey] = useState<SortKey>('no')
  const [sortDir, setSortDir] = useState<SortDir>('asc')
  const playerRef = useRef<PlayerHandle>(null)

  const sortedFiles = useMemo(() => sortFiles(files, sortKey, sortDir), [files, sortKey, sortDir])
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

  const handleSelectDir = async () => {
    try {
      const selected = await FileService.SelectDirectory()
      if (!selected) return
      const result = await FileService.OpenDirectory(selected)
      setFiles(result as any)
      setDir(selected)
      setSelectedIndex(-1)
      setPlayingIndex(-1)
      setAudioURL('')
      FileService.FillDurations().then((updated: any) => {
        if (updated) setFiles(updated)
      })
    } catch (e) {
      console.error(e)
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

  const handleValueChange = useCallback(async (index: number, value: string) => {
    await FileService.UpdateValue(index, value)
    setFiles(prev => prev.map(f => f.index === index ? { ...f, value } : f))
  }, [])

  const handleFavoriteChange = useCallback((index: number, favorite: boolean) => {
    setFiles(prev => prev.map(f => f.index === index ? { ...f, favorite } : f))
  }, [])

  const [saveMessage, setSaveMessage] = useState('')

  const handleSave = async () => {
    try {
      await FileService.Save()
      setSaveMessage('Saved')
      setTimeout(() => setSaveMessage(''), 2000)
    } catch (e) {
      console.error(e)
      setSaveMessage('Save failed')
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

  useEffect(() => {
    Events.On('transcribe-progress', (event: any) => {
      const data = event.data
      if (data.status === 'done') {
        setFiles(prev => prev.map(f =>
          f.index === data.index ? { ...f, value: data.text } : f
        ))
      }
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
        <button onClick={handleSelectDir}>Open Directory</button>
        <span className="dir-path">{dir || 'No directory selected'}</span>
        {saveMessage && <span className="save-message">{saveMessage}</span>}
        {!continuousMode && (
          <button onClick={enterContinuousMode} disabled={files.length === 0}>
            Continuous Input
          </button>
        )}
        <button onClick={handleSave} disabled={files.length === 0}>Save</button>
      </header>

      <div className="main-content">
        <div className="left-panel">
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
        <div className="right-panel">
          <Player
            ref={playerRef}
            url={audioURL}
            fileName={selectedIndex >= 0 ? files.find(f => f.index === selectedIndex)?.fileName || '' : ''}
            loop={continuousMode}
            loopGap={loopGap}
            onPlayStateChange={handlePlayStateChange}
          />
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
              onTranscribeComplete={() => {
                FileService.GetFiles().then((result: any) => {
                  if (result) setFiles(result)
                })
              }}
            />
          )}
        </div>
      </div>
    </div>
  )
}

export default App
