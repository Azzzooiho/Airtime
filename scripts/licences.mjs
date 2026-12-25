// SPDX-License-Identifier: AGPL-3.0-or-later
// Collects the licence of everything that ships inside Airtime into
// dist/third-party.txt, and fails on one that is not known to be free and
// compatible with the AGPL.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const sh = (cmd, args, cwd = root) => execFileSync(cmd, args, { cwd, encoding: 'utf8' }).trim().split('\n').filter(Boolean)
const parts = []

const mods = sh('go', ['list', '-deps', '-f', '{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}', './cmd/...'])
for (const line of new Set(mods)) {
  const [name, version, dir] = line.split('\t')
  parts.push({ name, version, dir })
}
parts.push({ name: 'Go standard library', version: sh('go', ['env', 'GOVERSION'])[0], dir: sh('go', ['env', 'GOROOT'])[0] })
for (const dir of sh('npm', ['ls', '--omit=dev', '--all', '--parseable'], join(root, 'web')).slice(1)) {
  if (!existsSync(join(dir, 'package.json'))) continue // a marker for the Go tools, not a package
  const p = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  parts.push({ name: p.name, version: p.version, dir, says: p.license })
}

const known = [
  ['Apache-2.0', /Apache License\s+Version 2\.0/],
  ['OFL-1.1', /SIL OPEN FONT LICENSE Version 1\.1/i],
  ['MIT', /Permission is hereby granted, free of charge/],
  ['BSD', /Redistribution and use in source and binary forms/],
  ['ISC', /Permission to use, copy, modify, and(\/or)? distribute this software/],
]
let out = 'Airtime contains these free programs and fonts. FFmpeg is separate, and comes from Debian.\n'
const bad = []
for (const p of parts) {
  const files = existsSync(p.dir) ? readdirSync(p.dir).filter((f) => /^(licen[cs]e|copying|notice)/i.test(f)) : []
  const text = files.map((f) => readFileSync(join(p.dir, f), 'utf8').trim()).join('\n\n')
  // Some npm packages name their licence without including its text.
  const kind = known.find(([, re]) => re.test(text))?.[0] ?? (!text && ['MIT', 'Apache-2.0', 'ISC', 'OFL-1.1'].includes(p.says) ? p.says : null)
  if (!kind) bad.push(`${p.name} ${p.version}: ${p.says ?? 'unknown licence'} (${files.join(', ') || 'no licence file'})`)
  console.log(`${kind ?? '???'}\t${p.name} ${p.version}`)
  out += `\n${'='.repeat(72)}\n${p.name} ${p.version} (${kind})\n\n${text}\n`
}
if (bad.length) {
  console.error('\nNot known to be free:\n' + bad.join('\n'))
  process.exit(1)
}
mkdirSync(join(root, 'dist'), { recursive: true })
writeFileSync(join(root, 'dist/third-party.txt'), out)
