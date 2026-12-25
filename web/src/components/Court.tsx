// SPDX-License-Identifier: AGPL-3.0-or-later
import type { ReactNode } from 'react'
import { number } from '../lib/format'
import { t } from '../lib/i18n'

// The signature drawing: a jump at true scale. Everything is in centimetres;
// y points up and Y() flips it for SVG.
const TOP = 335
const DOOR = 203
const NET = 243
const RIM = 305
const DRAWN_REACH = 225 // standing reach of the figure as drawn
const Y = (y: number) => TOP - y

type Point = [number, number]
const pose = (p: Record<string, Point>) => p as Record<'h' | 's' | 'e1' | 'w1' | 'e2' | 'w2' | 'p' | 'k1' | 'a1' | 't1' | 'k2' | 'a2' | 't2', Point>
// Joints: head, shoulder, elbows, hands, hip, knees, ankles, toes. 1 is the near side.
const AIR = pose({ h: [4, 162], s: [-1, 143], e1: [9, 184], w1: [15, 217], e2: [-22, 124], w2: [-12, 98], p: [-5, 93], k1: [12, 56], a1: [0, 18], t1: [9, 2], k2: [-13, 54], a2: [-38, 30], t2: [-49, 22] })
const READY = pose({ h: [14, 118], s: [4, 99], e1: [-20, 84], w1: [-42, 96], e2: [-16, 80], w2: [-36, 88], p: [-20, 56], k1: [10, 42], a1: [-6, 8], t1: [14, 2], k2: [4, 41], a2: [-12, 8], t2: [8, 2] })

function limb([x, y]: Point, [u, v]: Point, r: number, s: number): string {
  const d = Math.hypot(u - x, v - y) || 1
  const n = -(v - y) / d
  const m = (u - x) / d
  const at = (a: number, b: number) => `${a.toFixed(1)} ${Y(b).toFixed(1)}`
  return `M${at(x + n * r, y + m * r)}L${at(u + n * s, v + m * s)}A${s} ${s} 0 0 1 ${at(u - n * s, v - m * s)}L${at(x - n * r, y - m * r)}A${r} ${r} 0 0 1 ${at(x + n * r, y + m * r)}Z`
}
const between = (a: Point, b: Point, k: number): Point => [a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k]

function Jumper({ p }: { p: typeof AIR }) {
  const leg = (k: Point, a: Point, toe: Point, near: boolean) => (
    <>
      <path d={limb(p.p, k, 9, 6.5) + limb(k, a, 6.5, 3.8)} fill={near ? 'var(--skin)' : 'var(--skin2)'} />
      <path d={limb(p.p, between(p.p, k, 0.72), 10.5, 9.5)} fill={near ? 'var(--short)' : 'var(--short2)'} />
      <path d={limb(a, toe, 4.6, 3)} fill="#fff" />
    </>
  )
  const arm = (e: Point, w: Point, near: boolean) => (
    <>
      <path d={limb(p.s, e, 5.4, 4) + limb(e, w, 4, 3) + limb(w, between(e, w, 1.16), 3.4, 2.2)} fill={near ? 'var(--skin)' : 'var(--skin2)'} />
      <path d={limb(p.s, between(p.s, e, 0.42), 6.6, 6)} fill={near ? '#fff' : '#e6d5dd'} />
    </>
  )
  const [hx, hy] = p.h
  return (
    <>
      {arm(p.e2, p.w2, false)}
      {leg(p.k2, p.a2, p.t2, false)}
      {leg(p.k1, p.a1, p.t1, true)}
      <path d={limb(p.s, p.p, 12.5, 10)} fill="#fff" />
      <path d={limb(between(p.s, p.h, 0.3), p.h, 4.5, 4.5)} fill="var(--skin)" />
      <ellipse cx={hx} cy={Y(hy)} rx="9" ry="11" fill="var(--skin)" />
      <path d={`M${hx - 9.6} ${Y(hy - 3)}c-3-13 6-17 12-15 6 1 8 5 7 9-6-1-10 0-12 4-1 3-4 4-7 2Z`} fill="var(--hair)" />
      {arm(p.e1, p.w1, true)}
    </>
  )
}

let mesh = ''
for (let x = 98; x <= 1500; x += 10) mesh += `M${x} ${Y(NET)}V${Y(NET - 100)}`
for (let y = 0; y <= 100; y += 10) mesh += `M98 ${Y(NET - y)}H1500`

function Label({ x, y, size = 10, children, ...rest }: { x: number; y: number; size?: number; children: ReactNode; textAnchor?: 'end' | 'middle' }) {
  return (
    <text x={x} y={Y(y)} fontSize={size} {...rest}>
      {children}
    </text>
  )
}

const metres = (cm: number) => t('common:metres', { n: number(cm / 100, 2) })

