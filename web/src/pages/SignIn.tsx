// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from 'react'
import { Problem, useAction } from '../components/ui'
import { api, ApiError, type Status } from '../lib/api'
import { t } from '../lib/i18n'
import { Court } from '../components/Court'

/** Sign in, or make the first account with the one-time setup code. */
export function SignIn({ status, done }: { status: Status; done: () => Promise<unknown> }) {
  const setup = status.needsSetup
  const [f, set] = useState({ code: '', username: '', password: '' })
  const [askCode, setAskCode] = useState(false)
  const { busy, error, run } = useAction()
  const field = (k: keyof typeof f) => ({ value: f[k], required: true, onChange: (e: { target: { value: string } }) => set({ ...f, [k]: e.target.value }) })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      try {
        await api(setup ? 'setup' : 'login', f)
        await done()
      } catch (err) {
        // The password was right; now ask for the second step.
        if (err instanceof ApiError && err.code === 'code_needed') setAskCode(true)
        else throw err
      }
    })
  }
  return (
    <main className="poster">
      <div className="stage" aria-hidden="true">
        <p className="num word">{status.name}</p>
        <div className="scene">
          <Court height={0} reach={0} />
        </div>
      </div>
      <div className="low stack">
        <h1>{setup ? t('signin:setupTitle') : t('signin:title')}</h1>
        <form onSubmit={submit}>
          {setup && (
            <label>
              {t('signin:setupCode')}
              <span className="hint">{t('signin:setupCodeHint')}</span>
              <input {...field('code')} autoComplete="off" autoCapitalize="off" spellCheck={false} />
            </label>
          )}
          <label>
            {t('signin:username')}
            <input {...field('username')} autoComplete="username" autoCapitalize="off" maxLength={40} />
          </label>
          <label>
            {t('signin:password')}
            {setup && <span className="hint">{t('signin:passwordHint')}</span>}
            <input {...field('password')} type="password" autoComplete={setup ? 'new-password' : 'current-password'} minLength={setup ? 10 : undefined} />
          </label>
          {askCode && (
            <label>
              {t('signin:twoStep')}
              <span className="hint">{t('signin:twoStepHint')}</span>
              <input {...field('code')} autoComplete="one-time-code" autoFocus />
            </label>
          )}
          <Problem error={error} />
          <button className="btn full" disabled={busy}>
            {setup ? t('signin:create') : t('signin:signIn')}
          </button>
        </form>
        {!setup && (
          <details>
            <summary>{t('signin:forgot')}</summary>
            <p>{t('signin:forgotText')}</p>
            <code>sudo airtime reset-password</code>
          </details>
        )}
      </div>
    </main>
  )
}
