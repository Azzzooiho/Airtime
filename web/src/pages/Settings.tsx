// SPDX-License-Identifier: AGPL-3.0-or-later
import qrcode from 'qrcode-generator'
import { useEffect, useState, type FormEvent } from 'react'
import { Copy, Head, Problem, useAction, Waiting } from '../components/ui'
import { api, useData, type Clips, type Settings as Values, type Status, type Update } from '../lib/api'
import { bytes, dateTime } from '../lib/format'
import { t } from '../lib/i18n'
import { canInstall, install, installed, useInstall } from '../lib/install'
import { Link } from '../lib/router'
import { getTheme, setTheme, type Theme } from '../lib/theme'

export const tabs = ['account', 'device', 'storage', 'activity', 'about'] as const
export type Tab = (typeof tabs)[number]

export function Settings({ tab, status, refresh, search }: { tab: Tab; status: Status; refresh: () => Promise<unknown>; search: () => void }) {
  return (
    <>
      <Head title={t('nav:settings')} text={t(`settings:about_${tab}`)}>
        <div className="chips" style={{ marginTop: 16 }}>
          {tabs.map((k) => (
            <Link key={k} to={`/settings/${k}`} aria-current={k === tab ? 'page' : undefined}>
              {t(`settings:tab_${k}`)}
            </Link>
          ))}
          <button className="only-phone" onClick={search}>
            {t('nav:search')}
          </button>
        </div>
      </Head>
      <div className="body">
        {tab === 'account' && <Account status={status} refresh={refresh} />}
        {tab === 'device' && <Device />}
        {tab === 'storage' && <Storage />}
        {tab === 'activity' && <Activity />}
        {tab === 'about' && <About />}
      </div>
    </>
  )
}

function Account({ status, refresh }: { status: Status; refresh: () => Promise<unknown> }) {
  const [f, set] = useState({ password: '', newPassword: '' })
  const [changed, setChanged] = useState(false)
  const change = useAction()
  const leave = useAction()
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setChanged(false)
    void change.run(async () => {
      await api('password', f)
      set({ password: '', newPassword: '' })
      setChanged(true)
    })
  }
  return (
    <>
      <TwoStep on={!!status.twoStep} refresh={refresh} />
      <section>
        <h2>{t('settings:passwordTitle')}</h2>
        <p>{t('settings:passwordText')}</p>
        <form onSubmit={submit}>
          <input className="sr" tabIndex={-1} aria-hidden="true" readOnly autoComplete="username" value={status.username} />
          <label>
            {t('settings:oldPassword')}
            <input type="password" autoComplete="current-password" required value={f.password} onChange={(e) => set({ ...f, password: e.target.value })} />
          </label>
          <label>
            {t('settings:newPassword')}
            <span className="hint">{t('signin:passwordHint')}</span>
            <input type="password" autoComplete="new-password" minLength={10} required value={f.newPassword} onChange={(e) => set({ ...f, newPassword: e.target.value })} />
          </label>
          <Problem error={change.error} />
          {changed && <p role="status">{t('settings:passwordChanged')}</p>}
          <button className="btn small" disabled={change.busy}>
            {t('settings:changePassword')}
          </button>
        </form>
      </section>
      <section>
        <h2>{t('settings:signedInAs', { name: status.username })}</h2>
        <Problem error={leave.error} />
        <button
          className="btn small plain"
          disabled={leave.busy}
          onClick={() =>
            void leave.run(async () => {
              await api('logout', {})
              await refresh()
            })
          }
        >
          {t('settings:signOut')}
        </button>
      </section>
    </>
  )
}

function QR({ text }: { text: string }) {
  const qr = qrcode(0, 'M')
  qr.addData(text)
  qr.make()
  const n = qr.getModuleCount()
  let d = ''
  for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (qr.isDark(y, x)) d += `M${x} ${y}h1v1h-1z`
  return (
    <svg viewBox={`-4 -4 ${n + 8} ${n + 8}`} width="230" role="img" aria-label={t('settings:qr')}>
      <path fill="#fff" d={`M-4-4h${n + 8}v${n + 8}h-${n + 8}z`} />
      <path fill="#000" d={d} />
    </svg>
  )
}

