// SPDX-License-Identifier: AGPL-3.0-or-later
import { useEffect, useState } from 'react'
import { Court } from '../components/Court'
import { Problem, Waiting } from '../components/ui'
import { useData, type Clips, type History, type JumpType, type Reach } from '../lib/api'
import { date, errorCm, number } from '../lib/format'
import { t } from '../lib/i18n'
import { Link } from '../lib/router'

const DAY = 86400

/** What to do now, from what is there so far. */
export function nextStep(clips: Clips, histories: History[], now: number) {
  const busy = clips.videos.some((v) => v.status === 'waiting' || v.status === 'working')
  const used = new Set(histories.flatMap((h) => h.jumps.map((j) => j.videoId)))
  const ready = clips.videos.find((v) => v.status === 'ready' && !used.has(v.id))
  const last = Math.max(0, ...histories.flatMap((h) => h.jumps.map((j) => j.jumpedAt)))
  if (ready) return { key: ready.speedKnown ? 'mark' : 'check', to: `/measure/${ready.id}` }
  if (busy) return { key: 'busy', to: '/measure' }
  if (!last) return { key: 'first', to: '/measure' }
  if (now - last < 14 * DAY) return { key: 'wait', to: '/progress', day: date(last + 14 * DAY) }
  return { key: 'again', to: '/measure' }
}

export function Today() {
  const clips = useData<Clips>('videos', 20000)
  const jumps = useData<History[]>('jumps')
  const reaches = useData<Reach[]>('reach')
  const [chosen, choose] = useState<JumpType>()
  const [now] = useState(() => Date.now() / 1000)
  useEffect(() => {
    document.title = t('common:app')
  }, [])
  const error = clips.error ?? jumps.error ?? reaches.error
  if (!clips.data || !jumps.data || !reaches.data)
    return (
      <div className="body">
        <h1 className="sr">{t('nav:today')}</h1>
        {error ? <Problem error={error} /> : <Waiting />}
      </div>
    )

  const bests = jumps.data.flatMap((h) => {
    const jump = h.jumps.find((j) => j.id === h.bestId)
    return jump ? [{ type: h.type, jump, last: Math.max(...h.jumps.map((j) => j.jumpedAt)) }] : []
  })
  // Shows the kind of jump measured last, never a mix of kinds.
  const best = bests.find((b) => b.type === chosen) ?? [...bests].sort((a, b) => b.last - a.last)[0]
  const reach = reaches.data.at(-1)?.standingCm ?? 0
  const height = best?.jump.heightCm ?? 0
  const step = nextStep(clips.data, jumps.data, now)
  return (
    <div className="poster">
      <div className="stage">
        <p className={`num${height >= 100 ? ' long' : ''}`}>
          {number(height)}
          <sup>{best ? t('today:unit', { error: errorCm(best.jump) }) : t('today:unitNone')}</sup>
        </p>
        <div className="scene">
          <Court key={best?.jump.id} height={height} reach={reach} />
        </div>
      </div>
      <div className="low">
        <div className="stack">
          <h1>{t(`today:step_${step.key}`)}</h1>
          <p>{t(`today:why_${step.key}`, { day: step.day })}</p>
          <Link className="btn full" to={step.to}>
            {t(`today:do_${step.key}`)}
          </Link>
          {best ? (
            <p>{t(`today:best_${best.type}`, { cm: number(height), error: errorCm(best.jump), day: date(best.jump.jumpedAt) })}</p>
          ) : (
            <p>{t('today:none')}</p>
          )}
          {bests.length > 1 && (
            <div className="chips" role="group" aria-label={t('today:which')}>
              {bests.map((b) => (
                <button key={b.type} aria-pressed={b === best} onClick={() => choose(b.type)}>
                  {t(`common:type_${b.type}`)}
                </button>
              ))}
            </div>
          )}
          {!reach && (
            <Link className="link" to="/measure/reach">
              {t('today:addReach')}
            </Link>
          )}
          <p className="soft">{t('today:care')}</p>
        </div>
      </div>
    </div>
  )
}
