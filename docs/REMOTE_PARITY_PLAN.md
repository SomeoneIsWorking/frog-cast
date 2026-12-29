# Remote parity plan

**Goal:** a controller (the desktop app attached to another instance, or the
mobile app) can do everything to a running cast that the instance that started
it can: pause, seek, volume, **and** switch the audio track, video track or
quality, and the subtitle source. Local and remote go through the same UI and
the same backend calls, with the only difference being which instance receives
them.

Status: Phases 0–6 built (2026-11-17); manual TV checks pending.

## Where things stand

What works when the desktop app attaches to a cast on another instance (for
example the Mac attaching to fedora):

- It finds the cast on startup and shows it in the player bar ("via fedora").
- Pause, resume, seek, volume and stop are sent to that instance.
- Subtitle size, bold/italic and timing changes work (`POST /subtitle`).

What doesn't:

- **The attached app doesn't know what's playing.** `/state` (`PlaybackState`)
  reports title, position and volume, but not the chosen video track, audio
  track, quality or subtitle source.
- **No track info for the playing item.** Track and subtitle lists
  (`trackInfo`) are only loaded by `prepareEpisode()` before a cast starts, so
  an attached app has nothing to pick from.
- **No way to change tracks mid-playback, local or remote.** The only way to
  change the audio track, video track or quality today is to start a new cast
  from the Cast Options panel, which starts from 0:00
  (`LoadOptions.StartTime` is hard-coded to 0 in `CastToDevice`).
- The subtitle *source* can already change live on the server side
  (`UpdateSubtitleSettings` takes a `Path` and re-sends the VTT), but no UI
  offers it during playback.

## Phase 0: two bugs to fix first (small)

1. **Changing subtitle settings jumps the video back.** `UpdateSubtitleSettings`
   re-seeks to `playbackState.CurrentTime`, which is the last position the TV
   *reported* and can be minutes old. Use `extrapolatedPosition()` (added with
   the attach work) under `a.mu`.
2. **Restyling subtitles while attached turns them off.** An attached app has
   no `castOptions`, so `updateLiveSubtitleSettings` in `stores/cast.ts` sends
   `Path: "none"` with every style change. Fix: the app remembers the current
   cast's subtitle source (`App.subtitlePath`, set in `CastToDevice`), and an
   empty `Path` in an update means "keep the current source". The frontend
   sends `""` when it doesn't know the source.

## Phase 1: `/state` says what's playing

- Add the active selection to `PlaybackState` (both `castapi.PlaybackState` and
  the desktop one, which are the same type): `videoTrack`, `audioTrack`,
  `subtitlePath`, `quality`, plus subtitle style (`fontSize`, `bold`,
  `italic`, `delaySeconds`, `burnIn`).
- The `App` keeps the `StreamOptions` the current cast was started with, and
  updates them on every live change (subtitle update, track change).
- The local `playback:state` event carries the same fields, so the UI reads
  one shape everywhere.
- Older instances simply omit the fields; the client treats a missing
  selection as unknown and disables the track pickers.

## Phase 2: load track info for whatever is playing

- When the cast store attaches, or when `state.mediaPath` changes, call
  `RemoteTrackInfo(mediaPath)` (or `GetTrackDisplayInfo` locally) and fill
  `playingTrackInfo`. It is kept apart from `trackInfo`, which belongs to the
  Cast Options panel and may be showing a different item.
- The pickers read the current choice from `state.selection` (Phase 1), not
  from the controller's history, so they show what is actually playing.
- `/track-info` for web URLs goes through `RemoteManager.GetMedia`, which
  keeps the media in memory on the casting instance once it plays, so it
  doesn't re-extract (`TestTrackInfoForWebURLUsesCachedExtraction`).

## Phase 3: change tracks mid-playback

