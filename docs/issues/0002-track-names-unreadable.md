---
id: 0002
title: Audio and subtitle tracks show as Track N or URL tokens
status: resolved
symptom: the phone's Tracks sheet listed Track 1 and URL tokens instead of languages
state_items: [S004, S013]
tags: [subtitles, hls, mobile]
created: 2026-11-24
updated: 2026-11-24
---

User, 2026-11-24, phone screenshot of the Tracks sheet: the track languages cannot be told apart there; the sheet should make them readable.

Cause: HLS audio tracks were labelled by index, ignoring EXT-X-MEDIA NAME and LANGUAGE, and page
subtitles were named after tokens in their URLs. Fix: `hls.AudioTrack.Label()` reads NAME/LANGUAGE
(4d4c751); page subtitles are named at display time by detecting the language of the stored VTT
(`remote.PageSubtitleNames`, whatlanggo on a 2000-byte sample), which also covers pages cached
before the naming (d4bfdcd). Seen on the phone: Turkish / Original Audio.
