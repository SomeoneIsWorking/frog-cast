---
id: 0009
title: Opening a web page times out instead of opening the phone's WebView
status: resolved
symptom: "Open on a filmmakinesi.to episode page shows Something went wrong: GET /track-info ... Client.Timeout exceeded while awaiting headers; no WebView opens"
state_items: [S010, S019]
tags: [mobile, webextract, remote-api]
created: 2026-12-09
updated: 2026-12-09
---

User, 2026-12-09, phone VKJ-NX9: opening a page on the phone shows no WebView.

Seen on the phone: Web page › Open on
`https://filmmakinesi.to/dizi/yuzuklerin-efendisi-guc-yuzukleri-izle-2022-fm6y47/sezon-3/bolum-6/`
shows "Something went wrong" with `GET http://192.168.1.107:9999/track-info?id=<page>: context deadline
exceeded (Client.Timeout exceeded while awaiting headers)`. Expected: the instance answers 409 for a
page it can't extract and the page opens in the phone's WebView.

Cause: the phone's Wi-Fi was off when Open was tapped (the user, 2026-12-09, found the phone's
Wi-Fi had been off without noticing; its Wi-Fi network came up at 13:49:11 local), so the request to the instance's
LAN address went out over mobile data and never got an answer. The instance answers the same request with 409 in 31 ms, and the same tap on the phone
a minute later opened the page in the WebView. No product defect; the error text is Go's raw timeout.
