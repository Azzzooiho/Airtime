// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState } from 'react'
import { Chart } from '../components/Chart'
import { Delete, Head, Problem, Waiting } from '../components/ui'
import { api, jumpTypes, useData, type History, type JumpType, type Reach } from '../lib/api'
import { date, dateTime, errorCm, number } from '../lib/format'
import { t } from '../lib/i18n'
import { Link } from '../lib/router'

/** One honest sentence about a history. */
export function verdict(h: History): string {
  const counted = h.jumps.filter((j) => !j.bentKnees)
  if (!counted.length) return h.jumps.length ? t('progress:onlyBent') : t('progress:empty')
  if (!h.change) return t('progress:oneDay')
  const { cm, neededCm, real } = h.change
  const values = { cm: number(Math.abs(cm), 1), needed: number(neededCm, 1), day: date(counted[0]!.jumpedAt) }
  if (!real) return t('progress:unsure', values)
  return cm > 0 ? t('progress:up', values) : t('progress:down', values)
}

export function Progress({ type }: { type?: JumpType }) {
  const jumps = useData<History[]>('jumps')
  const reach = useData<Reach[]>('reach')
  const [gone, setGone] = useState<{ path: string; name: string; day: string }>()
  const error = jumps.error ?? reach.error
  const latest = jumps.data?.flatMap((h) => h.jumps).sort((a, b) => b.jumpedAt - a.jumpedAt || b.id - a.id)[0]?.type
  const shown = type ?? latest ?? reach.data?.at(-1)?.type ?? 'hips'
  const h = jumps.data?.find((x) => x.type === shown)
  const tests = reach.data?.filter((r) => r.type === shown) ?? []
  const best = h?.jumps.find((j) => j.id === h.bestId)
  return (
    <>
      <Head title={t('progress:title')} text={t('progress:intro')}>
        <div className="chips" style={{ marginTop: 16 }}>
          {jumpTypes.map((k) => (
            <Link key={k} to={`/progress/${k}`} aria-current={k === shown ? 'page' : undefined}>
              {t(`common:type_${k}`)}
            </Link>
          ))}
        </div>
      </Head>
      <div className="body">
        <Problem error={error} />
        {!h && !error && <Waiting />}
        {h && (
          <section>
            <h2>{t(`common:type_${shown}`)}</h2>
            {best && (
              <p className="big">
                {number(best.heightCm)}
                <small>{t('today:unit', { error: errorCm(best) })}</small>
              </p>
            )}
            {best && <p className="soft">{t('progress:best', { day: date(best.jumpedAt) })}</p>}
            <p>{verdict(h)}</p>
            {!h.jumps.length ? (
              <Link className="btn" to="/measure">
                {t('progress:measure')}
              </Link>
            ) : (
              <>
                <Chart label={t('progress:chart')} dots={h.jumps.map((j) => ({ ...j, at: j.jumpedAt, hollow: j.bentKnees }))} />
                <p className="soft">
                  {t('progress:chartKey')}
                  {h.jumps.some((j) => j.bentKnees) && ` ${t('progress:chartBent')}`}
                </p>
                <ul className="list">
                  {[...h.jumps].reverse().map((j) => (
                    <li key={j.id}>
                      <span className="main">
                        <b>
                          {t('progress:value', { cm: number(j.heightCm, 1), error: errorCm(j) })}
                          {j.id === h.bestId && ` · ${t('progress:isBest')}`}
                        </b>
                        <span className="soft">
                          {dateTime(j.jumpedAt)}
                          {j.bentKnees && ` · ${t('progress:bent')}`}
                        </span>
                      </span>
                      {j.videoId && (
                        <Link className="link" to={`/measure/${j.videoId}`}>
                          {t('progress:clip')}
                        </Link>
                      )}
                      <button className="link" onClick={() => setGone({ path: `jumps/${j.id}`, name: number(j.heightCm, 1), day: dateTime(j.jumpedAt) })}>
                        {t('progress:delete')}
                      </button>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </section>
        )}
        {reach.data && (
          <section>
            <h2>{t('progress:reachTitle')}</h2>
            <p>{shown === 'approach' ? t('progress:reachApproach') : t('progress:reachText')}</p>
            {tests.length > 0 && (
              <ul className="list">
                {[...tests].reverse().map((r) => (
                  <li key={r.id}>
                    <span className="main">
                      <b>{t('progress:value', { cm: number(r.heightCm, 1), error: errorCm(r) })}</b>
                      <span className="soft">{t('progress:reachLine', { day: date(r.testedAt), touch: number(r.touchCm, 1), standing: number(r.standingCm, 1) })}</span>
                    </span>
                    <button className="link" onClick={() => setGone({ path: `reach/${r.id}`, name: number(r.heightCm, 1), day: dateTime(r.testedAt) })}>
                      {t('progress:delete')}
                    </button>
                  </li>
                ))}
              </ul>
            )}
            <Link className="btn small plain" to="/measure/reach">
              {t('measure:reachDo')}
            </Link>
          </section>
        )}
      </div>
      {gone && (
        <Delete
          title={t('progress:deleteTitle', { day: gone.day })}
          name={gone.name}
          gone={t('progress:deleteGone')}
          stays={t('progress:deleteStays')}
          action={async () => {
            await api(gone.path, undefined, 'DELETE')
            jumps.reload()
            reach.reload()
          }}
          close={() => setGone(undefined)}
        />
      )}
    </>
  )
}
