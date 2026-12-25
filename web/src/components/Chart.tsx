// SPDX-License-Identifier: AGPL-3.0-or-later
import { useEffect, useRef, useState, type PointerEvent } from 'react'
import type { Result } from '../lib/api'
import { date, errorCm, number } from '../lib/format'
import { t } from '../lib/i18n'

export type Dot = Result & { id: number; at: number; hollow?: boolean }

const H = 280
const M = { l: 44, r: 16, t: 14, b: 30 }

/** Heights over time. Every dot carries a line for its possible error. */
export function Chart({ dots, label }: { dots: Dot[]; label: string }) {
  const box = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(600)
  const [on, setOn] = useState<number>()
  useEffect(() => {
    if (!box.current || typeof ResizeObserver === 'undefined') return
    const o = new ResizeObserver(([e]) => e && setW(e.contentRect.width))
    o.observe(box.current)
    return () => o.disconnect()
  }, [])

  // Not from zero: dots, unlike bars, do not need it, and small changes stay readable.
  const lo = Math.floor(Math.min(...dots.map((d) => d.lowCm)) / 5) * 5
  const hi = Math.max(lo + 10, Math.ceil(Math.max(...dots.map((d) => d.highCm)) / 5) * 5)
  const t0 = Math.min(...dots.map((d) => d.at))
  const t1 = Math.max(...dots.map((d) => d.at))
  const x = (at: number) => (t1 === t0 ? (M.l + w - M.r) / 2 : M.l + 10 + ((at - t0) / (t1 - t0)) * (w - M.l - M.r - 20))
  const y = (cm: number) => M.t + ((hi - cm) / (hi - lo)) * (H - M.t - M.b)
  const step = hi - lo > 40 ? 20 : hi - lo > 15 ? 10 : 5
  const ticks: number[] = []
  for (let v = Math.ceil(lo / step) * step; v <= hi; v += step) ticks.push(v)

  // The line follows the best jump of each day; the other tries are only dots.
  const days = new Map<string, Dot>()
  for (const d of dots) {
    if (d.hollow) continue
    const k = new Date(d.at * 1000).toDateString()
    if (d.heightCm > (days.get(k)?.heightCm ?? 0)) days.set(k, d)
  }
  const line = [...days.values()].map((d, i) => `${i ? 'L' : 'M'}${x(d.at)} ${y(d.heightCm)}`).join('')
  const near = (e: PointerEvent<SVGSVGElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    const far = (d: Dot) => Math.hypot(x(d.at) - (e.clientX - r.left), (y(d.heightCm) - (e.clientY - r.top)) / 2)
    setOn(dots.reduce((a, b) => (far(b) < far(a) ? b : a)).id)
  }
  const shown = dots.find((d) => d.id === on)
  return (
    <div className="chart wide" ref={box}>
      <svg width={w} height={H} role="img" aria-label={label} onPointerMove={near} onPointerDown={near} onPointerLeave={() => setOn(undefined)}>
        {ticks.map((v) => (
          <g key={v}>
            <path d={`M${M.l} ${y(v)}H${w - M.r}`} stroke="var(--rule)" />
            <text x={M.l - 8} y={y(v) + 5} textAnchor="end">
              {number(v)}
            </text>
          </g>
        ))}
        <text x={M.l} y={H - 6}>
          {date(t0)}
        </text>
        {t1 - t0 > 86400 && (
          <text x={w - M.r} y={H - 6} textAnchor="end">
            {date(t1)}
          </text>
        )}
        <path d={line} fill="none" stroke="var(--mark)" strokeWidth="2" />
        {dots.map((d) => (
          <g key={d.id} stroke="var(--mark)" strokeWidth="2">
            <path d={`M${x(d.at)} ${y(d.highCm)}V${y(d.lowCm)}m-5 0h10M${x(d.at) - 5} ${y(d.highCm)}h10`} fill="none" />
            <circle cx={x(d.at)} cy={y(d.heightCm)} r={d.id === on ? 8 : 6} fill={d.hollow ? 'var(--paper)' : 'var(--mark)'} style={d.hollow ? undefined : { stroke: 'var(--paper)' }} />
          </g>
        ))}
      </svg>
      {shown && (
        <div className="tip" style={{ left: Math.max(90, Math.min(w - 90, x(shown.at))), top: y(shown.highCm) - 10 }}>
          <b>{t('progress:value', { cm: number(shown.heightCm), error: errorCm(shown) })}</b>
          <br />
          {date(shown.at)}
        </div>
      )}
    </div>
  )
}
