// SPDX-License-Identifier: AGPL-3.0-or-later
import { useSyncExternalStore } from 'react'

// Browsers offer "install as an app" once; the offer is kept for the button.
type Offer = Event & { prompt: () => Promise<unknown> }
let offer: Offer | undefined
const listeners = new Set<() => void>()
const set = (o?: Offer) => {
  offer = o
  listeners.forEach((f) => f())
}

export function setUpApp() {
  addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    set(e as Offer)
  })
  addEventListener('appinstalled', () => set())
  if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {}) // needs HTTPS
}
export const useInstall = () =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f)
      return () => listeners.delete(f)
    },
    () => offer,
  )
export const canInstall = () => !!offer
export const installed = () => !!window.matchMedia?.('(display-mode: standalone)').matches
export async function install() {
  await offer?.prompt()
  set()
}
