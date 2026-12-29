---
id: 0014
title: Delete unused films automatically, as a choice
status: done
created: 2026-12-29
---

Asked for 2026-12-29 (Fedora PC): films are deleted by the user, never by the app on its own, but a
setting to have it done automatically is welcome.

- Setting: Off (default), 7, 14 or 30 days. A film neither cast nor downloaded into for that long
  is deleted.
- It works on the instance that holds the films, and can be set from another instance.
- A film being cast or downloaded is never deleted.

## As built

`deleteUnusedDays` in `castapi.InstanceSettings`, 0 by default; `films.go` looks every hour and when the
setting changes. Set from the desktop (Settings › Cache, for the chosen instance) or the phone (Manage). A film's
last use is its folder's newest time (`folders.Usage`). Seen on a second instance, set from the first: films 20
days old stayed at 30 days and went at 7.
