// SPDX-License-Identifier: AGPL-3.0-or-later
import i18next from 'i18next'

// Every word the app shows lives in src/locales/<language>/<area>.json.
const files = import.meta.glob<Record<string, string>>('../locales/*/*.json', { eager: true, import: 'default' })
const resources: Record<string, Record<string, Record<string, string>>> = {}
for (const [path, words] of Object.entries(files)) {
  const [, language = '', area = ''] = /([^/]+)\/([^/]+)\.json$/.exec(path) ?? []
  ;(resources[language] ??= {})[area] = words
}

const language =
  navigator.languages.map((l) => l.split('-')[0] ?? '').find((l) => l in resources) ?? 'en'
// Dates and numbers follow the device's region when the language matches.
export const locale = navigator.languages.find((l) => l.startsWith(language)) ?? language

void i18next.init({
  resources,
  lng: language,
  fallbackLng: 'en',
  ns: Object.keys(resources.en ?? {}),
  initAsync: false,
  interpolation: { escapeValue: false }, // React escapes already
})
document.documentElement.lang = language

/** The words for a key such as "nav:today", with values filled in. */
export const t = (key: string, values?: Record<string, unknown>): string => i18next.t(key, values ?? {})
export const known = (key: string): boolean => i18next.exists(key)
