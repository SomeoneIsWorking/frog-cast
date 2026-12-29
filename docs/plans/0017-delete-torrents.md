---
id: 0017
title: Delete a torrent from the app
status: done
created: 2026-12-30
---

Asked for 2026-12-30 (Fedora PC): deleting a single torrent from the app is welcome, beside deleting a single
film, which is there (plan 0016).

- Desktop and phone, on the chosen instance, from the list of torrents.
- The question before it offers both: remove the torrent and keep its files, or delete the files too.

## As built

`DELETE /torrents` on the instance, over qBittorrent's own delete; the bin in the desktop's Downloads panel and a tap
on the torrent in the phone's Downloads tab. A torrent whose file is being cast keeps its files. This computer's
own torrents are not listed on the desktop, so they are deleted from another instance or the phone. Checked against
a stand-in for qBittorrent and in renders of both dialogs; not yet on a real torrent.