function TwoStep({ on, refresh }: { on: boolean; refresh: () => Promise<unknown> }) {
  const [password, setPassword] = useState('')
  const [secret, setSecret] = useState<{ secret: string; uri: string }>()
  const [code, setCode] = useState('')
  const [codes, setCodes] = useState<string[]>()
  const { busy, error, run } = useAction()
  const first = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      if (on) {
        await api('two-step/off', { password })
        await refresh()
      } else setSecret(await api('two-step/start', { password }))
      setPassword('')
    })
  }
  const second = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      const r = await api<{ recoveryCodes: string[] }>('two-step/confirm', { code: code.trim() })
      setCodes(r.recoveryCodes)
      setSecret(undefined)
      setCode('')
    })
  }
  return (
    <section>
      <h2>{t('settings:twoStepTitle')}</h2>
      <p>{on ? t('settings:twoStepOn') : t('settings:twoStepOff')}</p>
      {codes ? (
        <div className="note">
          <h3>{t('settings:recoveryTitle')}</h3>
          <p>{t('settings:recoveryText')}</p>
          <p className="code">
            {codes.map((c) => (
              <span key={c}>
                {c}
                <br />
              </span>
            ))}
          </p>
          <div className="row">
            <Copy text={codes.join('\n')} />
            <button
              className="btn small plain"
              onClick={() => {
                setCodes(undefined)
                void refresh()
              }}
            >
              {t('settings:recoverySaved')}
            </button>
          </div>
        </div>
      ) : secret ? (
        <form onSubmit={second}>
          <p>{t('settings:scan')}</p>
          <QR text={secret.uri} />
          <a className="btn small plain" href={secret.uri}>
            {t('settings:openApp')}
          </a>
          <p>{t('settings:typeSecret')}</p>
          <p className="code">{secret.secret}</p>
          <label>
            {t('settings:codeFromApp')}
            <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" required />
          </label>
          <Problem error={error} />
          <button className="btn small" disabled={busy}>
            {t('settings:twoStepConfirm')}
          </button>
        </form>
      ) : (
        <form onSubmit={first}>
          <label>
            {t('settings:oldPassword')}
            <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          <Problem error={error} />
          <button className="btn small" disabled={busy}>
            {on ? t('settings:twoStepStop') : t('settings:twoStepStart')}
          </button>
        </form>
      )}
    </section>
  )
}

function Device() {
  const [theme, choose] = useState<Theme>(getTheme)
  const [way, setWay] = useState<{ via: string; https: boolean }>()
  const { busy, error, run } = useAction()
  useInstall()
  const check = () => run(async () => setWay(await api('connection')))
  return (
    <>
      <section>
        <h2>{t('settings:themeTitle')}</h2>
        <div className="chips" role="group" aria-label={t('settings:themeTitle')}>
          {(['system', 'light', 'dark'] as const).map((k) => (
            <button
              key={k}
              aria-pressed={theme === k}
              onClick={() => {
                setTheme(k)
                choose(k)
              }}
            >
              {t(`settings:theme_${k}`)}
            </button>
          ))}
        </div>
      </section>
      <section>
        <h2>{t('settings:addressTitle')}</h2>
        {location.protocol === 'https:' ? (
          <>
            <p>{t('settings:addressText')}</p>
            <p className="code">{location.origin}</p>
            <Copy text={location.origin} />
          </>
        ) : (
          <>
            <p>{t('settings:noHttps')}</p>
            <code>sudo airtime-connect</code>
          </>
        )}
      </section>
      <section>
        <h2>{t('settings:checkTitle')}</h2>
        <p>{t('settings:checkText')}</p>
        <button className="btn small" disabled={busy} onClick={() => void check()}>
          {t('settings:check')}
        </button>
        <Problem error={error} />
        {way && !error && (
          <div className="note" role="status">
            <p>{t(`settings:via_${way.via}`)}</p>
            <p>{way.https ? t('settings:https') : t('settings:http')}</p>
          </div>
        )}
      </section>
      <section>
        <h2>{t('settings:installTitle')}</h2>
        <p>{installed() ? t('settings:installDone') : t('settings:installText')}</p>
        {canInstall() && (
          <button className="btn small" onClick={() => void install()}>
            {t('settings:install')}
          </button>
        )}
      </section>
    </>
  )
}

function Storage() {
  const { data, error } = useData<Clips>('videos')
  return (
    <>
      <section>
        <h2>{t('settings:videosTitle')}</h2>
        <Problem error={error} />
        {!data && !error && <Waiting />}
        {data && <p>{t('settings:videosText', { count: data.videos.length, size: bytes(data.diskBytes) })}</p>}
        <Link className="btn small plain" to="/measure">
          {t('settings:videosDo')}
        </Link>
      </section>
      <section>
        <h2>{t('settings:exportTitle')}</h2>
        <p>{t('settings:exportText')}</p>
        <a className="btn small" href="/api/export" download>
          {t('settings:exportDo')}
        </a>
      </section>
      <section>
        <h2>{t('settings:noBackupTitle')}</h2>
        <p>{t('settings:noBackupText')}</p>
      </section>
    </>
  )
}

function Activity() {
  const { data, error } = useData<{ id: number; at: number; action: string; detail: string }[]>('activity')
  const settings = useData<Values>('settings')
  const undo = useAction()
  const state = (on: boolean) => (on ? t('settings:on') : t('settings:off'))
  return (
    <>
      <section>
        <h2>{t('settings:changesTitle')}</h2>
        <Problem error={undo.error ?? settings.error} />
        {settings.data && !settings.data.history.length && <p>{t('settings:noChanges')}</p>}
        <ul className="list">
          {settings.data?.history.map((c) => (
            <li key={c.id}>
              <span className="main">
                <b>{t('settings:changed', { name: t(`settings:switch_${c.key.replace('.', '_')}`), old: state(c.old), now: state(c.new) })}</b>
                <span className="soft">{dateTime(c.at)}</span>
              </span>
              {settings.data?.values[c.key] === c.new && (
                <button
                  className="link"
                  disabled={undo.busy}
                  onClick={() =>
                    void undo.run(async () => {
                      await api(`settings/${c.id}/undo`, {})
                      settings.reload()
                    })
                  }
                >
                  {t('settings:undo')}
                </button>
              )}
            </li>
          ))}
        </ul>
      </section>
      <section>
        <h2>{t('settings:activityTitle')}</h2>
        <Problem error={error} />
        {!data && !error && <Waiting />}
        <ul className="list">
          {data?.map((a) => (
            <li key={a.id}>
              <span className="main">{t(`activity:${a.action}`, { detail: a.detail })}</span>
              <span className="soft">{dateTime(a.at)}</span>
            </li>
          ))}
        </ul>
      </section>
    </>
  )
}

