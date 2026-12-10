---
id: 0005
title: Recast when the TV drops the session
status: done
created: 2026-11-24
---

User, 2026-11-24: a recast button is needed for when the TV goes to sleep after being paused too long.

`App.Recast` (control action `recast`) casts the last media to the last device with the same
choices at the last position (6c9bc81); the phone shows Recast on Playing and a "Last cast" card once
the TV ends the session (a28a635). The position is kept when the session drops mid-playback too (0006).
