---
id: 0008
title: Sleep inhibitor Refresh kills its helper at once, leaves it a zombie and can dereference nil
status: open
symptom: zombie systemd-inhibit processes pile up under frog-cast serve; pkg/inhibitor Refresh ends the helper it just started; a failed start leaves a nil process that Refresh dereferences
state_items: [S018]
tags: [inhibitor]
created: 2026-11-24
updated: 2026-12-29
---

Found reading `pkg/inhibitor` on 2026-11-24, not reproduced in the product yet. Next: reproduce by
starting a cast on the service and checking whether the machine's sleep inhibit holds.

2026-12-27, Linux desktop, reported by the user, who wants it looked into: `frog-cast serve` had 1,959 zombie
`systemd-inhibit` children after 34 hours, with no client connected when it was looked at. `Refresh` kills the helper
and never calls `Wait`, so each call leaves one. Restarting the service cleared them; the code is unchanged, so
they come back.

A fix has to reap every helper, and hold the inhibit for as long as a cast needs it instead of killing it at once.

2026-12-29, Linux desktop: the user asked for this fix again; the zombies still pile up.
