---
id: 0007
title: Mobile modals as bottom sheets that close on an outside tap
status: done
created: 2026-11-24
---

User, 2026-11-24: some mobile modals need a design update and must close on a tap outside them.

Every dialog in `cmd/mobile` goes through `sheet.go`: a card along the bottom over a dimmed screen,
closed by its buttons, a tap outside or Back (677bd9b). Installed on the user's phone (VKJ-NX9).
