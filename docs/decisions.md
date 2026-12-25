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
