// SPDX-License-Identifier: AGPL-3.0-or-later
import ts from 'typescript'

const sources = import.meta.glob<string>('../**/*.{ts,tsx}', { eager: true, query: '?raw', import: 'default' })
const locales = import.meta.glob<Record<string, string>>('./*/*.json', { eager: true, import: 'default' })
const code = Object.entries(sources).filter(([f]) => !/\.test\.|\/test\/|vite-env/.test(f))

const english: Record<string, string> = {}
for (const [path, words] of Object.entries(locales)) {
  const m = /\.\/en\/(.+)\.json$/.exec(path)
  if (m) for (const [k, v] of Object.entries(words)) english[`${m[1]}:${k}`] = v
}
const has = (key: string) => key in english || `${key}_other` in english

const shown = new Set(['label', 'title', 'text', 'name', 'placeholder', 'aria-label', 'alt', 'gone', 'stays', 'before', 'at'])
const isWords = (s: string) => /[A-Za-z]{3,}/.test(s) && !/^(https?:|\/)/.test(s.trim())

/** Text a person would read that is written straight into the code. */
function hardCoded(file: string, text: string): string[] {
  const src = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
  const found: string[] = []
  const visit = (n: ts.Node) => {
    const at = () => `${file}:${src.getLineAndCharacterOfPosition(n.getStart()).line + 1}`
    // Commands to type on the server are the same in every language.
    const command = ts.isJsxText(n) && ts.isJsxElement(n.parent) && n.parent.openingElement.tagName.getText() === 'code'
    if (ts.isJsxText(n) && isWords(n.text) && !command) found.push(`${at()} ${n.text.trim()}`)
    if (ts.isJsxAttribute(n) && shown.has(n.name.getText()) && n.initializer && ts.isStringLiteral(n.initializer) && isWords(n.initializer.text))
      found.push(`${at()} ${n.initializer.text}`)
    if (ts.isStringLiteral(n) && /^[A-Z][a-z']+ [a-z]+/.test(n.text)) found.push(`${at()} ${n.text}`)
    ts.forEachChild(n, visit)
  }
  visit(src)
  return found
}

test('no words are written into the code', () => {
  expect(code.length).toBeGreaterThan(10)
  expect(code.flatMap(([f, text]) => hardCoded(f, text)).join('\n')).toBe('')
  expect(hardCoded('x.tsx', '<p>Hello you</p>')).toHaveLength(1)
})

test('every key used in the code exists, and every key is used', () => {
  const all = code.map(([, text]) => text).join('\n')
  const areas = new Set(Object.keys(english).map((k) => k.split(':')[0]))
  const used = new Set([...all.matchAll(/['"`]([a-z]\w*:\w+)['"`]/gi)].map((m) => m[1]!).filter((k) => areas.has(k.split(':')[0])))
  expect([...used].filter((k) => !has(k))).toEqual([])
  // Keys that end in a code, such as `today:step_${key}`.
  const families = [...all.matchAll(/`([a-z]\w*:\w+_)\$\{/gi)].map((m) => m[1]!)
  // A Go test compares errors and activity with the codes in the service.
  const plain = Object.keys(english)
    .filter((k) => !/^(errors|activity):/.test(k))
    .map((k) => k.replace(/_(one|other)$/, ''))
  expect(plain.filter((k) => !used.has(k) && !families.some((f) => k.startsWith(f)))).toEqual([])
})

test('error codes made by the web app have words', () => {
  const codes = code.flatMap(([, text]) => [...text.matchAll(/(?:new ApiError\(|error=|return new ApiError\(code \|\| )['"](\w+)['"]/g)].map((m) => m[1]!))
  expect(codes.length).toBeGreaterThan(5)
  expect(codes.filter((c) => !has(`errors:${c}`))).toEqual([])
})

test('other languages have no unknown keys and keep the values', () => {
  const values = (s: string) => [...s.matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]).sort().join()
  const wrong: string[] = []
  for (const [path, words] of Object.entries(locales)) {
    const [, lang, area] = /\.\/(.+)\/(.+)\.json$/.exec(path) ?? []
    if (lang === 'en') continue
    for (const [k, v] of Object.entries(words)) {
      const en = english[`${area}:${k}`] ?? english[`${area}:${k.replace(/_\w+$/, '_other')}`]
      if (!en || values(en) !== values(v)) wrong.push(`${lang} ${area}:${k}`)
    }
  }
  expect(wrong).toEqual([])
})
