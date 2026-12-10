---
id: 0004
title: Cast options download counts don't update live
status: resolved
symptom: the downloaded segment counts in the phone's Cast options stayed still
state_items: [S012, S019]
tags: [mobile, downloads]
created: 2026-11-24
updated: 2026-11-24
---

User, 2026-11-24, screenshot of Cast options: the downloaded segment counts do not update live.

Cause: the phone's download follower stopped polling after one failed read, and every status read
on the instance probed the site and could drop the cache on a failed probe. Fix: `trackDownload`
keeps following after an error (a28a635); GET status only reads the stored extraction (6c9bc81).
