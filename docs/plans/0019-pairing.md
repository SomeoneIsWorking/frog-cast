---
id: 0019
title: Pair a device once before it may control an instance
status: done
created: 2026-12-30
---

Asked for by the user 2026-12-30 (Fedora PC), after hearing that anyone on the home network can control an instance and
would be able to delete library files (issue 0018): a device pairs once and the host allows it. A fingerprint for
pairing was considered the same day and dropped by the user as excessive.

- An unpaired phone or desktop can only find an instance and ask to pair.
- The host shows which device asks, with Allow and Deny: in the desktop app's window, or as a desktop notification
  when the instance has no window. `frog-cast pair` does the same in a terminal, lists the paired devices and
  removes one.
- Pairing replaces the optional token. The media port stays open, since a Chromecast cannot pair.
- Deleting from the library (issue 0018) comes after this.

## Progress

Built 2026-12-30: `docs/REMOTE_PARITY_PLAN.md`, Pairing. Seen with two instances on one machine (the notification
answered on a message bus of its own) and in the desktop's dialog. The user's phone is paired and gets the history with
its key. The Mac is paired too, from its terminal
(`frog-cast pair --with`). Neither app has been seen on its own screen since.
