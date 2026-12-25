// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type DragEvent } from 'react'
import { explain, Head, Problem, useAction, Waiting } from '../components/ui'
import { ApiError, upload, useData, type Clip, type Clips } from '../lib/api'
import { bytes, dateTime, number, seconds } from '../lib/format'
import { t } from '../lib/i18n'
import { go, Link } from '../lib/router'

export function ClipState({ clip }: { clip: Clip }) {
  if (clip.status === 'failed') return <>{t('measure:failed')}</>
  if (clip.status !== 'ready') return <>{t('measure:working')}</>
  return <>{clip.speedKnown ? t('measure:ready') : t('measure:needsCheck')}</>
}

export function Measure() {
  const [fast, setFast] = useState(false)
  const { data, error, reload } = useData<Clips>('videos', fast ? 1500 : 0)
  const working = !!data?.videos.some((v) => v.status === 'waiting' || v.status === 'working')
  if (working !== fast) setFast(working) // look more often while a clip is being prepared
  const [over, setOver] = useState(false)
  const [part, setPart] = useState<number>()
  const { busy, error: failed, run } = useAction()

  const send = (file?: File) => {
    if (!file || busy) return
    void run(async () => {
      if (data && file.size > data.maxUpload) throw new ApiError('video_too_big', bytes(file.size))
      setPart(0)
      try {
        const { id } = await upload(file, setPart)
        go(`/measure/${id}`)
      } finally {
        setPart(undefined)
        reload()
      }
    })
  }
  const drag = (on: boolean) => (e: DragEvent) => {
    e.preventDefault()
    setOver(on)
  }
  return (
    <>
      <Head title={t('measure:title')} text={t('measure:intro')} />
      <div className="body cols">
        <section>
          <label
            className={over ? 'drop over' : 'drop'}
            onDragOver={drag(true)}
            onDragLeave={drag(false)}
            onDrop={(e) => {
              drag(false)(e)
              send(e.dataTransfer.files[0])
            }}
          >
            <span className="btn">{t('measure:choose')}</span>
            <span>{t('measure:drop')}</span>
            <input className="sr" type="file" accept="video/*" disabled={busy} onChange={(e) => { send(e.target.files?.[0]); e.target.value = '' }} />
          </label>
          {part !== undefined && (
            <div className="wide" role="status">
              <p>{part < 1 ? t('measure:sending', { n: number(part * 100) }) : t('measure:checking')}</p>
              <progress value={part} aria-label={t('measure:progress')} />
            </div>
          )}
          <Problem error={failed} />
          <p className="soft">{t('measure:privacy')}</p>
        </section>
        <section>
          <h2>{t('measure:tipsTitle')}</h2>
          <ol className="stack" style={{ paddingLeft: '1.2em', listStyle: 'decimal' }}>
            {['1', '2', '3', '4', '5', '6'].map((k) => (
              <li key={k}>{t(`measure:tip_${k}`)}</li>
            ))}
          </ol>
          <details>
            <summary>{t('measure:whyTitle')}</summary>
            <p>{t('measure:whyText')}</p>
          </details>
        </section>
        <section>
          <h2>{t('measure:clips')}</h2>
          <Problem error={error} />
          {!data && !error && <Waiting />}
          {data && !data.videos.length && <p>{t('measure:noClips')}</p>}
          <ul className="list">
            {data?.videos.map((v) => (
              <li key={v.id}>
                <Link className="main" to={`/measure/${v.id}`}>
                  <b>{v.name}</b>
                  <span className="soft">
                    <ClipState clip={v} />
                    {v.status === 'failed' && v.error && ` ${explain(v.error)}`}
                    {v.status === 'ready' && ` · ${seconds(v.duration, 1)} · ${bytes(v.bytes)}`}
                  </span>
                </Link>
                <span className="soft">{dateTime(v.createdAt)}</span>
              </li>
            ))}
          </ul>
          {!!data?.videos.length && <p className="soft">{t('measure:disk', { size: bytes(data.diskBytes) })}</p>}
        </section>
        <section>
          <h2>{t('measure:reachTitle')}</h2>
          <p>{t('measure:reachText')}</p>
          <Link className="btn small" to="/measure/reach">
            {t('measure:reachDo')}
          </Link>
        </section>
      </div>
    </>
  )
}
