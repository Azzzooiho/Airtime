// SPDX-License-Identifier: AGPL-3.0-or-later
import { useCallback, useEffect, useState } from 'react'

/** A refusal or failure. The words for a code live in locales/<language>/errors.json. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly detail = '',
  ) {
    super(code)
  }
}

let csrf = ''
export const setCsrf = (token: string) => (csrf = token)
let signedOut = () => {}
export const onSignedOut = (f: () => void) => (signedOut = f)

export function failure(status: number, text: string, where: string): ApiError {
  let code = '',
    detail = ''
  try {
    ;({ error: code = '', detail = '' } = JSON.parse(text))
  } catch {
    // Not from the app: a proxy, or a half answer.
  }
  if (code === 'signed_out') signedOut()
  return new ApiError(code || 'unexpected_answer', [where, status, detail].filter(Boolean).join(' · '))
}

export async function api<T = unknown>(path: string, body?: unknown, method = body === undefined ? 'GET' : 'POST'): Promise<T> {
  const where = `${method} /api/${path}`
  let res: Response, text: string
  try {
    res = await fetch(`/api/${path}`, {
      method,
      headers: { 'X-CSRF-Token': csrf, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    text = await res.text()
  } catch (e) {
    throw new ApiError('no_connection', `${where} · ${String(e)}`)
  }
  if (!res.ok) throw failure(res.status, text, where)
  try {
    return JSON.parse(text) as T
  } catch {
    throw new ApiError('unexpected_answer', `${where} · ${res.status}`)
  }
}

/** Sends a video. fetch() cannot report progress, so this uses the older way. */
export function upload(file: File, progress: (part: number) => void): Promise<{ id: number }> {
  const where = 'POST /api/videos'
  return new Promise((ok, fail) => {
    const x = new XMLHttpRequest()
    x.open('POST', `/api/videos?name=${encodeURIComponent(file.name)}`)
    x.setRequestHeader('X-CSRF-Token', csrf)
    x.upload.onprogress = (e) => progress(e.loaded / (e.total || 1))
    x.onerror = () => fail(new ApiError('upload_interrupted', where))
    x.onload = () => (x.status === 200 ? ok(JSON.parse(x.responseText)) : fail(failure(x.status, x.responseText, where)))
    x.send(file)
  })
}

const kept = new Map<string, unknown>()
export const forget = () => kept.clear()

/** Loads something and keeps the last answer, so going back is instant. every: milliseconds between reloads, 0 for once. */
export function useData<T>(path: string, every = 0) {
  const [state, set] = useState<{ path: string; data?: T; error?: ApiError }>({ path, data: kept.get(path) as T | undefined })
  const [round, setRound] = useState(0)
  useEffect(() => {
    let live = true
    const load = () =>
      api<T>(path).then(
        (data) => {
          kept.set(path, data)
          if (live) set({ path, data })
        },
        (error: ApiError) => live && set((s) => ({ path, data: s.path === path ? s.data : undefined, error })),
      )
    void load()
    const timer = every ? setInterval(load, every) : 0
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [path, every, round])
  const reload = useCallback(() => setRound((n) => n + 1), [])
  const mine = state.path === path
  return { data: mine ? state.data : (kept.get(path) as T | undefined), error: mine ? state.error : undefined, reload }
}

export type JumpType = 'hips' | 'arms' | 'approach'
export const jumpTypes: JumpType[] = ['hips', 'arms', 'approach']
export type Status = { name: string; needsSetup: boolean; signedIn: boolean; username?: string; csrf?: string; twoStep?: boolean }
export type Clip = {
  id: number
  name: string
  status: 'waiting' | 'working' | 'ready' | 'failed'
  error?: string
  bytes: number
  width: number
  height: number
  duration: number
  fps: number
  speedKnown: boolean
  speedFactor: number
  createdAt: number
}
export type ClipDetail = Clip & { times: number[] }
export type Clips = { videos: Clip[]; diskBytes: number; maxUpload: number }
export type Result = { flightSeconds: number; heightCm: number; lowCm: number; highCm: number }
export type Jump = Result & { id: number; type: JumpType; videoId: number | null; bentKnees: boolean; jumpedAt: number }
export type History = { type: JumpType; jumps: Jump[]; bestId: number; change: { cm: number; neededCm: number; real: boolean } | null }
export type Reach = Result & { id: number; type: JumpType; standingCm: number; touchCm: number; testedAt: number }
export type Update = {
  current: string
  latest: string
  url: string
  notes: string
  test: boolean
  available: boolean
  checkedAt?: string
  error: string
  detail: string
  blocked: string
  progress: { phase: string; to?: string; error?: string; detail?: string; log?: string }
}
export type Settings = {
  values: Record<string, boolean>
  history: { id: number; at: number; key: string; old: boolean; new: boolean }[]
}
