---
id: 0012
title: A remote stream's audio drifts from its picture on the TV
status: open
symptom: "Bolt (filmmakinesi) on the TV, half an hour in: audio about half a second off the picture"
state_items: [S002, S010]
tags: [remote, hls, sync]
created: 2026-12-21
updated: 2026-12-29
---

Reported 2026-12-21 (Fedora PC, casting to the TV at 192.168.1.100): a remote HLS film with
separate audio and video playlists played with its audio noticeably out of sync, about half a
second, after half an hour.

Cause: `RemoteHandler.ServeTrackPlaylist` (`pkg/stream/remote.go`) gave each served segment a
`PROGRAM-DATE-TIME` summed from the source's declared durations, from a `time.Now()` taken per
playlist request. The receiver lines the tracks up by those date-times. This source's video
playlist declares each segment about 3 ms short of its media (150 frames at 23.976 fps,
6.256 s, declared 6.253 s), so the video's declared timeline fell behind its timestamps: 1.48 s
off at segment 0, 1.68 s at segment 59, 2.14 s at segment 200, while the audio stayed a steady
1.47 s off. Audio and video drifted apart by about 0.47 ms per second of play. Transcoding adds
only a constant 40 ms (video 1.419 s, audio 1.379 s mux shift).

Fix: segments are placed at their media start time, read from the downloaded segment's PES
timestamps (`pkg/mpegts.StartTime`, cached by `TrackManager.SegmentStart`), on one epoch shared
by every track; each `EXTINF` becomes the gap to the next segment's start. A segment not yet
downloaded is placed from its neighbours' declared durations. Served after the fix, video segment
200 sits at 1401.995 s from audio segment 0, its measured media start (was 1401.330 s).

Recast at 38:20 on the TV. The player confirmed 2026-12-21 that the offset is now much smaller,
perhaps the constant 40 ms the transcode adds, and that this is acceptable.

Left, optional: the remote transcode's mux shift differs by 40 ms between tracks (video 1.419 s,
audio 1.379 s, from `-copyts` with ffmpeg's mpegts mux delay and the AAC encoder's priming).
Removing it is not required.

Reopened 2026-12-29 (Fedora PC): the user wants the desync fix to hold for every re-encoded film, not
only for the one it was made on. It does not yet: a start time is read only from a segment already
downloaded, and the receiver asks for the playlists once, when the cast starts. The film of
2026-12-21 was fully downloaded by then; a film cast fresh is still placed by its declared durations
and drifts as before. Fragmented MP4 sources are never measured at all.

Fix, 2026-12-29: `TrackManager.MeasureTimeline` (`pkg/remote/timeline.go`) downloads a track's first,
middle and last segments before the playlist is served, and places the segments between measured ones
by spreading the difference evenly over them. Fragmented MP4 is measured with ffprobe. If one of the
two tracks cannot be measured, both start at zero instead of on different clocks. The timeline is
settled once per cast. A segment whose clock jumps (a spliced advert) falls back to declared durations.

`pkg/stream/sync_test.go` casts a flash-and-beep film through the shipping re-encode, places the served
segments as the receiver does and measures sound against picture: local files, and remote films with
nothing downloaded whose video playlist is 0.1 s short per segment, as MPEG-TS and fragmented MP4, at
23.976, 25, 29.97 and 60 fps, asked for last to first. Before the fix a fresh film was 743 ms off after
32 s; now at most 23 ms, of which 21 ms is the AAC encoder's constant priming. Local files, re-encoded
from one file with the 2026-06-21 fix (18512a5), are within 18 ms. The test refuses more than 45 ms.

Open until a film cast fresh has been heard in sync on the TV.
