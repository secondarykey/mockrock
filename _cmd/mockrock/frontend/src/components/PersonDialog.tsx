import { useState, useEffect } from 'react'
import * as VoiceService from '@bindings/voiceservice.js'
import * as FileService from '@bindings/fileservice.js'
import Modal from './Modal'
import RefPicker from './RefPicker'
import { Person, emptyPerson, toPayload, baseName, errorText } from './voice'

interface Props {
  persons: Person[]
  initialId: string
  // 保存・削除のあと一覧を読み直させる。saved は保存した人物
  onChanged: (saved?: Person) => Promise<void>
  onClose: () => void
}

// 人物の作成・編集・削除
export default function PersonDialog({ persons, initialId, onChanged, onClose }: Props) {
  const [draft, setDraft] = useState<Person>(() => {
    const p = persons.find(x => x.id === initialId)
    return p ? { ...p, refWavs: p.refWavs ?? [] } : emptyPerson()
  })
  const [dirty, setDirty] = useState(false)
  const [deleteArmed, setDeleteArmed] = useState(false)
  const [error, setError] = useState('')
  const [listDir, setListDir] = useState('')
  const [pickerOpen, setPickerOpen] = useState(false)

  useEffect(() => {
    FileService.GetDir().then(d => setListDir(d as string))
  }, [])

  const confirmDiscard = () => !dirty || window.confirm('Discard unsaved changes?')

  const load = (p: Person) => {
    setDraft({ ...p, refWavs: p.refWavs ?? [] })
    setDirty(false)
    setDeleteArmed(false)
    setError('')
  }

  const handleSelect = (p: Person) => {
    if (p.id === draft.id || !confirmDiscard()) return
    load(p)
  }

  const handleNew = () => {
    if (!confirmDiscard()) return
    load(emptyPerson())
  }

  const handleClose = () => {
    if (confirmDiscard()) onClose()
  }

  const update = (patch: Partial<Person>) => {
    setDraft(d => ({ ...d, ...patch }))
    setDirty(true)
  }

  const handleSave = async () => {
    try {
      const saved = (await VoiceService.SavePerson(toPayload(draft) as any)) as Person
      await onChanged(saved)
      load(saved)
    } catch (e) {
      setError(errorText(e))
    }
  }

  const handleDelete = async () => {
    if (!draft.id) return
    if (!deleteArmed) {
      setDeleteArmed(true)
      setTimeout(() => setDeleteArmed(false), 4000)
      return
    }
    try {
      await VoiceService.DeletePerson(draft.id)
      await onChanged()
      const rest = persons.filter(p => p.id !== draft.id)
      load(rest.length > 0 ? rest[0] : emptyPerson())
    } catch (e) {
      setError(errorText(e))
    }
  }

  const addRefs = (paths: string[]) => {
    const added = paths
      .filter(p => !draft.refWavs.some(r => r.path === p))
      .map(p => ({ path: p, hash: '', size: 0 }))
    if (added.length > 0) update({ refWavs: [...draft.refWavs, ...added] })
  }

  const handleImportRef = async () => {
    try {
      const paths = (await VoiceService.SelectRefWavs()) as string[] | null
      if (paths) addRefs(paths)
    } catch (e) {
      console.error(e)
    }
  }

  return (
    <Modal
      className="person-dialog"
      title="Persons"
      onClose={handleClose}
      footer={<>
        {draft.id && (
          <button onClick={handleDelete} className={deleteArmed ? 'danger-armed-btn' : ''}>
            {deleteArmed ? 'Confirm Delete?' : 'Delete'}
          </button>
        )}
        <span className="modal-footer-spacer">{error && <span className="server-error">{error}</span>}</span>
        <button onClick={handleClose}>Close</button>
        <button className="primary" onClick={handleSave}
          disabled={!draft.name.trim() || (!!draft.id && !dirty)}>
          {draft.id ? 'Save' : 'Create'}
        </button>
      </>}
    >
      {pickerOpen && (
        <RefPicker onSelect={paths => { setPickerOpen(false); addRefs(paths) }}
          onClose={() => setPickerOpen(false)} />
      )}
      <div className="person-dialog-body">
        <div className="voice-person-list">
          <div className="voice-section-header">
            <button onClick={handleNew} className={draft.id ? '' : 'active'}>New</button>
          </div>
          <ul>
            {persons.map(p => (
              <li key={p.id}
                className={p.id === draft.id ? 'selected' : ''}
                onClick={() => handleSelect(p)}>
                <span className="voice-person-name">{p.name}</span>
                <span className="voice-person-caption">{p.caption}</span>
              </li>
            ))}
          </ul>
        </div>

        <div className="voice-person-editor">
          {draft.id && <div className="voice-person-id" title="UUID v7">{draft.id}</div>}

          <div className="form-row">
            <label>Name:</label>
            <input value={draft.name} onChange={e => update({ name: e.target.value })} autoFocus />
          </div>

          <div className="form-row">
            <label>Voice caption:</label>
            <textarea rows={4} value={draft.caption} onChange={e => update({ caption: e.target.value })} />
          </div>

          <div className="form-row">
            <label>Seed:</label>
            <input value={draft.seed} onChange={e => update({ seed: e.target.value })} placeholder="random" />
          </div>

          <div className="form-row">
            <label>Reference audio:</label>
            <ul className="voice-ref-list">
              {draft.refWavs.map((r, i) => (
                <li key={r.path} title={r.path}>
                  <span>{baseName(r.path)}</span>
                  <button onClick={() => update({ refWavs: draft.refWavs.filter((_, j) => j !== i) })}>x</button>
                </li>
              ))}
            </ul>
            <div className="voice-ref-actions">
              <button className="voice-small-btn" onClick={() => setPickerOpen(true)} disabled={!listDir}>Select...</button>
              <button className="voice-small-btn" onClick={handleImportRef}>Import...</button>
            </div>
          </div>
        </div>
      </div>
    </Modal>
  )
}
