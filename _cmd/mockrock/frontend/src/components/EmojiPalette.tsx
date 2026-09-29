import { useState, useEffect, useRef, RefObject } from 'react'

// Irodori-TTS が Text の中で解釈する絵文字（モデルの EMOJI_ANNOTATIONS.md に意味が載っているもの）。
// 同じ絵文字を重ねると効果が強まる。duration.py の ALLOWED_ANNOTATION_EMOJIS には
// 他にもあるが、意味が書かれていないものは載せない
const EMOJIS: [string, string][] = [
  ['👂', 'Whisper, close to the ear'],
  ['😮‍💨', 'Sigh, breath, sleeping breath'],
  ['⏸️', 'Pause, silence'],
  ['🤭', 'Giggle, suppressed laugh'],
  ['🥵', 'Panting, moaning, groaning'],
  ['📢', 'Echo, reverb'],
  ['😏', 'Teasing, coaxing'],
  ['🥺', 'Trembling voice, unsure'],
  ['🌬️', 'Out of breath, heavy breathing'],
  ['😮', 'Gasp'],
  ['👅', 'Licking, chewing, wet sounds'],
  ['💋', 'Lip noise'],
  ['🫶', 'Tenderly'],
  ['😭', 'Sobbing, crying, sorrow'],
  ['😱', 'Scream, shout'],
  ['😪', 'Sleepy, languid'],
  ['😴', 'Sleep talking, snoring'],
  ['⏩', 'Fast, rushed'],
  ['📞', 'Over the phone or a speaker'],
  ['🐢', 'Slowly'],
  ['🥤', 'Swallowing'],
  ['🤧', 'Cough, sniff, sneeze, clearing the throat'],
  ['😒', 'Tutting'],
  ['😰', 'Flustered, nervous, stammering'],
  ['😆', 'Delighted'],
  ['💥', 'Forcefully, carried away'],
  ['😠', 'Angry, discontented, sulky'],
  ['😲', 'Surprised, amazed'],
  ['🥱', 'Yawn'],
  ['😖', 'In pain'],
  ['😟', 'Worried'],
  ['🫣', 'Embarrassed, shy'],
  ['🙄', 'Exasperated'],
  ['😊', 'Cheerful, happy'],
  ['😎', 'Proud, confident'],
  ['👌', 'Backchannel, nodding sounds'],
  ['🙏', 'Pleading'],
  ['🥴', 'Drunk'],
  ['🎵', 'Humming'],
  ['🤐', 'Muffled'],
  ['😌', 'Relieved, satisfied'],
  ['🤔', 'Questioning'],
  ['💪', 'Powerfully'],
  ['👃', 'Sniffing'],
  ['📖', 'Narration, monologue'],
]

interface Props {
  target: RefObject<HTMLTextAreaElement | null>
  value: string
  onChange: (value: string) => void
}

// 押した絵文字を target のカーソル位置に入れる。続けて入れられるよう、外を押すまで開いたまま
export default function EmojiPalette({ target, value, onChange }: Props) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    window.addEventListener('mousedown', onDown)
    return () => window.removeEventListener('mousedown', onDown)
  }, [open])

  const insert = (emoji: string) => {
    const ta = target.current
    // フォーカスが外れても textarea は選択範囲を覚えている
    const start = ta?.selectionStart ?? value.length
    const end = ta?.selectionEnd ?? value.length
    onChange(value.slice(0, start) + emoji + value.slice(end))
    const caret = start + emoji.length
    requestAnimationFrame(() => {
      ta?.focus({ preventScroll: true })
      ta?.setSelectionRange(caret, caret)
    })
  }

  return (
    <div className="emoji-palette" ref={rootRef}>
      {/* mousedown を止めて、textarea のフォーカスとカーソル位置を保つ */}
      <button className={`emoji-palette-toggle${open ? ' active' : ''}`} title="Emoji"
        onMouseDown={e => e.preventDefault()} onClick={() => setOpen(o => !o)}>😊</button>
      {open && (
        <div className="emoji-palette-grid">
          {EMOJIS.map(([emoji, desc]) => (
            <button key={emoji} className="emoji-palette-item" title={desc}
              onMouseDown={e => e.preventDefault()} onClick={() => insert(emoji)}>{emoji}</button>
          ))}
        </div>
      )}
    </div>
  )
}
