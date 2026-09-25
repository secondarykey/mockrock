import { Events } from '@wailsio/runtime'

// Windows の WebView2 は、ウィンドウが非アクティブ→再アクティブになったときに
// IME（TSF）のコンテキストを復元しないことがあり、日本語変換が効かなくなる。
// 同じ要素への blur → focus では直らないので、画面外の入力欄へ一度フォーカスを移してから戻す。
// 再アクティブは Go 側が windows:WindowSetFocus を受けて window-focus で通知する。

type TextField = HTMLInputElement | HTMLTextAreaElement

const textInputTypes = new Set(['text', 'search', 'url', 'tel', 'password', 'email'])

function isTextField(el: Element | null): el is TextField {
  if (el instanceof HTMLTextAreaElement) return true
  return el instanceof HTMLInputElement && textInputTypes.has(el.type)
}

export function installImeFocusFix() {
  // 中継用の入力欄（画面外・Tab 順から除外）
  const relay = document.createElement('input')
  relay.type = 'text'
  relay.tabIndex = -1
  relay.setAttribute('aria-hidden', 'true')
  relay.style.cssText = 'position:fixed;left:-9999px;top:0;width:1px;height:1px;opacity:0;'
  document.body.appendChild(relay)

  let composing = false
  document.addEventListener('compositionstart', () => { composing = true }, true)
  document.addEventListener('compositionend', () => { composing = false }, true)

  // 非アクティブになる直前に入力中だった欄（再アクティブ時に activeElement が body に戻る場合の復帰先）
  let lastField: TextField | null = null
  window.addEventListener('blur', () => {
    const active = document.activeElement
    lastField = isTextField(active) && active !== relay ? active : null
  })

  Events.On('window-focus', () => {
    // 変換中に動かすと入力中の文字列が壊れる
    if (composing) return

    const active = document.activeElement
    let target: TextField
    if (isTextField(active) && active !== relay) {
      target = active
    } else if ((!active || active === document.body || active === relay)
      && lastField && lastField.isConnected && !lastField.disabled) {
      target = lastField
    } else {
      // ボタン等にフォーカスがあるときは奪わない
      return
    }

    const start = target.selectionStart
    const end = target.selectionEnd
    const dir = target.selectionDirection ?? undefined
    relay.focus({ preventScroll: true })
    requestAnimationFrame(() => {
      // 戻す前にクリック等でフォーカスが移っていればそちらを優先する（別の欄をクリックして戻った場合）
      if (document.activeElement !== relay) return
      target.focus({ preventScroll: true })
      if (start !== null && end !== null) target.setSelectionRange(start, end, dir)
    })
  })
}
