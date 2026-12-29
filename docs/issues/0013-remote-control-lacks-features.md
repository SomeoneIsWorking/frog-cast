---
id: 0013
title: The desktop app shows less for another instance than for its own machine
status: resolved
symptom: "Desktop app as a remote: the Fedora instance's cast history is not visible on the Mac"
state_items: [S006]
tags: [remote, desktop, history]
created: 2026-12-29
updated: 2026-12-30
---

Reported 2026-12-29 (Mac, desktop app attached to the Fedora instance): used as a remote, the app
misses features it has for its own machine. The example given is the cast history of the Fedora
instance. Everything shown for this machine is to be there for another instance too.

Added 2026-12-29 (Mac): casting a web page URL through another instance seems impossible; only files
appear to work. URLs have to be castable there too, first of all from the Mac. This and the cast
history come before the rest.

## Cause

The code could read another instance's history since ea405af, but the desktop's pages did not lead there:

- `App.vue` hid the history and the web page box until a cast device of this machine was chosen, and the
  instance picker was only inside the Library page.
- `stores/cast.ts` sent a web page to another instance only while that instance was already casting;
  otherwise it was opened here.
- The player bar found another instance's cast only at startup, and the translation window, subtitle files
  and most settings always acted on this machine.

The Mac's copy was also old: built 2026-11-16, two days before ea405af, so it had no history reading at all.

## Fix

One instance picker in the header decides what the whole app shows and casts from, and web pages go through
that instance (`docs/REMOTE_PARITY_PLAN.md`, Phase 9, with what stays out of reach on purpose).

Seen with two instances on the Fedora PC, on a network of their own without a TV: a page the second instance
refused was extracted by the first with the Chromium code the Mac uses, sent, cast and listed in the second's
history. On the Mac, 78f0c1b is installed and its code reads the Fedora instance's history (2026-12-30). Not seen:
the Mac's window, and a site that ties its links to the address that opened the page.
