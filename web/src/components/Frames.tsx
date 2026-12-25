// SPDX-License-Identifier: AGPL-3.0-or-later
import { useCallback, useEffect, useRef, useState, type PointerEvent } from 'react'
import { api, type ClipDetail } from '../lib/api'
import { number, seconds } from '../lib/format'
import { t } from '../lib/i18n'
import { Problem, useAction } from './ui'

const WINDOW = 400 // the server cuts out at most this many pictures at once
export const frameURL = (id: number, n: number) => `/api/videos/${id}/frames/${n}`
export type Window = { first: number; last: number }

/** Rough search: slide to the moment, then ask for its exact frames. */
export function Finder({ clip, label, onCut }: { clip: ClipDetail; label: string; onCut: (w: Window, middle: number) => void }) {
  const n = clip.times.length
  const [at, setAt] = useState(Math.floor(n / 2))
  const [still, setStill] = useState<number>() // for browsers that cannot play the clip
  const [broken, setBroken] = useState(false)
  const video = useRef<HTMLVideoElement>(null)
  const { busy, error, run } = useAction()

  const move = (i: number) => {
    setAt(i)
    if (video.current) video.current.currentTime = (clip.times[i] ?? 0) + 0.0005
  }
  const picture = (i: number) =>
    run(async () => {
      await api(`videos/${clip.id}/frames`, { first: i, last: i })
      setStill(i)
    })
  const cut = () => {
    const first = Math.max(0, Math.min(at - WINDOW / 2, n - WINDOW))
    const last = Math.min(n - 1, first + WINDOW - 1)
    return run(async () => {
      await api(`videos/${clip.id}/frames`, { first, last })
      onCut({ first, last }, at)
    })
  }
  return (
    <div className="stack">
      <div className="frame wide">
        {!broken ? (
          <video
            ref={video}
            src={`/api/videos/${clip.id}/file`}
            muted
            playsInline
            preload="auto"
            aria-label={clip.name}
            onLoadedMetadata={() => move(at)}
            onError={() => {
              setBroken(true)
              void picture(at)
            }}
          />
        ) : (
          still !== undefined && <img src={frameURL(clip.id, still)} alt={t('viewer:frameAlt', { n: still + 1 })} />
        )}
      </div>
      {broken && <p className="soft">{t('viewer:noPlay')}</p>}
      <label className="wide">
        {label}
        <input
          type="range"
          min={0}
          max={n - 1}
          value={at}
          aria-valuetext={seconds(clip.times[at] ?? 0)}
          onChange={(e) => move(Number(e.target.value))}
          onPointerUp={() => broken && void picture(at)}
          onKeyUp={() => broken && void picture(at)}
        />
      </label>
      <p className="soft">{t('viewer:position', { at: seconds(clip.times[at] ?? 0), of: seconds(clip.times[n - 1] ?? 0) })}</p>
      <Problem error={error} />
      <button className="btn" disabled={busy} onClick={() => void cut()}>
        {busy ? t('viewer:cutting') : t('viewer:cut')}
      </button>
    </div>
  )
}

const typing = (e: KeyboardEvent) => e.target instanceof HTMLElement && /^(INPUT|SELECT|TEXTAREA)$/.test(e.target.tagName)

/** Exact search: one real frame at a time, with zoom. */
export function Viewer({ clip, window: w, frame, setFrame }: { clip: ClipDetail; window: Window; frame: number; setFrame: (n: number) => void }) {
  const [zoom, setZoom] = useState(1)
  const [pan, setPan] = useState({ x: 50, y: 70 }) // feet are usually low in the picture
  const [playing, setPlaying] = useState(false)
  const [missing, setMissing] = useState(false)
  const drag = useRef<{ x: number; y: number; from: { x: number; y: number } }>(undefined)

  const to = useCallback(
    (n: number) => {
      setMissing(false)
      setFrame(Math.max(w.first, Math.min(w.last, n)))
    },
    [setFrame, w.first, w.last],
  )
  const step = useCallback(
    (by: number) => {
      setPlaying(false)
      to(frame + by)
    },
    [frame, to],
  )
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') || typing(e) || document.querySelector('dialog[open]')) return
      e.preventDefault()
      step((e.key === 'ArrowLeft' ? -1 : 1) * (e.shiftKey ? 10 : 1))
    }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [step])
  // The neighbours load early, so stepping feels instant.
  useEffect(() => {
    for (const d of [1, -1, 2, -2, 3, 4, 5, 10, -10]) {
      const n = frame + d
      if (n >= w.first && n <= w.last) new Image().src = frameURL(clip.id, n)
    }
  }, [clip.id, frame, w.first, w.last])
  useEffect(() => {
    if (!playing) return
    const timer = setTimeout(() => (frame < w.last ? to(frame + 1) : setPlaying(false)), 90)
    return () => clearTimeout(timer)
  }, [playing, frame, w.last, to])

  const clamp = (v: number) => Math.max(0, Math.min(100, v))
  const move = (e: PointerEvent<HTMLDivElement>) => {
    const d = drag.current
    if (!d) return
    const box = e.currentTarget.getBoundingClientRect()
    const k = 100 / (zoom - 1)
    setPan({ x: clamp(d.from.x - ((e.clientX - d.x) / box.width) * k), y: clamp(d.from.y - ((e.clientY - d.y) / box.height) * k) })
  }
  return (
    <div className="stack">
      <div
        className={zoom > 1 ? 'frame wide zoomed' : 'frame wide'}
        style={{ touchAction: zoom > 1 ? 'none' : 'pan-y' }}
        onPointerDown={(e) => {
          if (zoom === 1) return
          e.currentTarget.setPointerCapture(e.pointerId)
          drag.current = { x: e.clientX, y: e.clientY, from: pan }
        }}
        onPointerMove={move}
        onPointerUp={() => (drag.current = undefined)}
        onPointerCancel={() => (drag.current = undefined)}
      >
        <img
          src={frameURL(clip.id, frame)}
          alt={t('viewer:frameAlt', { n: frame + 1 })}
          draggable={false}
          onError={() => setMissing(true)}
          style={{ transform: `scale(${zoom})`, transformOrigin: `${pan.x}% ${pan.y}%` }}
        />
      </div>
      {missing && <Problem error="frame_missing" />}
      <div className="steps" role="group" aria-label={t('viewer:steps')}>
        {[-10, -1, 1, 10].map((by) => (
          <button key={by} aria-label={by < 0 ? t('viewer:back', { count: -by }) : t('viewer:forward', { count: by })} onClick={() => step(by)}>
            {by > 0 ? `+${by}` : `−${-by}`}
          </button>
        ))}
      </div>
      <input
        type="range"
        min={w.first}
        max={w.last}
        value={frame}
        aria-label={t('viewer:slider')}
        onChange={(e) => {
          setPlaying(false)
          to(Number(e.target.value))
        }}
      />
      <div className="row wide">
        <span className="soft">{t('viewer:frame', { n: number(frame + 1), at: seconds(clip.times[frame] ?? 0, 3) })}</span>
        <span className="chips push">
          <button onClick={() => setPlaying(!playing)}>{playing ? t('viewer:pause') : t('viewer:play')}</button>
          <button onClick={() => setZoom(zoom === 1 ? 2 : zoom === 2 ? 4 : 1)}>{t('viewer:zoom', { n: zoom })}</button>
        </span>
      </div>
      {zoom > 1 && <p className="soft">{t('viewer:panHint')}</p>}
    </div>
  )
}
