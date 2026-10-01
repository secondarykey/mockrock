import React from 'react'
import ReactDOM from 'react-dom/client'
import '@wailsio/runtime'
import * as LanguageService from '@bindings/languageservice.js'
import App from './App'
import { VolumeProvider } from './volume'
import { installImeFocusFix } from './imeFocus'
import { initI18n } from './i18n'

installImeFocusFix()

// 表示言語が決まってから描画する（英語で一瞬出てから切り替わらないように）
LanguageService.GetLanguage()
  .then(info => info.effective, () => 'en')
  .then(initI18n)
  .then(() => {
    ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
      <React.StrictMode>
        <VolumeProvider>
          <App />
        </VolumeProvider>
      </React.StrictMode>,
    )
  })
