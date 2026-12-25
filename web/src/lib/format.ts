// SPDX-License-Identifier: AGPL-3.0-or-later
import type { Result } from './api'
import { locale, t } from './i18n'

export const number = (n: number, digits = 0) =>
  n.toLocaleString(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits })
export const date = (unix: number) =>
  new Date(unix * 1000).toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' })
export const dateTime = (unix: number) =>
  new Date(unix * 1000).toLocaleString(locale, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
export const seconds = (s: number, digits = 2) => t('common:seconds', { n: number(s, digits) })

export function bytes(n: number): string {
  if (n >= 1e9) return t('common:gb', { n: number(n / 1e9, 1) })
  return t('common:mb', { n: number(n / 1e6, n < 1e7 ? 1 : 0) })
}

/** The likely error of a height in whole centimetres, never rounded down to look better. */
export const errorCm = (r: Result) => Math.max(1, Math.ceil(Math.max(r.highCm - r.heightCm, r.heightCm - r.lowCm) - 0.05))

/** Today, as a date field wants it. */
export function today(): string {
  const d = new Date()
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10)
}
/** Noon of a date field's day, so no time zone moves it to another day. Today means now (0). */
export const dayToUnix = (day: string) => (!day || day === today() ? 0 : Math.floor(new Date(`${day}T12:00:00`).getTime() / 1000))

/** Reads "12.34", "12,34", "1:02.34" or "0:01:02.34" from a stopwatch. NaN when it is something else. */
export function stopwatch(text: string): number {
  const parts = text.trim().replace(',', '.').split(':')
  if (parts.length > 3 || !parts.every((p, i) => (i === parts.length - 1 ? /^\d+(\.\d+)?$/ : /^\d+$/).test(p))) return NaN
  return parts.reduce((sum, p) => sum * 60 + Number(p), 0)
}
