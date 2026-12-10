---
id: 0010
title: Reconnect opens the instance's screens without reaching it
status: investigating
symptom: "with the phone's Wi-Fi off, Reconnect to fedora opened the session and showed CONNECTED · fedora"
state_items: [S019]
tags: [mobile, connect]
created: 2026-12-09
updated: 2026-12-09
---

User, 2026-12-09, phone VKJ-NX9, after Wi-Fi had been off: Reconnect to fedora should not have succeeded at all.

Observed: Reconnect to fedora on the Connect screen opened the session (header CONNECTED · FROG CAST,
fedora) although the phone could not reach 192.168.1.107. Expected: Reconnect only opens the session
once the instance answers, and otherwise says it can't be reached.
