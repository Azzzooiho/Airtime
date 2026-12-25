// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from 'react'
import { Finder, Viewer, type Window } from '../components/Frames'
import { Head, Problem, useAction, Waiting } from '../components/ui'
import { api, useData, type ClipDetail } from '../lib/api'
import { number, stopwatch } from '../lib/format'
import { t } from '../lib/i18n'
import { Link } from '../lib/router'

type Reading = { frame: number; watch: string }

/** The stopwatch check: two readings tell how fast the clip really is. */
export function Speed({ id }: { id: number }) {
  const { data: clip, error } = useData<ClipDetail>(`videos/${id}`)
  const [one, setOne] = useState<Reading>()
  const [two, setTwo] = useState<Reading>()
  const [factor, setFactor] = useState<number>()
  const { busy, error: failed, run } = useAction()
  const send = () =>
    one && two &&
    run(async () => {
      const [a, b] = one.frame < two.frame ? [one, two] : [two, one]
      const r = await api<{ factor: number }>(`videos/${id}/speed`, { frame1: a.frame, frame2: b.frame, watch1: stopwatch(a.watch), watch2: stopwatch(b.watch) })
      setFactor(r.factor)
    })
  return (
    <>
      <Head title={t('speed:title')} text={t('speed:intro')}>
        <Link className="link" to={`/measure/${id}`}>
          {t('speed:back')}
        </Link>
      </Head>
      <div className="body">
        {error && <Problem error={error} />}
        {!clip && !error && <Waiting />}
        {clip && clip.status !== 'ready' && <Problem error="video_not_ready" />}
        {factor !== undefined ? (
          <section className="panel">
            <h2>{factor > 0.99 ? t('speed:real') : t('speed:slow', { n: number(1 / factor) })}</h2>
            <p>{t('speed:known')}</p>
            <div className="row">
              <Link className="btn" to={`/measure/${id}`}>
                {t('speed:markHere')}
              </Link>
              <Link className="btn plain" to="/measure">
                {t('speed:other')}
              </Link>
            </div>
          </section>
        ) : (
          clip?.status === 'ready' && (
            <>
              <section>
                <details>
                  <summary>{t('speed:howTitle')}</summary>
                  <p>{t('speed:how')}</p>
                </details>
              </section>
              <Read key="one" clip={clip} title={t('speed:first')} text={t('speed:firstText')} value={one} set={setOne} />
              {one && <Read key="two" clip={clip} title={t('speed:second')} text={t('speed:secondText')} value={two} set={setTwo} />}
              {one && two && (
                <section>
                  <Problem error={failed} />
                  <button className="btn full" disabled={busy} onClick={() => void send()}>
                    {t('speed:send')}
                  </button>
                </section>
              )}
            </>
          )
        )}
      </div>
    </>
  )
}

function Read({ clip, title, text, value, set }: { clip: ClipDetail; title: string; text: string; value?: Reading; set: (r?: Reading) => void }) {
  const [cut, setCut] = useState<Window>()
  const [frame, setFrame] = useState(0)
  const [watch, setWatch] = useState('')
  const [bad, setBad] = useState(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const ok = !Number.isNaN(stopwatch(watch))
    setBad(!ok)
    if (ok) set({ frame, watch })
  }
  if (value)
    return (
      <section>
        <h2>{title}</h2>
        <p>{t('speed:reading', { watch: value.watch, n: number(value.frame + 1) })}</p>
        <button className="link" onClick={() => set(undefined)}>
          {t('speed:change')}
        </button>
      </section>
    )
  return (
    <section>
      <h2>{title}</h2>
      <p>{text}</p>
      <div className="wide">
        {cut ? (
          <Viewer clip={clip} window={cut} frame={frame} setFrame={setFrame} />
        ) : (
          <Finder
            clip={clip}
            label={t('speed:slide')}
            onCut={(w, middle) => {
              setCut(w)
              setFrame(middle)
            }}
          />
        )}
      </div>
      {cut && (
        <form onSubmit={submit}>
          <label>
            {t('speed:watch')}
            <span className="hint">{t('speed:watchHint')}</span>
            <input value={watch} onChange={(e) => setWatch(e.target.value)} inputMode="text" autoComplete="off" required />
          </label>
          {bad && <Problem error="bad_watch_time" />}
          <div className="row">
            <button className="btn">{t('speed:use')}</button>
            <button type="button" className="link" onClick={() => setCut(undefined)}>
              {t('clip:findAgain')}
            </button>
          </div>
        </form>
      )}
    </section>
  )
}
