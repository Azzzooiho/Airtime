// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from 'react'
import { Head, Problem, useAction } from '../components/ui'
import { api, jumpTypes, useData, type JumpType, type Reach } from '../lib/api'
import { dayToUnix, number, today } from '../lib/format'
import { t } from '../lib/i18n'
import { go, Link } from '../lib/router'

const cm = (s: string) => Number(s.replace(',', '.'))

export function ReachTest() {
  const { data } = useData<Reach[]>('reach')
  const last = data?.at(-1)?.standingCm
  const [type, setType] = useState<JumpType>('arms')
  const [typed, setStanding] = useState<string>()
  const [touch, setTouch] = useState('')
  const [day, setDay] = useState(today)
  const { busy, error, run } = useAction()
  const standing = typed ?? (last ? number(last, last % 1 ? 1 : 0) : '')
  const height = cm(touch) - cm(standing)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      await api('reach', { type, standingCm: cm(standing) || 0, touchCm: cm(touch) || 0, testedAt: dayToUnix(day) })
      go(`/progress/${type}`)
    })
  }
  return (
    <>
      <Head title={t('reach:title')} text={t('reach:intro')}>
        <Link className="link" to="/measure">
          {t('reach:back')}
        </Link>
      </Head>
      <div className="body cols">
        <section>
          <form onSubmit={submit}>
            <fieldset className="stack">
              <legend className="sr">{t('clip:type')}</legend>
              <div className="chips">
                {jumpTypes.map((k) => (
                  <button key={k} type="button" aria-pressed={type === k} onClick={() => setType(k)}>
                    {t(`common:type_${k}`)}
                  </button>
                ))}
              </div>
            </fieldset>
            {type === 'approach' && (
              <div className="problem" role="alert">
                <strong>{t('reach:noWall')}</strong>
                <p>{t('reach:noWallText')}</p>
              </div>
            )}
            <label>
              {t('reach:standing')}
              <span className="hint">{t('reach:standingHint')}</span>
              <input inputMode="decimal" value={standing} onChange={(e) => setStanding(e.target.value)} required />
            </label>
            <label>
              {t('reach:touch')}
              <span className="hint">{t(`reach:touchHint_${type}`)}</span>
              <input inputMode="decimal" value={touch} onChange={(e) => setTouch(e.target.value)} required />
            </label>
            <label>
              {t('clip:day')}
              <input type="date" value={day} max={today()} onChange={(e) => setDay(e.target.value)} />
            </label>
            {height > 0 && height < 150 && <p role="status">{t('reach:result', { cm: number(height) })}</p>}
            <Problem error={error} />
            <button className="btn full" disabled={busy}>
              {t('reach:save')}
            </button>
          </form>
        </section>
        <section>
          <h2>{t('reach:howTitle')}</h2>
          <ol className="stack" style={{ paddingLeft: '1.2em', listStyle: 'decimal' }}>
            {['1', '2', '3', '4'].map((k) => (
              <li key={k}>{t(`reach:how_${k}`)}</li>
            ))}
          </ol>
        </section>
      </div>
    </>
  )
}
