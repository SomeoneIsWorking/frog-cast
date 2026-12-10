---
id: 0006
title: Recast after a mid-playback drop starts from the TV's last report
status: resolved
symptom: after the TV closes the session while playing, Recast starts minutes earlier than where the film was
state_items: [S008]
tags: [cast, recast]
created: 2026-11-24
updated: 2026-11-24
---

Found while answering the user's question, 2026-11-24, whether recast keeps the playback position.

Cause: `app.go:handleChromecastMessage` set STOPPED on CLOSE without keeping the extrapolated
position, and the TV only reports position on changes. Fix: CLOSE stores `extrapolatedPosition()`
first (86f923c); `TestRecastAfterTheTVClosedTheSessionWhilePlaying` covers it.