- **New backend call `App.ChangeTracks(opts)`**, exposed as
  `POST /tracks {videoTrack, audioTrack, quality, subtitlePath}`. It re-casts
  the same media to the same device with the new options, starting at the
  current position (extrapolated), then restores the paused/playing state.
  Volume is device-level and survives on its own.
  - Factor the handler-building half of `CastToDevice` out so both use it, and
    give `Load` a real `StartTime`.
  - Expect a 1–3 second reload on the TV. Acceptable; there's no seamless
    audio-switch path through the default receiver for transcoded HLS.
- **Subtitle source changes pick the cheaper path:**
  - external → external, or turning external subtitles on/off: live, through
    `UpdateSubtitleSettings` (no re-cast).
  - anything involving burn-in: through `ChangeTracks`, since the video has
    to be re-transcoded.
- `castapi.Client.ChangeTracks`, a Wails binding `RemoteChangeTracks`, and a
  `mediaService.changeTracks()` that routes local/remote like the other
  controls in `services/media.ts`.
- As built: `CastToDevice` and `ChangeTracks` share `startCast`
  (`prepareStream` builds the handler, `loadOnDevice` loads it at
  `StartTime`). A paused cast reloads paused through `LoadOptions.Paused` in
  our go-chromecast fork, so no Pause races the load. While the TV loads, the
  status is `LOADING`. The device's IDLE report for the media being replaced
  is ignored then, and messages from a replaced connection are dropped, so an
  attached controller doesn't see a stop mid-switch. The status turns
  `PLAYING`/`PAUSED` when the TV reports on the new media.

## Phase 4: UI

- A **Tracks** popover on the player bar, next to the subtitle and volume
  ones: video track/quality, audio track, subtitle source. It shows the current
  selection from `state` and applies changes via Phase 3.
- The same popover serves local casts, so the local app also gains mid-playback
  track switching.
- The mobile app (`cmd/mobile`) gets the same controls through `castapi`.
- As built: `TracksPopover.vue` applies each pick at once through
  `castStore.changeTracks`. The pickers stay disabled while the instance
  reports no `selection` or the tracks are loading. External subtitles offer
  only the files the casting instance knows about (the current one and the
  one beside the media), since a file picked on the controller doesn't exist
  over there. The mobile app has a Tracks dialog on its Now Playing screen.

## Phase 5: who owns subtitle preferences

Today, subtitle style is saved in the *controller's* settings, and the
per-episode timing offset lives in the controller's `localStorage` keyed by
media path. With several controllers that drifts.

Decision: **the casting instance owns everything about a running cast.** It
stores the per-episode timing offset with its history entry and applies it on
every cast, whichever device started it. A controller's own settings only
provide defaults for casts that controller starts.

As built: the offset lives in `HistoryItem.SubtitleDelaySeconds` on the
casting instance. `UpdateSubtitleSettings` saves it and `castWithStyle`
applies it, and the unused global `Settings.SubtitleDelaySeconds` is gone.
There was nothing to carry over from the old `localStorage` offsets: the
Linux app's WebKit data directory never held a localStorage database, so they
didn't outlive a restart. `/play` and `/play-url` take the starting controller's style
(`PlayOptions.Subtitle`: size, bold, italic, burn-in); without it the casting
instance uses its own settings. The subtitle popover and the mobile dialog
show the running cast's values from `state.selection`. A size change from
any controller now reaches the receiver through the casting instance, which
sends the receiver's `subtitleSize` message itself.

## Phase 6: send a web page to another instance

**Goal:** paste a site URL on the Mac and have fedora stream it to the TV, for
any site, scripted or not.

**Why the browser part stays on the sending side:** finding the stream
(extraction) needs a browser. For a site without a Lua script, that browser is
visible and waits for someone to click play. Today, `POST /play-url` makes the
*receiving* instance extract, so for an unscripted site the browser window
would open on fedora's screen, where nobody is looking. So the controller
extracts, in its own browser where the user can click play, and sends the
*result* to the server.

