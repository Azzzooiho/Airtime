// SPDX-License-Identifier: AGPL-3.0-or-later
export type Theme = 'system' | 'light' | 'dark'
const KEY = 'airtime.theme' // also in public/theme.js

export function getTheme(): Theme {
  const v = document.documentElement.dataset.theme
  return v === 'light' || v === 'dark' ? v : 'system'
}

/** Applies a theme on this device and remembers it. */
export function setTheme(theme: Theme) {
  const root = document.documentElement
  if (theme === 'system') delete root.dataset.theme
  else root.dataset.theme = theme
  try {
    if (theme === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, theme)
  } catch {
    // Storage is off: the choice lasts until the page is closed.
  }
  colourBar()
}

/** Colours the phone's status bar like the page. */
export function colourBar() {
  const theme = getTheme()
  document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]').forEach((m) => {
    const dark = theme === 'system' ? m.media.includes('dark') : theme === 'dark'
    m.content = dark ? '#2a0f3d' : '#f2542d'
  })
}
