import 'i18next'
import en from './locales/en.json'

// t() のキーを英語の言語ファイルで型付けする（存在しないキーは型エラー）
declare module 'i18next' {
  interface CustomTypeOptions {
    resources: { translation: typeof en }
  }
}
