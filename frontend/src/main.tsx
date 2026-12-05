import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
// Self-hosted (no font CDN): latin subset, the weights the design uses.
import '@fontsource/metropolis/latin-400.css'
import '@fontsource/metropolis/latin-500.css'
import '@fontsource/metropolis/latin-600.css'
import '@fontsource/metropolis/latin-700.css'
import '@fontsource/metropolis/latin-800.css'
import './index.css'
import App from './App.tsx'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
