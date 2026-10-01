// 配色の切り替え。設定（UIService の theme）が空ならシステムの設定に合わせ、
// <html data-theme="light|dark"> を付ける（色は app.css の変数）
export const themes = ['light', 'dark'] as const

const media = window.matchMedia('(prefers-color-scheme: dark)')
let setting = ''

function apply() {
  const theme = setting || (media.matches ? 'dark' : 'light')
  document.documentElement.dataset.theme = theme
}

media.addEventListener('change', () => { if (!setting) apply() })

export function applyTheme(theme: string) {
  setting = theme
  apply()
}

// canvas など CSS で塗れないところ向けに、今の配色の変数を読む
export function themeColor(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

// 配色が変わったら呼ぶ。戻り値で解除する
export function onThemeChange(fn: () => void): () => void {
  const ob = new MutationObserver(fn)
  ob.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  return () => ob.disconnect()
}
