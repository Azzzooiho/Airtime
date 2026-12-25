// SPDX-License-Identifier: AGPL-3.0-or-later
import '@fontsource/barlow-condensed/latin-800.css'
import '@fontsource/barlow/latin-500.css'
import '@fontsource/barlow/latin-600.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './index.css'
import { setUpApp } from './lib/install'
import { colourBar } from './lib/theme'

colourBar()
setUpApp()
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
