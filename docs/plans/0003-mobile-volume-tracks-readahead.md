---
id: 0003
title: Volume steps, active tracks and downloads on Playing, read-ahead
status: done
created: 2026-11-24
---

User, 2026-11-24: the mobile app could use volume up and down buttons, since the TV's volume runs from 1 to 100 and is used around 7 or 8, which is hard to set with a slider in portrait; the Playing tab could show the active tracks and the download; and, separately, downloading a little ahead could help prevent stalls

- Volume − / + in 1-notch steps, sent one request at a time (a28a635).
- Playing tab card with video, quality, audio and subtitles, and the page's download bars (a28a635).
- The instance reads 120 s ahead of the TV's segment requests, deduplicating concurrent fetches (d0f41c3).
