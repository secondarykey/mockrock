import React from 'react'
import ReactDOM from 'react-dom/client'
import '@wailsio/runtime'
import App from './App'
import { VolumeProvider } from './volume'

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <VolumeProvider>
      <App />
    </VolumeProvider>
  </React.StrictMode>,
)
