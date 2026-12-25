# Publishing a version

## Once: make the signing key

The key proves that a version really comes from you. It has two halves. The **secret half** makes signatures and is
only for you. The **public half** checks them and may be seen by everyone.

**Never paste the secret half into a chat, and never show it in a screenshot.** Whoever has it can make fake
versions that Airtime trusts.

1. On your server, open the terminal and make the key:

   ```bash
   sudo apt install -y minisign && minisign -G -W -p ~/airtime.pub -s ~/airtime.key
   ```

2. Show the secret half:

   ```bash
   cat ~/airtime.key
   ```

3. In your browser, open
   [the page for a new secret](https://github.com/Azzzooiho/Airtime/settings/secrets/actions/new). In **Name**, type
   `MINISIGN_SECRET_KEY`. In **Secret**, paste both lines from step 2. Press **Add secret**.
4. Save the same two lines in your password manager. If you lose them, installed copies of Airtime can no longer
   update by themselves.
5. Show the public half, and send that to Claude. This half is safe to share:

   ```bash
   cat ~/airtime.pub
   ```

6. Remove the secret half from the server:

   ```bash
   shred -u ~/airtime.key
   ```

For whoever adds the public half: it goes in `internal/release/signing.pub` (both lines) and in `SIGNING_KEYS` in
`packaging/install.sh` (the second line). A test keeps the two the same.

## Each time

1. The changes are on `main`, and `CHANGELOG.md` has a section for the version, such as `## [0.1.0] - 2026-12-31`.
2. Open [the Release page](https://github.com/Azzzooiho/Airtime/actions/workflows/release.yml) and press
   **Run workflow**.
3. Type the version, such as `0.1.0`, and press the green **Run workflow** button.
4. It runs every check, builds, signs and publishes. This takes about 10 minutes. If anything fails, nothing is
   published.

A version with a dash, such as `0.2.0-rc.1`, is a test version. Airtime offers it only to people who turned test
versions on.

## Replacing the key

1. Make a second key, and add its public half as a **second** key in both files. Keep signing with the old one.
2. Publish a version, and let every installed Airtime update to it.
3. Put the new key first in `signing.pub`, change the secret on GitHub, and publish again.
4. Remove the old key in a later version.
