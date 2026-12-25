# Airtime

A free jumping coach on your own server. It measures jumps from slow-motion phone video, says how sure it is, and
calls a gain real only when it is. Safe training plans come next.

- **Start here:** [docs/getting-started.md](docs/getting-started.md) (there is no published version yet)
- Where things stand: [docs/PROGRESS.md](docs/PROGRESS.md)
- Why it is built this way: [docs/decisions.md](docs/decisions.md)
- Publishing a version: [docs/releasing.md](docs/releasing.md)

Airtime measures jumps. It is not medical care. If something hurts, stop, and see a doctor or physiotherapist.

**For developers:** Go, Node 22 and FFmpeg. `npm --prefix web ci`, then `make web build`, then
`AIRTIME_DATA=./data ./bin/airtime serve`. `make check` runs the quick checks.

Licence: AGPL-3.0-or-later
