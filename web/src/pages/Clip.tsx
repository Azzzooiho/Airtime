// SPDX-License-Identifier: AGPL-3.0-or-later
import { useEffect, useRef, useState } from 'react'
import { Finder, frameURL, Viewer, type Window } from '../components/Frames'
import { Delete, Head, Problem, useAction, Waiting } from '../components/ui'
import { api, ApiError, jumpTypes, useData, type ClipDetail, type JumpType, type Result } from '../lib/api'
import { bytes, dayToUnix, errorCm, number, seconds, today } from '../lib/format'
import { t } from '../lib/i18n'
import { go, Link } from '../lib/router'

/** One clip: find the jump, mark two frames, save the height. */
export function ClipPage({ id }: { id: number }) {
  const [poll, setPoll] = useState(true)
  const { data: clip, error } = useData<ClipDetail>(`videos/${id}`, poll ? 1500 : 0)
  const [deleting, setDeleting] = useState(false)
  const waiting = !error && (!clip || clip.status === 'waiting' || clip.status === 'working')
  if (waiting !== poll) setPoll(waiting)
  return (
    <>
      <Head name title={clip?.name ?? t('measure:title')} text={clip?.status === 'ready' ? t('clip:facts', { time: seconds(clip.duration, 1), fps: number(clip.fps), width: clip.width, height: clip.height, size: bytes(clip.bytes) }) : undefined}>
        <Link className="link" to="/measure">
          {t('clip:all')}
        </Link>
      </Head>
      <div className="body">
        {error ? (
          <Problem error={error} />
        ) : !clip ? (
          <Waiting />
        ) : clip.status === 'failed' ? (
          <Problem error={clip.error || 'internal'} />
        ) : clip.status !== 'ready' ? (
          <section role="status">
            <h2>{t('clip:preparing')}</h2>
            <p>{t('clip:preparingText')}</p>
            <progress />
          </section>
        ) : (
          <Marking clip={clip} />
        )}
        {clip && (clip.status === 'ready' || clip.status === 'failed') && (
          <section>
            <div className="row">
              {clip.status === 'ready' && (
                <a className="btn small plain" href={`/api/videos/${id}/file`} download={`${clip.name.replace(/\.\w+$/, '')}.mp4`}>
                  {t('clip:download')}
                </a>
              )}
              {clip.speedKnown && (
                <Link className="btn small plain" to={`/measure/${id}/speed`}>
                  {t('clip:checkAgain')}
                </Link>
              )}
              <button className="btn small plain" onClick={() => setDeleting(true)}>
                {t('clip:delete')}
              </button>
            </div>
          </section>
        )}
      </div>
      {deleting && clip && (
        <Delete
          title={t('clip:deleteTitle')}
          name={clip.name}
          gone={t('clip:deleteGone')}
          stays={t('clip:deleteStays')}
          action={async () => {
            await api(`videos/${id}`, undefined, 'DELETE')
            go('/measure')
          }}
          close={() => setDeleting(false)}
        />
      )}
    </>
  )
}

function Marking({ clip }: { clip: ClipDetail }) {
  const [cut, setCut] = useState<Window>()
  const [frame, setFrame] = useState(0)
  const [takeoff, setTakeoff] = useState<number>()
  const [landing, setLanding] = useState<number>()
  const viewer = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    viewer.current?.scrollIntoView?.({ block: 'start' }) // new browsers return a promise, so no arrow shorthand
  }, [cut])
  const mark = (label: string, value: number | undefined, set: (n: number) => void) => (
    <div className="stack">
      <button className="btn full" onClick={() => set(frame)}>
        {label}
      </button>
      {value === undefined ? (
        <span className="soft">{t('clip:notMarked')}</span>
      ) : (
        <button className="link" onClick={() => setFrame(value)}>
          {t('clip:marked', { n: number(value + 1) })}
        </button>
      )}
    </div>
  )
  return (
    <>
      {!clip.speedKnown && (
        <section className="panel">
          <h2>{t('clip:speedTitle')}</h2>
          <p>{t('clip:speedText')}</p>
          <Link className="btn" to={`/measure/${clip.id}/speed`}>
            {t('clip:speedDo')}
          </Link>
        </section>
      )}
      {!cut ? (
        <section>
          <h2>{t('clip:find')}</h2>
          <div className="wide">
            <Finder
              clip={clip}
              label={t('clip:findLabel')}
              onCut={(w, middle) => {
                setCut(w)
                setFrame(middle)
              }}
            />
          </div>
        </section>
      ) : (
        <>
          <section>
            <h2 ref={viewer}>{t('clip:mark')}</h2>
            <p>{t('clip:markText')}</p>
            <div className="wide">
              <Viewer clip={clip} window={cut} frame={frame} setFrame={setFrame} />
            </div>
            <div className="two">
              {mark(t('clip:takeoff'), takeoff, setTakeoff)}
              {mark(t('clip:landing'), landing, setLanding)}
            </div>
            <button
              className="link"
              onClick={() => {
                setCut(undefined)
                setTakeoff(undefined)
                setLanding(undefined)
              }}
            >
              {t('clip:findAgain')}
            </button>
          </section>
          {(takeoff !== undefined || landing !== undefined) && (
            <section>
              <h2>{t('clip:check')}</h2>
              <p>{t('clip:checkText')}</p>
              <div className="pairs">
                <Pair id={clip.id} frame={takeoff} first={cut.first} title={t('clip:takeoffPair')} before={t('clip:takeoffBefore')} at={t('clip:takeoffAt')} />
                <Pair id={clip.id} frame={landing} first={cut.first} title={t('clip:landingPair')} before={t('clip:landingBefore')} at={t('clip:landingAt')} />
              </div>
            </section>
          )}
          {takeoff !== undefined && landing !== undefined && <Save clip={clip} takeoff={takeoff} landing={landing} />}
        </>
      )}
    </>
  )
}

