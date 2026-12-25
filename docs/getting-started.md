# Getting started

From nothing to your first measured jump. It takes about 20 minutes.

**You need**
- A computer or virtual machine with Debian 12 or 13 that stays on. The one that runs Hearthkeep is fine.
- [Tailscale](https://tailscale.com) on that machine and on your phone. It is free for personal use.
- A phone that films in slow motion.

**About the grey boxes:** each one is a command for the *terminal* of the server, the black window with text.
Copy it, paste it there, and press Enter. If it asks for your password, type it. Nothing shows while you type.

## 1. Install Airtime

1. Open the terminal of the server.
2. Install two small tools that the installer needs. If this says `sudo: command not found`, first type `su -` and
   your administrator password, and type the command again without the word `sudo`.

   ```bash
   sudo apt update && sudo apt install -y curl sudo
   ```

3. Install Airtime. It checks the machine first, and changes nothing if something is wrong.

   ```bash
   curl -fsSL https://raw.githubusercontent.com/Azzzooiho/Airtime/main/packaging/install.sh | sudo bash
   ```

4. At the end you see a **setup code**. Keep the window open; you need the code in part 3.

## 2. Give it an address for your phone

If the installer already showed an address that starts with `https://`, skip this part.

```bash
sudo airtime-connect
```

It shows an address like `https://my-server.tail1234.ts.net:8460`. Only devices in your own Tailscale network can
open it. The name of the machine does go on a public list of certificates, so don't use your real name for it.

## 3. Make your account

1. On your phone, switch Tailscale on and open the address.
2. Type the setup code, choose a name, and choose a password of at least 10 characters.
3. Put Airtime on your home screen: **Settings**, **This device**, **Airtime as an app**.
4. Turn on two-step login: **Settings**, **Account**. You need a free authenticator app.

## 4. Teach Airtime the speed of your camera

Phones save slow motion slower than real life, and don't say how much. You find out once for each camera setting.

1. Open a stopwatch on another screen and start it.
2. Film it for about 10 seconds in **Slow motion**. On a Samsung phone, don't use **Super slow-mo**: it can add
   pictures that never happened.
3. In Airtime, open **Measure** and send the clip.
4. Choose **Check the speed with this clip**, and type what the stopwatch shows at two moments.

## 5. Measure a jump

1. Put the phone on something steady at knee height, about 3 metres to your side. Your feet and the floor must
   stay in the picture.
2. Film the jump with the same camera setting. Land with your legs as straight as when you left the floor, then
   bend them.
3. Send the clip in **Measure**, and slide to the moment you are in the air.
4. Mark the first frame where **both feet are off the floor**, and the first frame where **a foot touches again**.
5. Choose the kind of jump, and save.

**If something hurts, don't jump.** Pain in a knee, shin, heel or Achilles needs a doctor or physiotherapist, not
an app.

## Later

**Update.** In Airtime: **Settings**, **About and updates**, **Update now**. If a new version does not start, the
old one comes back by itself. Running the install command from part 1 again also updates.

**See the setup code again**

```bash
sudo airtime setup-code
```

**You forgot your password.** This also turns two-step login off.

```bash
sudo airtime reset-password
```

**Something is wrong.** This shows what Airtime last wrote down.

```bash
sudo journalctl -u airtime -n 50
```

**Remove Airtime, but keep your jumps and videos**

```bash
sudo airtime-uninstall
```

**Remove Airtime and everything in it.** There is no way back, and it asks you first.

```bash
sudo airtime-uninstall --delete-data
```

**No backups.** Airtime makes none. If the disk of the server breaks, your history is gone. You can save your results
as tables in **Settings**, **Storage and export**, but Airtime cannot read them back in.
