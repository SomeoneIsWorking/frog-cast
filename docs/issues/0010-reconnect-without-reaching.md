---
id: 0010
title: Reconnect opens the instance's screens without reaching it
status: resolved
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

Cause: `cmd/mobile/connect.go:connect` called `session.go:openSession`, which showed the session
screens (header CONNECTED) at once and only then asked the instance for `/state` in the background,
reporting a failure over screens already claiming a connection. Fix: `connect` asks `/state` first,
shows "Connecting to …" on the Connect screen, and opens the session with that state only when it
answers; otherwise Connect says the instance doesn't answer or why it refused
(`TestReconnectNeedsTheInstanceToAnswer`).
