The cache is `frog-cast/media` in the user's cache folder (`~/.cache` on Linux, `~/Library/Caches` on macOS). Films
stay until the user deletes them. Only the setting Delete Unused Films, off by default, removes one by age: when its
folder was neither cast from nor written to for the chosen days (`folders.Usage`; a cast touches the folder), and it is
not being cast or downloaded. Each folder is also the only record of its film: the list of films is read from here.

- {hash}/
  - (R) extraction.json
    - SiteURL
    - URL: hls URL
    - Title
    - BaseURL: hls Base URL
    - Subtitles
      - Language
      - URL
      - Type
    - Cookies
    - Headers
  - (R) map.json: Holds original track URLs (by index)
  - playlist.m3u8: Local Manifest HLS
  - (R) playlist_raw.m3u8: Original Manifest HLS
  - video|audio\_{index}/
    - (R) map.json: Holds original segment URLs (by index)
    - (R) segment\_{index}\_raw.ts (original)
    - segment\_{index}.ts (transcoded)
    - segment\_{index}.ts.json (transcode metadata)
    - playlist.m3u8: Local Track HLS
    - playlist_old.m3u8: playlist_raw.m3u8 of links that ran out, until the new one is compared with it
    - (R) playlist_raw.m3u8: Original Track HLS
  - sent/: subtitle files a controller sent
