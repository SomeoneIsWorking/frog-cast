---
id: 0016
title: List every downloaded film, with cast, continue and delete
status: in-progress
created: 2026-12-29
---

Asked for 2026-12-29 (Fedora PC): a film that was downloaded but never cast appears nowhere, so it
cannot be cast; after a restart it is only a folder in the cache.

- Every downloaded film is listed, complete or partial, with title, size and state.
- The list survives a restart. Its source is the film's own folder (`extraction.json`,
  `download.json`), not a second record.
- Each film can be cast, continued or deleted by itself from the list.
- On this machine and on another instance, the phone app included.
- It goes with automatic deletion (plan 0014): what is kept has to be visible to decide what goes.

The user met this with a film of their own, which was lost with the old cache in `/tmp`.