const moving = (p?: string) => ['downloading', 'queued', 'installing', 'checking', 'rolling_back'].includes(p ?? '')

function About() {
  const [watch, setWatch] = useState(false)
  const { data, error, reload } = useData<Update>('update', watch ? 1500 : 0)
  const settings = useData<Values>('settings')
  const [from, setFrom] = useState<string>()
  const act = useAction()
  const phase = data?.progress.phase
  const running = moving(phase)
  if (running && !watch) setWatch(true)
  if (!running && watch && !act.busy && !error) setWatch(false)
  // A new version brings new pages: load them once it answers.
  const now = data?.current
  useEffect(() => {
    if (from && now && from !== now && !running) location.reload()
  }, [from, now, running])
  const ended = data && !running && ['done', 'rolled_back', 'failed'].includes(phase ?? '')
  const flip = (key: string, on: boolean) =>
    act.run(async () => {
      await api('settings', { key, on })
      settings.reload()
    })
  return (
    <>
      <section>
        <h2>{t('settings:version', { version: data?.current ?? '…' })}</h2>
        {!data && <Problem error={error} />}
        {ended && phase === 'done' && data.progress.to === data.current && <p>{t('settings:updateDone', { version: data.progress.to })}</p>}
        {ended && phase !== 'done' && (
          <Problem error={data.progress.error || 'internal'}>
            {(data.progress.detail || data.progress.log) && (
              <details>
                <summary>{t('common:technical')}</summary>
                <code>{data.progress.detail}</code>
                <pre className="code" style={{ whiteSpace: 'pre-wrap' }}>
                  {data.progress.log}
                </pre>
              </details>
            )}
          </Problem>
        )}
        {data?.available ? (
          <div className="note">
            <h3>{t(data.test ? 'settings:newTest' : 'settings:newVersion', { version: data.latest })}</h3>
            <p style={{ whiteSpace: 'pre-wrap' }}>{data.notes}</p>
            <a href={data.url} target="_blank" rel="noreferrer">
              {t('settings:notesLink')}
            </a>
          </div>
        ) : (
          data?.checkedAt && !data.error && <p>{t('settings:upToDate')}</p>
        )}
        {data?.error && <Problem error={data.error} />}
        {data?.available && data.blocked && <Problem error={data.blocked} />}
        <Problem error={act.error} />
        <div className="row">
          {data?.available && !data.blocked && (
            <button
              className="btn"
              disabled={act.busy}
              onClick={() => {
                setFrom(data.current)
                void act.run(async () => {
                  await api('update/install', { version: data.latest })
                  setWatch(true)
                })
              }}
            >
              {t('settings:updateNow')}
            </button>
          )}
          <button
            className="btn small plain"
            disabled={act.busy}
            onClick={() =>
              void act.run(async () => {
                await api('update/check', {})
                reload()
              })
            }
          >
            {t('settings:checkUpdates')}
          </button>
        </div>
        <p className="soft">{t('settings:updateText')}</p>
        <details>
          <summary>{t('settings:moreUpdates')}</summary>
          <div className="stack">
            <Problem error={settings.error} />
            {settings.data &&
              ['updates.auto', 'updates.tests'].map((k) => (
                <label key={k} className="check">
                  <input type="checkbox" checked={!!settings.data?.values[k]} disabled={act.busy} onChange={(e) => void flip(k, e.target.checked)} />
                  {t(`settings:switch_${k.replace('.', '_')}`)}
                  <span className="hint">{t(`settings:switchHint_${k.replace('.', '_')}`)}</span>
                </label>
              ))}
          </div>
        </details>
      </section>
      <section>
        <h2>{t('settings:careTitle')}</h2>
        <p>{t('settings:careText')}</p>
      </section>
      <section>
        <h2>{t('settings:freeTitle')}</h2>
        <p>{t('settings:freeText')}</p>
        <a href="https://github.com/Azzzooiho/Airtime" target="_blank" rel="noreferrer">
          {t('settings:source')}
        </a>
      </section>
      {running && (
        <div className="cover" role="status">
          <h1>{t('settings:updating', { version: data?.progress.to })}</h1>
          <p>{error ? t('settings:phase_restarting') : t(`settings:phase_${phase}`)}</p>
          <progress />
          <p>{t('settings:updatingText')}</p>
        </div>
      )}
    </>
  )
}

