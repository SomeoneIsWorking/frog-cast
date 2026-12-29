---
id: 0008
title: Sleep inhibitor Refresh kills its helper at once, leaves it a zombie and can dereference nil
status: resolved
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

Cause: `pkg/inhibitor/inhibitor.go:Refresh`, called for every media request, started a helper, killed
it at once and never waited for it, so sleep was never off and each request left a zombie.

Fix: `Inhibitor` runs one helper (`systemd-inhibit ... cat`, `caffeinate -i cat` on macOS) and each
media request extends its lease to 10 minutes. When the lease runs out the helper's stdin is closed
and it ends; it ends with the daemon too. A goroutine waits for every helper, so one that dies is
reaped and the next request starts another. A cast paused for longer than the lease lets the machine
sleep. The `xdg-screensaver` and PowerShell fallbacks are gone: they inhibited nothing.

`TestManyRefreshesHoldOneInhibitorAndLeaveNoChild` runs the shipping code against logind: 500
refreshes leave one child that logind lists as a sleep block, and none once the lease ends.

Other processes the daemon starts: ffmpeg and ffprobe are always waited for; the macOS `dns-sd` helper
is one per server and reaped in `stopMDNS`; `App.OpenMediaFolder` never waited for `open`, now it does.
