# Decisions

Important choices and the reasons for them. Newest last.

## D1. Licence: AGPL-3.0-or-later
Same as Hearthkeep, so its code can be reused. Approved on 25 December 2026.

## D2. No backup feature
The owner asked for no backups. There is no backup or restore command, and the status page does not
mention backups. An update may keep one temporary copy of the database, so a failed update can be undone.
It is deleted once the new version works. Approved on 25 December 2026.

## D3. No personal details in the repository
Answers about age, injuries, schedule and equipment stay out of these files. They are entered in the app
and stay on the owner's server. Real videos are never committed.

## D4. Go and React, not Python and HTMX
Hearthkeep already has the login, installer, updates and undo in Go, and offline logging needs a real app on the
phone. Automatic detection is easier in Python, so it may become a separate, optional part. Approved on
25 December 2026.

## D5. No height until the true speed of a clip is known
Phones may save slow motion eight times slower than real life, and nothing in the file proves which. Each kind
of recording (size, frame rate, even or uneven frames) gets one stopwatch check, which then counts for every
clip of that kind. Only ratios that phones use (1, 1/2, 1/4, 1/5, 1/8 and so on) are accepted.

## D6. The error comes from the real frames
The feet left the ground somewhere between the marked frame and the one before it, and the same goes for the
landing. The app shows the lowest and highest height that fit. A gain counts only when it is larger than that
error and larger than 7%, the normal day-to-day change in adolescents (see `training-sources.md`).

## D7. Frames are cut out on the server
Browsers do not promise to stop at an exact frame. FFmpeg cuts out up to 400 frames as pictures, each checked
against its time in the file. They are a temporary cache.

## D8. Videos are cleaned before use
Only the picture is kept. Sound, location, device name and other extra data are removed, and the original is
deleted.

## D9. Private by design
The app listens on its own machine only, and Tailscale passes visitors on. Visitors with an internet address
are refused in the code as well. The header that marks Tailscale Funnel visitors is `UNVERIFIED`.

## Outside tools

| Tool | Licence | Use |
|---|---|---|
| Go, `golang.org/x/crypto` | BSD-3-Clause | Language, password hashing |
| `pressly/goose` | MIT | Database steps |
| `modernc.org/sqlite` | BSD-3-Clause | Database |
| FFmpeg, from Debian | LGPL/GPL, run as a separate program | Video |
| Parts of Hearthkeep | AGPL-3.0 | Login, database start-up |

Measured on the build machine with a generated 4-second 1080p clip at 240 fps: FFmpeg used at most 80 MB of
memory and Airtime 83 MB. 400 frame pictures took 11 MB and 1.8 seconds. Real clips on the owner's machine
still have to be measured.
