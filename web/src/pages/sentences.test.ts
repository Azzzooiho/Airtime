// SPDX-License-Identifier: AGPL-3.0-or-later
import { describe, expect, it } from 'vitest'
import type { Clip, Clips, History, Jump } from '../lib/api'
import { verdict } from './Progress'
import { nextStep } from './Today'

const NOW = 1_800_000_000
const DAY = 86400
const clip = (id: number, status: Clip['status'], speedKnown = false) => ({ id, status, speedKnown }) as Clip
const clips = (...videos: Clip[]) => ({ videos }) as Clips
const jump = (days: number, over: Partial<Jump> = {}) => ({ id: 1, videoId: null, bentKnees: false, jumpedAt: NOW - days * DAY, ...over }) as Jump
const history = (jumps: Jump[], change: History['change'] = null) => ({ type: 'hips', jumps, bestId: 0, change }) as History

describe('what to do today', () => {
  it('starts with a first jump', () => expect(nextStep(clips(), [], NOW).key).toBe('first'))
  it('says when a clip is being read', () => expect(nextStep(clips(clip(1, 'working')), [], NOW).key).toBe('busy'))
  it('asks for the speed before the marks', () => {
    expect(nextStep(clips(clip(4, 'ready')), [], NOW)).toMatchObject({ key: 'check', to: '/measure/4' })
    expect(nextStep(clips(clip(4, 'ready', true)), [], NOW).key).toBe('mark')
  })
  it('does not ask again for a clip that is measured', () =>
    expect(nextStep(clips(clip(4, 'ready', true)), [history([jump(1, { videoId: 4 })])], NOW).key).toBe('wait'))
  it('offers a new test only after two weeks', () => {
    expect(nextStep(clips(), [history([jump(13.9)])], NOW).key).toBe('wait')
    expect(nextStep(clips(), [history([jump(14)])], NOW).key).toBe('again')
  })
})

describe('what a history proves', () => {
  const two = [jump(20), jump(1)]
  it('claims nothing from one day', () => expect(verdict(history([jump(1)]))).toContain('One test day'))
  it('calls a gain real only when the server says so', () => {
    expect(verdict(history(two, { cm: 5, neededCm: 3, real: true }))).toContain('it\'s real')
    expect(verdict(history(two, { cm: 2, neededCm: 3, real: false }))).not.toContain('it\'s real')
  })
  it('never calls a loss a gain', () => expect(verdict(history(two, { cm: -5, neededCm: 3, real: true }))).not.toMatch(/^Up/))
  it('does not count bent knees', () =>
    expect(verdict(history([jump(1, { bentKnees: true })]))).not.toBe(verdict(history([]))))
})
