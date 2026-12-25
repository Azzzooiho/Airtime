# Progress

**Status:** Milestone 1, foundations and measuring. Built, tested and merged; waiting for a real clip and the
signing key.

## Done
- Research, with gaps listed in `training-sources.md`
- The service: first account, login, two-step login, upload, cleaning, frame times and pictures, stopwatch check,
  jump height with error, reach test, separate histories, export
- The pages in the Court look: Today, Progress, Measure with the frame viewer, Settings, search
- Installer, package, private address, signed updates with automatic undo, release button
- Guides: `getting-started.md`, `releasing.md`

## Next
1. The owner makes the signing key
2. A real stopwatch clip and a few jumps from the owner's phone
3. Release 0.1.0
4. Before Milestone 2: confirm the "Summary" numbers in `training-sources.md`, then ask approval for the limits

## Approvals given
- Overall plan, including Go and React (25 December 2026)
- AGPL-3.0-or-later licence
- No backup feature; one temporary database copy during updates
- Visual direction: B, Court (25 December 2026)
- Merging Milestone 1, and the name Airtime (25 December 2026)

## Approvals pending
- End of Milestone 1, after a real clip
- Training limits (before Milestone 2)

## Known problems
- Nothing has been tested with a real phone video yet, only with generated clips.
- The private address was tested with a stand-in for Tailscale, not with the real one.
- Most sports-science papers could not be opened in full. Their numbers are marked "Summary" in
  `training-sources.md` and must be confirmed before the training limits are final.
- 240 fps slow motion on the owner's phone is `UNVERIFIED`.
