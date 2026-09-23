import { useEffect, useRef, ReactNode } from 'react'

// 開いている順に積み、Esc は一番上のダイアログだけが受け取る
const stack: number[] = []
let nextId = 1

interface Props {
  title: ReactNode
  className?: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}

export default function Modal({ title, className, onClose, children, footer }: Props) {
  const idRef = useRef(0)
  const closeRef = useRef(onClose)
  closeRef.current = onClose

  useEffect(() => {
    const id = nextId++
    idRef.current = id
    stack.push(id)
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && stack[stack.length - 1] === id) {
        e.stopPropagation()
        closeRef.current()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('keydown', onKey)
      const i = stack.indexOf(id)
      if (i >= 0) stack.splice(i, 1)
    }
  }, [])

  return (
    <div className="modal-overlay" onMouseDown={e => { if (e.target === e.currentTarget) onClose() }}>
      <div className={`modal ${className ?? ''}`}>
        <div className="modal-header">
          <h3>{title}</h3>
          <button className="modal-close" onClick={onClose}>×</button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-footer">{footer}</div>}
      </div>
    </div>
  )
}
