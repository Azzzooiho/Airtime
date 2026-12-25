// SPDX-License-Identifier: AGPL-3.0-or-later
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError } from '../lib/api'
import { known, t } from '../lib/i18n'
import { Link } from '../lib/router'

/** The words for an error code: what happened, what it affects, what to do next. */
export const explain = (code: string) => t(known(`errors:${code}`) ? `errors:${code}` : 'errors:internal')

export function Problem({ error, children }: { error?: ApiError | string; children?: ReactNode }) {
  if (!error) return null
  const code = typeof error === 'string' ? error : error.code
  const detail = typeof error === 'string' ? '' : error.detail
  return (
    <div className="problem" role="alert">
      <strong>{explain(code)}</strong>
      {children}
      {detail && (
        <details>
          <summary>{t('common:technical')}</summary>
          <code>
            {code} · {detail}
          </code>
        </details>
      )}
    </div>
  )
}

export function Head({ title, text, name, children }: { title: string; text?: string; name?: boolean; children?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · ${t('common:app')}`
  }, [title])
  return (
    <header className="head">
      <h1 className={name ? 'name' : undefined}>{title}</h1>
      {text && <p>{text}</p>}
      {children}
    </header>
  )
}

export const Waiting = () => (
  <p role="status" className="soft">
    {t('common:loading')}
  </p>
)

export function Copy({ text }: { text: string }) {
  const [done, setDone] = useState<boolean>()
  return (
    <>
      <button
        className="btn small"
        onClick={() => {
          const ok = navigator.clipboard?.writeText(text)
          if (ok) ok.then(() => setDone(true), () => setDone(false))
          else setDone(false)
        }}
      >
        {done ? t('common:copied') : t('common:copy')}
      </button>
      <span role="status">{done === false && t('common:copyFailed')}</span>
    </>
  )
}

/** Runs an action and keeps track of "busy" and what went wrong. */
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError>()
  const run = async (f: () => Promise<unknown>) => {
    setBusy(true)
    setError(undefined)
    try {
      await f()
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError('internal', String(e)))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, run }
}

export function Dialog({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    d?.showModal()
    return () => d?.close()
  }, [])
  return (
    <dialog ref={ref} aria-label={title} onCancel={close} onClick={(e) => e.target === ref.current && close()}>
      <div className="stack">
        <h2>{title}</h2>
        {children}
      </div>
    </dialog>
  )
}

/** Asks before something is deleted. The person types the item's name first. */
export function Delete({ title, name, gone, stays, action, close }: { title: string; name: string; gone: string; stays: string; action: () => Promise<unknown>; close: () => void }) {
  const [typed, setTyped] = useState('')
  const { busy, error, run } = useAction()
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void run(async () => {
      await action()
      close()
    })
  }
  return (
    <Dialog title={title} close={close}>
      <p>{gone}</p>
      <p>{stays}</p>
      <form onSubmit={submit}>
        <label>
          {t('common:typeName', { name })}
          <input value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" autoCapitalize="off" />
        </label>
        <Problem error={error} />
        <div className="row">
          <button className="btn small" disabled={busy || typed.trim() !== name}>
            {t('common:deleteForever')}
          </button>
          <button className="btn small plain" type="button" onClick={close}>
            {t('common:keep')}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

export function NotFound() {
  return (
    <>
      <Head title={t('common:notFound')} text={t('common:notFoundText')} />
      <div className="body">
        <section>
          <Link className="btn" to="/">
            {t('common:toToday')}
          </Link>
        </section>
      </div>
    </>
  )
}
