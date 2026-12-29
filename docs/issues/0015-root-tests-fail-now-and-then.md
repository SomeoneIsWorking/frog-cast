---
id: 0015
title: The root package's tests fail now and then
status: resolved
symptom: "go test . failed once in five runs; which test is not known"
state_items: [S006]
tags: [tests]
created: 2026-12-29
updated: 2026-12-30
---

Seen 2026-12-29 (Fedora PC): one of five runs of the root package's tests failed.

## Cause

`pkg/remote/track_manager.go` and `read_ahead.go` changed a download's state and segment list without a lock,
and `StopAndClear` did not wait for a segment still arriving: it was written after the cache was cleared. That
is a fault of the product, and `TestDownloadsHistoryAndCacheEndpoints`, which clears the cache during a
download, hit it when the timing fell that way. Under the race detector the old code failed that test and
`TestDownloadFetchesAPageTrack` in every one of 8 rounds. The name of the test that failed on 2026-12-29 was
not kept, so that it was this one is inferred.

## Fix

The state is guarded by one lock, and a segment that arrives after its track was cleared or deleted is
dropped. `TestClearingTheCacheMidDownloadLeavesNothing` holds a segment back across the clear. 80 runs of the
root tests under the race detector pass.
