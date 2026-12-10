---
id: 0001
title: Run as a headless systemd user service on Fedora
status: done
created: 2026-11-24
---

User, 2026-11-24 (relayed by the Mac coordinator): wails-cast is to run as a user service on Fedora so it can be used remotely.

`frog-cast serve` runs without a window; `tools/install_service.py` builds, installs and restarts
`packaging/systemd/frog-cast.service` (user unit, linger on). Landed in 0d524a3, 51d40d8, 44cd694.
The user cast to the TV through it from the Mac. State: S018.