- **Controller side:** run `extractor.Extract(pageURL)` locally, exactly as a
  local cast does (scripted sites stay headless).
- **New endpoint `POST /extracted`** (first built as `/play-extracted`) with the extraction result: page
  URL, title, manifest URL, manifest body, headers, cookies, subtitles (URL,
  label and VTT content, since the server may not be able to fetch them
  itself), plus `deviceIp` and the play options.
- **Server side:** write the result into the same per-page cache that
  server-side extraction fills (`extraction.json` and `playlist.m3u8` under
  `folders.Video(pageURL)`, plus the subtitle files). Then call the normal
  `CastToDevice(pageURL, …)`. From there nothing differs from a local
  extraction, and history entries stay keyed by the page URL.
- **UI:** when the active source is a remote instance, the desktop URL box
  extracts locally, then calls a `RemoteSendExtracted` binding instead of
  casting locally. `/play-url` stays for clients that can't run a browser,
  such as the mobile app, and only works for scripted sites.

Things to check while building it:

- **Links tied to the client.** Some CDNs bind their tokens to the IP address
  or cookies of whoever extracted them. At home both machines share one public
  IP, so it should work, but test a few sites. If one fails, the server should
  report it clearly rather than fail on segment downloads.
- **Expired links on replay.** The cached extraction never expires (already a
  known gap). Replaying an old history entry on the server needs a fresh
  extraction, which for an unscripted site has to come from a controller
  again. Have `/state` or the play call say "needs re-extraction" so the
  controller can do it and resend, instead of a silent failure.
- Shares Phases 1–4 with everything else: once it's playing, the track and
  subtitle controls work the same as for any other cast.

As built:

- `RemoteOpenPage` (desktop binding) asks the remote for the page's tracks
  first; when it answers 409 (no script, no cached extraction) it extracts
  through the local `RemoteManager` (the same cache a local cast fills),
  reads it back with `CachedExtraction`, and posts it to `POST /extracted`
  when the Cast Options panel opens. The server stores it with `RemoteManager.Seed` and answers the
  page's track info, so the panel shows the server's tracks and the cast is an
  ordinary `/play` (`TestExtractedPageCastsFromTheControllersExtraction`).
  Seed shares `storeExtraction` with server-side extraction, and it drops an
  in-memory media whose manifest URL differs, so a resend replaces expired
  links. The cast store sends web URLs there whenever the active source is
  remote. The URL box loads the remote's cast targets for the Cast Options
  panel.
- The VTT files a page loads are kept in its cache folder
  (`page_subtitle_N.vtt`, listed in `ExtractionData.Subtitles`) and offered in
  the track info as `external:` sources labelled "Page: …". `ExtractedPage`
  carries their contents, and the track info `/extracted` answers lists the
  server's copies, which the controller picks by path
  (`TestExtractedPageOffersItsSubtitles`).
- `/play`, `/play-url`, `/track-info` and `/download` answer 409 with
  `needsExtraction: true` for a web page that has neither a cached extraction
  nor a Lua script, instead of opening a browser on the server's screen
  (`App.readyPage`, through `HTTPServer.readyWebPage`). `castapi` turns that
  into `ErrNeedsExtraction`.
- Expired links are caught before casting. `castWithStyle` (via `readyPage`)
  probes the first segment not yet on disk of the video and audio tracks the
  cast will play (`RemoteManager.CheckLinks`); when it doesn't load, the page
  is extracted again, here or by the controller. What was downloaded stays: a
  whole film plays without its links, and a partial one keeps its segments
  when the new playlist has the same tracks and segment lengths
  (`pkg/remote/retired.go`, `TestExpiredLinksKeepTheDownloadedFilm`).
- Not yet checked: CDNs that bind tokens to the extracting client's IP or
  cookies (needs real sites; see the manual checks).

## Phase 8: Cast Options and downloads on the casting instance

