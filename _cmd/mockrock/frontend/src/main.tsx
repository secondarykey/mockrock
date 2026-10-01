import React from 'react'
import ReactDOM from 'react-dom/client'
import '@wailsio/runtime'
import * as UIService from '@bindings/uiservice.js'
import App from './App'
import { VolumeProvider } from './volume'
import { installImeFocusFix } from './imeFocus'
import { initI18n } from './i18n'
import { applyTheme } from './theme'

installImeFocusFix()

// 表示言語と配色が決まってから描画する（英語・暗い方で一瞬出てから切り替わらないように）
UIService.GetTheme().then(applyTheme, () => applyTheme(''))
UIService.GetLanguage()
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
