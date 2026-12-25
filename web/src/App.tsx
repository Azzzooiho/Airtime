// SPDX-License-Identifier: AGPL-3.0-or-later
import { Component, useCallback, useEffect, useState, type ReactNode } from 'react'
import { Search } from './components/Search'
import { NotFound, Problem } from './components/ui'
import { api, ApiError, forget, jumpTypes, onSignedOut, setCsrf, useData, type JumpType, type Status, type Update } from './lib/api'
import { t } from './lib/i18n'
import { Link, usePath } from './lib/router'
import { ClipPage } from './pages/Clip'
import { Measure } from './pages/Measure'
import { Progress } from './pages/Progress'
import { ReachTest } from './pages/ReachTest'
import { Settings, tabs, type Tab } from './pages/Settings'
import { SignIn } from './pages/SignIn'
import { Speed } from './pages/Speed'
import { Today } from './pages/Today'

const icons = {
  today: 'M4 11l8-7 8 7v9H4z',
  progress: 'M4 19l5-6 4 3 7-10',
  measure: 'M8 3v18M8 5h8M8 10h5M8 15h8M8 20h5',
  settings: 'M4 8h9M17 8h3M4 16h3M11 16h9M15 5v6M9 13v6',
  search: 'M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.5 15.5L21 21',
}
const Icon = ({ d }: { d: string }) => (
  <svg viewBox="0 0 24 24" aria-hidden="true">
    <path d={d} />
  </svg>
)

export function App() {
  const [status, setStatus] = useState<Status>()
  const [error, setError] = useState<ApiError>()
  const refresh = useCallback(
    () =>
      api<Status>('status').then(
        (s) => {
          setCsrf(s.csrf ?? '')
          if (!s.signedIn) forget() // nothing of the last person stays in memory
          setStatus(s)
          setError(undefined)
        },
        (e: ApiError) => setError(e),
      ),
    [],
  )
  useEffect(() => {
    onSignedOut(() => void refresh())
    void refresh()
  }, [refresh])
  if (error && !status)
    return (
      <main className="cover">
        <h1>{t('common:app')}</h1>
        <Problem error={error} />
        <button className="btn" onClick={() => void refresh()}>
          {t('common:retry')}
        </button>
      </main>
    )
  if (!status) return <main className="cover" aria-busy="true" />
  if (!status.signedIn) return <SignIn key={String(status.needsSetup)} status={status} done={refresh} />
  return (
    <Safe>
      <Inside status={status} refresh={refresh} />
    </Safe>
  )
}

function Inside({ status, refresh }: { status: Status; refresh: () => Promise<unknown> }) {
  const path = usePath()
  const update = useData<Update>('update')
  const [searching, setSearching] = useState(false)
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setSearching(true)
      }
    }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [])
  const [, area = '', item = '', more = ''] = path.split('/')
  const page = (): ReactNode => {
    if (path === '/') return <Today />
    if (area === 'progress' && !more && (!item || jumpTypes.includes(item as JumpType))) return <Progress type={(item || undefined) as JumpType | undefined} />
    if (area === 'settings' && !more && (!item || tabs.includes(item as Tab))) return <Settings tab={(item || 'account') as Tab} status={status} refresh={refresh} search={() => setSearching(true)} />
    if (area === 'measure') {
      if (!item) return <Measure />
      if (item === 'reach' && !more) return <ReachTest />
      if (/^[1-9]\d{0,14}$/.test(item)) {
        if (!more) return <ClipPage key={item} id={Number(item)} />
        if (more === 'speed') return <Speed key={item} id={Number(item)} />
      }
    }
    return <NotFound />
  }
  const menu = [
    ['today', '/', path === '/'],
    ['progress', '/progress', area === 'progress'],
    ['measure', '/measure', area === 'measure'],
    ['settings', '/settings', area === 'settings'],
  ] as const
  return (
    <div className="app">
      <main>
        <Safe key={path}>{page()}</Safe>
      </main>
      <nav aria-label={t('nav:label')}>
        {menu.map(([k, to, on]) => (
          <Link key={k} to={k === 'settings' && update.data?.available ? '/settings/about' : to} aria-current={on ? 'page' : undefined}>
            <Icon d={icons[k]} />
            <span>{t(`nav:${k}`)}</span>
            {k === 'settings' && update.data?.available && <span className="new">{t('nav:new')}</span>}
          </Link>
        ))}
        <button className="search" onClick={() => setSearching(true)} title={t('nav:searchKeys')}>
          <Icon d={icons.search} />
          <span>{t('nav:search')}</span>
        </button>
      </nav>
      {searching && <Search close={() => setSearching(false)} />}
    </div>
  )
}

/** A mistake on one page must not leave the whole app blank. */
class Safe extends Component<{ children: ReactNode }, { error?: Error }> {
  override state: { error?: Error } = {}
  static getDerivedStateFromError = (error: Error) => ({ error })
  override render() {
    if (!this.state.error) return this.props.children
    return (
      <div className="body">
        <Problem error={new ApiError('page_broken', String(this.state.error))} />
        <button className="btn" onClick={() => location.reload()}>
          {t('common:reload')}
        </button>
      </div>
    )
  }
}