/** The marked frame beside the one before it: wrong marks show at once. */
function Pair({ id, frame, first, title, before, at }: { id: number; frame?: number; first: number; title: string; before: string; at: string }) {
  if (frame === undefined) return null
  return (
    <div className="pair">
      <h3>{title}</h3>
      {frame > first && (
        <figure>
          <img src={frameURL(id, frame - 1)} alt="" />
          <figcaption>{before}</figcaption>
        </figure>
      )}
      <figure>
        <img src={frameURL(id, frame)} alt="" />
        <figcaption>{at}</figcaption>
      </figure>
    </div>
  )
}

function Save({ clip, takeoff, landing }: { clip: ClipDetail; takeoff: number; landing: number }) {
  const [type, setType] = useState<JumpType>('hips')
  const [bent, setBent] = useState(false)
  const [day, setDay] = useState(today)
  const key = `${takeoff}-${landing}`
  const [answer, setAnswer] = useState<{ key: string; result?: Result; error?: ApiError }>()
  const { busy, error, run } = useAction()
  useEffect(() => {
    let live = true
    api<Result>('jumps/preview', { videoId: clip.id, type: 'hips', takeoff, landing }).then(
      (result) => live && setAnswer({ key, result }),
      (e: ApiError) => live && setAnswer({ key, error: e }),
    )
    return () => {
      live = false
    }
  }, [clip.id, key, takeoff, landing])
  const now = answer?.key === key ? answer : undefined
  const save = () =>
    run(async () => {
      await api('jumps', { videoId: clip.id, type, takeoff, landing, bentKnees: bent, jumpedAt: dayToUnix(day) })
      go(`/progress/${type}`)
    })
  if (now?.error) return <Problem error={now.error} />
  if (!now?.result) return <Waiting />
  const r = now.result
  return (
    <section className="panel">
      <h2>{t('clip:result')}</h2>
      <p className="big" role="status">
        {number(r.heightCm)}
        <small>{t('today:unit', { error: errorCm(r) })}</small>
      </p>
      <p>{t('clip:range', { low: number(r.lowCm, 1), high: number(r.highCm, 1), time: seconds(r.flightSeconds, 3) })}</p>
      <fieldset className="stack">
        <legend className="sr">{t('clip:type')}</legend>
        <h3 aria-hidden="true">{t('clip:type')}</h3>
        <div className="chips">
          {jumpTypes.map((k) => (
            <button key={k} type="button" aria-pressed={type === k} onClick={() => setType(k)}>
              {t(`common:type_${k}`)}
            </button>
          ))}
        </div>
        <p>{t(`clip:about_${type}`)}</p>
      </fieldset>
      <label className="check">
        <input type="checkbox" checked={bent} onChange={(e) => setBent(e.target.checked)} />
        {t('clip:bent')}
        <span className="hint">{t('clip:bentHint')}</span>
      </label>
      <label>
        {t('clip:day')}
        <input type="date" value={day} max={today()} onChange={(e) => setDay(e.target.value)} />
      </label>
      <Problem error={error} />
      <button className="btn full" disabled={busy} onClick={() => void save()}>
        {t('clip:save')}
      </button>
    </section>
  )
}