/** height: the jump in cm, 0 when there is none yet. reach: standing reach in cm, 0 when unknown. */
export function Court({ height, reach }: { height: number; reach: number }) {
  const scale = reach ? reach / DRAWN_REACH : 1
  const touch = height && reach ? reach + height : 0
  const gap = RIM - touch
  const touchLabel = touch + 5
  // Labels make room for each other: your own touch matters most.
  const netLabel = touch && Math.abs(touchLabel - (NET + 6)) < 13 ? NET - 14 : NET + 6
  const rimLabel = touch && Math.abs(touchLabel - (RIM + 7)) < 14 ? RIM + 21 : RIM + 7
  const about = touch
    ? t('today:drawingTouch', { touch: metres(touch), door: metres(DOOR), net: metres(NET), rim: metres(RIM) })
    : t('today:drawing', { door: metres(DOOR), net: metres(NET), rim: metres(RIM) })
  return (
    <svg viewBox={`0 0 280 ${TOP + 12}`} width="100%" height="100%" preserveAspectRatio="xMidYMax meet" role="img" aria-label={about}>
      <circle cx="150" cy={Y(0)} r="180" fill="none" stroke="var(--line)" strokeWidth="4" />
      <rect x="-1500" y={Y(0)} width="3300" height="900" fill="var(--two)" />
      <path d={`M-1500 ${Y(0)}H1800`} stroke="var(--line)" strokeWidth="5" />
      <rect x="8" y={Y(DOOR)} width="76" height={DOOR} style={{ fill: 'light-dark(#1c0b2b,#ffd3e0)' }} />
      <circle cx="76" cy={Y(100)} r="3.4" fill="#f2542d" />
      <g style={{ fill: 'light-dark(#fff,#1c0b2b)' }} fontWeight="600">
        <Label x={46} y={150} size={11} textAnchor="middle">
          {t('today:door')}
        </Label>
        <Label x={46} y={137} size={11} textAnchor="middle">
          {metres(DOOR)}
        </Label>
      </g>
      <path d={mesh} stroke="var(--line)" strokeWidth=".7" opacity=".8" />
      <path d={`M98 ${Y(NET - 4)}H1500`} stroke="var(--line)" strokeWidth="8" />
      <path d={`M98 ${Y(0)}V${Y(250)}`} stroke="var(--ink)" strokeWidth="7" />
      <g fill="none">
        <path d={`M262 ${Y(0)}V${Y(300)}h-9`} stroke="var(--ink)" strokeWidth="7" />
        <path d={`M251 ${Y(290)}v-45`} stroke="var(--ink)" strokeWidth="5" />
        <path d={`M206 ${Y(RIM - 2)}l7 40M218 ${Y(RIM - 2)}l2 40M230 ${Y(RIM - 2)}l-2 40M242 ${Y(RIM - 2)}l-7 40M208 ${Y(292)}h32M210 ${Y(280)}h28`} stroke="var(--line)" strokeWidth="1.2" />
        <path d={`M204 ${Y(RIM - 1.5)}H250`} stroke="#fff" strokeWidth="4" strokeLinecap="round" />
        <g stroke="var(--ink)" strokeLinecap="round">
          <path d={`M104 ${Y(0)}V${Y(88)}M136 ${Y(0)}V${Y(43)}`} strokeWidth="4" />
          <path d={`M102 ${Y(43)}h37`} strokeWidth="5" />
          <path d={`M104 ${Y(62)}v-24`} strokeWidth="7" />
        </g>
      </g>
      <g fill="currentColor" fontWeight="600">
        <Label x={106} y={netLabel}>{t('today:net', { h: metres(NET) })}</Label>
        <Label x={198} y={rimLabel} size={11} textAnchor="end">
          {t('today:rim', { h: metres(RIM) })}
        </Label>
        {touch > 0 && <Label x={56} y={touchLabel}>{t('today:touch', { h: metres(touch) })}</Label>}
        {touch > 0 && gap >= 28 && (
          <Label x={174} y={touch + gap / 2 - 3} size={17} textAnchor="end">
            {t('common:cm', { n: number(gap) })}
          </Label>
        )}
      </g>
      {touch > 0 && (
        <g stroke="var(--ink)" strokeWidth="1.6" fill="none">
          <path d={`M56 ${Y(touch)}H196`} strokeDasharray="5 4" />
          {gap >= 28 && <path d={`M181 ${Y(touch + 4)}V${Y(RIM - 3)}m-4 5l4-5l4 5`} />}
        </g>
      )}
      <g className={height ? 'hop' : undefined} style={{ ['--h' as string]: `${height}px` }}>
        <g transform={`translate(166 ${TOP - height}) scale(${scale}) translate(0 ${-TOP})`}>
          <Jumper p={height ? AIR : READY} />
        </g>
      </g>
    </svg>
  )
}
