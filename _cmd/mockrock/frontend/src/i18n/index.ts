import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import jaJSON from './locales/ja.json'

// 言語ファイルは Go 側と共有する（"go" セクションは Go 専用）。
// 英語を基準にし、他の言語でキーが欠けていれば型エラーにする
const ja: typeof en = jaJSON

export const resources = {
  en: { translation: en },
  ja: { translation: ja },
} as const

export type Language = keyof typeof resources

export const languages = Object.keys(resources) as Language[]

// 言語は Go 側（LanguageService）が決める。設定が無ければシステムの言語
export function initI18n(lng: string) {
  i18n.on('languageChanged', l => { document.documentElement.lang = l })
  return i18n.use(initReactI18next).init({
    resources,
    lng,
    fallbackLng: 'en',
    interpolation: { escapeValue: false },
  })
}

export default i18n