The controller picks a web page's tracks from the casting instance's own
track info, and pre-downloads them there, the way the desktop's Cast Options
panel does for a local cast.

- `GET/POST /download` (`pageapi.go`): a page track's download status
  (`status`, `done`, `total` segments), and start/stop
  (`TestDownloadFetchesAPageTrack`). `castapi.Client.Download`/`SetDownload`,
  desktop bindings `RemoteDownload`/`RemoteSetDownload`.
- Desktop: the downloads store runs on the Cast Options panel's source,
  polling a remote every 2 s while a download runs; local downloads still
  report by event.
- Mobile: opening a web page shows **Cast options**: target, video (labelled
  by height and codec; 1080p or lower is picked first, since TVs refuse
  taller re-encodes), audio, subtitles and quality, each track with a
  download bar and button.

## Phase 9: one instance picker for the whole desktop app

- The picker in the header (`InstanceBar.vue`, `library.browseSource`) decides
  which instance the app shows and casts from: its targets, files, history,
  library, web page box and Downloads. `services/instance.ts` is the one way
  to it, by binding for this computer or by `Remote*` for another. An
  instance found casting at startup is chosen.
- A web page is opened and cast through the chosen instance whether or not it
  is casting already. `App.withExtraction` answers its `ErrNeedsExtraction`:
  the page is extracted here, sent, and the request made again
  (`TestAPageIsCastThroughAnInstanceThatCannotExtractIt`).
- `/history` (GET; DELETE `?path=` removes one, no path clears) and `/cache`
  (GET sizes; POST `{clear: transcoded|video|all}`). History items carry their
  cast options, so casting one again restores its tracks.
- `/films` (GET; DELETE `?url=`) and `/films/download` (POST `{url, start}`):
  every film on the instance's disk, read from the film folders
  (`pkg/remote/films.go`), with its size, state and last use. The film being
  cast is not deleted: 409.
- `DELETE /torrents?hash=` removes one torrent from the instance's qBittorrent,
  with `&files=true` its files too, but not one being cast: 409
  (`TestDeletingATorrent`).
- `/settings` reads and changes `castapi.InstanceSettings`; a POST changes only
  the fields it names. Settings has its own instance picker.
- `/translate/prompt`, `/translate/answer`, `/translate/cancel`,
  `/subtitles/export` and `/subtitles/file` (a subtitle file of the
  controller's) for a file on the instance.
- Phone: Library › History, films in the Downloads tab, and the media cache
  with the unused-film setting on Manage.

## Pairing

- `pairing.go` owns which devices may control the instance (`paired.json` in the
  config folder, key hashes only). `POST /pair` asks and is repeated until it
  answers allowed or denied; `/pair/devices` is the terminal's (`paircommand.go`),
  open only to this machine's own key. Everything else but `/ping` needs a paired
  key in `X-Cast-Token`, and anything a web page sends is refused.
- A device derives a key per instance from one secret (`castapi.DeviceKey`):
  `device.key` in the desktop's config folder, a preference on the phone.
- `TestADeviceControlsNothingUntilAllowed`.

## Kept to the instance's own window

The LLM provider and its keys, the TMDB key, the remote API's port and token,
and the library folder are not in `/settings`: whoever reaches the API could
read a key or send it elsewhere.

## Testing

- Go: unit test that `/state` includes the selection fields, and that
  `ChangeTracks` passes the right `StartTime` (fake `application`).
- Manual, as with the attach work: run the Mac in `wails dev`, attach to
  fedora, and change audio track, quality, and subtitle source both ways
  (external↔none, external↔burn-in). Check the TV resumes at the same spot
  and the pickers show the new selection.
- Don't restart fedora's instance while something is being watched; deploy
  between films.

## Out of scope

- Push updates instead of polling `/state` every 2 seconds (an SSE `/events`
  stream would be nicer, but polling is fine at this scale).
- Several controllers changing tracks at the same moment: last write wins.
