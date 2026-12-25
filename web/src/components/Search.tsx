// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from 'react'
import { jumpTypes, useData, type Clips } from '../lib/api'
import { t } from '../lib/i18n'
import { go } from '../lib/router'
import { tabs } from '../pages/Settings'
import { Dialog } from './ui'

const plain = (s: string) => s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '')

/** Quick search over pages, settings and clips. Opens with Ctrl+K. */
export function Search({ close }: { close: () => void }) {
  const { data } = useData<Clips>('videos')
  const [q, setQ] = useState('')
  const all = [
    { to: '/', name: t('nav:today'), words: '' },
    { to: '/progress', name: t('nav:progress'), words: '' },
    ...jumpTypes.map((k) => ({ to: `/progress/${k}`, name: t(`common:type_${k}`), words: t('nav:progress') })),
    { to: '/measure', name: t('nav:measure'), words: t('search:measure') },
    { to: '/measure/reach', name: t('reach:title'), words: t('search:reach') },
    ...tabs.map((k) => ({ to: `/settings/${k}`, name: t('search:setting', { name: t(`settings:tab_${k}`) }), words: `${t(`search:words_${k}`)} ${t(`settings:about_${k}`)}` })),
    ...(data?.videos ?? []).map((v) => ({ to: `/measure/${v.id}`, name: v.name, words: t('measure:clips') })),
  ]
  const wanted = plain(q).split(/\s+/).filter(Boolean)
  const found = all.filter((a) => wanted.every((w) => plain(`${a.name} ${a.words}`).includes(w))).slice(0, 8)
  const open = (to: string) => {
    close()
    go(to)
  }
  return (
    <Dialog title={t('nav:search')} close={close}>
      <form
        onSubmit={(e: FormEvent) => {
          e.preventDefault()
          if (found[0]) open(found[0].to)
        }}
      >
        <input autoFocus aria-label={t('search:label')} placeholder={t('search:placeholder')} value={q} onChange={(e) => setQ(e.target.value)} autoComplete="off" />
      </form>
      <ul className="list">
        {found.map((a) => (
          <li key={a.to}>
            <button className="main link" onClick={() => open(a.to)}>
              {a.name}
            </button>
          </li>
        ))}
      </ul>
      {!found.length && <p role="status">{t('search:none')}</p>}
    </Dialog>
  )
}
