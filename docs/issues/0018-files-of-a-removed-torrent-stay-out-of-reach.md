---
id: 0018
title: Files kept from a removed torrent cannot be deleted remotely
status: open
symptom: "A torrent removed with its files kept leaves the film on the instance's disk with no way to delete it from the app"
state_items: [S005, S016]
tags: [torrents, library, remote]
created: 2026-12-30
updated: 2026-12-30
---

Pointed out 2026-12-30 (Fedora PC) about plan 0017: once the torrent is gone, its film stays and nothing in the app
can remove it from another device.

- No route or button deletes a library file; only `DELETE /torrents` with `files=true` does.
- A film that is a single file straight in the library folder is not listed either: `scanLibraryRoot`
  (`library.go`) skips everything that is not a folder, so after the torrent is gone the film is not even seen.

Proposed: list those films in the library, and delete an episode, season, show or film from the library on the
desktop and the phone, only inside the library folder and never one being cast.
