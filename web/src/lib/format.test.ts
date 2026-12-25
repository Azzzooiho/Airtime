// SPDX-License-Identifier: AGPL-3.0-or-later
import { dayToUnix, errorCm, stopwatch, today } from './format'

test('stopwatch times', () => {
  expect(stopwatch('12.34')).toBeCloseTo(12.34)
  expect(stopwatch(' 12,34 ')).toBeCloseTo(12.34)
  expect(stopwatch('1:02.34')).toBeCloseTo(62.34)
  expect(stopwatch('1:00:02.5')).toBeCloseTo(3602.5)
  for (const bad of ['', 'abc', '1.2:03', '1:2:3:4', '-3', '1::2', '12.']) expect(stopwatch(bad)).toBeNaN()
})

test('the shown error is never smaller than the real one', () => {
  const r = (heightCm: number, lowCm: number, highCm: number) => errorCm({ flightSeconds: 0.6, heightCm, lowCm, highCm })
  expect(r(44, 43.8, 44.1)).toBe(1)
  expect(r(44, 42.4, 45)).toBe(2)
  expect(r(44, 39, 49.2)).toBe(6)
})

test('days', () => {
  expect(dayToUnix(today())).toBe(0)
  expect(dayToUnix('')).toBe(0)
  expect(new Date(dayToUnix('2026-03-04') * 1000).getDate()).toBe(4)
})
