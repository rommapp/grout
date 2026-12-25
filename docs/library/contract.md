# Contract reference

Every method takes a JSON object of arguments and returns a JSON envelope. Hosts call methods through `grout_call` in `libgrout.so`. The `grout` CLI calls the same methods. This page is the protocol `2` contract. Protocol `2` added remote send: the `installs.watch`, `installs.check` and `installs.activity` methods, and the `installs_online` and `install` event types, so an event is no longer always `progress`. A host that does not call the new methods sees no difference.

## Envelope

A successful call returns:

```json
{ "ok": true, "result": { } }
```

A failed call returns:

```json
{ "ok": false, "error": { "code": "not_configured", "message": "no RomM host configured" } }
```

A call that did part of its work before failing, such as a refresh whose platforms step failed, returns `"ok": false` with both `error` and `result`.

Arguments are a JSON object. An empty string, `null`, or no arguments at all means every argument takes its default. An unknown field, trailing data or a value that is not an object fails with `bad_request`.

## Events

Long calls report through the event callback while they run. Each event carries the `call_id` the host passed to `grout_call`:

```json
{ "call_id": 7, "type": "progress", "stage": "games", "done": 120, "total": 450 }
```

`type` is `progress`, `installs_online` or `install`. The last two come only from `installs.watch` and `installs.check`.

For `library.refresh` and `library.scan`, `stage` is one of `platforms`, `games`, `purge`, `collections` and `scan`, in that order. A refresh without a scan stops after `collections`.

The fetch methods use the stages `download`, `extract`, `art` and `bios`. Events that report a transfer also carry byte counts:

```json
{ "call_id": 9, "type": "progress", "stage": "download", "done": 0, "total": 1, "bytes_done": 1048576, "bytes_total": 734003200 }
```

Every `download` event carries `bytes_done` and `bytes_total`. `bios` events carry them only while a file is transferring. `bytes_total` is `0` when the size is not known. Transfer events arrive at most every 100 ms, plus one when each file finishes. No other stage carries byte counts.

`sync.run` uses the stage `sync`. `done` counts the games synced so far and `total` the games in scope, without byte counts.

`installs_online` comes from `installs.watch`, when the first claim finishes and then whenever `online` or `via` changes:

```json
{ "call_id": 11, "type": "installs_online", "online": true, "via": "socket" }
```

`online` is false when RomM cannot be reached. `via` is `socket` while the socket is connected, and `poll` in adaptive mode or in live mode with the socket down. A claim that fails while the socket is connected changes neither.

`install` follows one request sent from RomM:

```json
{ "call_id": 11, "type": "install", "request_id": "9b2e...", "game_id": 12, "name": "Pokemon Emerald", "platform": "Game Boy Advance", "state": "failed", "reason": "Card is full" }
```

```json
{ "call_id": 11, "type": "install", "request_id": "9b2e...", "game_id": 12, "name": "Pokemon Emerald", "platform": "Game Boy Advance", "state": "done", "launch_path": "/mnt/SDCARD/Roms/GBA/Pokemon Emerald.gba", "placed": ["/mnt/SDCARD/Roms/GBA/Pokemon Emerald.gba"] }
```

`state` is `queued` when Grout starts handling the request. `downloading` is sent when Grout is about to download, before it knows the card is free, so a request that finds a refresh, scan or download of the same game holding the card shows `downloading` and then, with no final event, `queued` again when it is retried. The final states are `done`, `already_installed`, `failed` and `cancelled`. A request that cannot finish now, because RomM cannot be reached, Grout is busy or a download failed in a way worth retrying, gets no final event and is retried at a later claim or check, repeating `queued`. `cancelled` means RomM cancelled the request while Grout was handling it. A request RomM cancels while it waits its turn or waits to be retried gets no final event at all, so a host must not expect a final event for every request it has seen. Stopping the watch or check mid-download sends nothing final; the request stays waiting for the next claim. `reason` comes only with `failed`, in English, and is what RomM shows. `launch_path` and `placed` come only with `done` and `already_installed`, and mean what they mean in the `fetch.game` result. With `already_installed`, `launch_path` is the file already on the card and `placed` is empty. `name` and `platform` are absent when the game could not be looked up. While a game downloads, `progress` events with the stages `download`, `extract` and `art` carry the same `call_id`.

## Error codes

| Code | Meaning |
|---|---|
| `not_configured` | No RomM host is set. |
| `bad_definition` | The firmware id is unknown, or the host definition failed validation. The message lists every problem. |
| `server_unreachable` | RomM could not be reached, or it answered with something that is not RomM. |
| `unauthorized` | RomM rejected the credentials (HTTP 401). |
| `server_too_old` | The RomM server does not support save channel snapshots. |
| `busy` | A refresh, scan or download is running and the call cannot run alongside it, the same game or platform BIOS is already downloading, an `installs.watch` or `installs.check` is already running, or an `auth.pair_wait` is already running on this handle. |
| `data_dir_locked` | Another handle or process has this data directory open. |
| `bad_request` | Unknown method, bad arguments, an unknown or closed handle, or a duplicate in-flight `call_id`. |
| `cancelled` | The call was cancelled with `grout_cancel` or by `grout_close`, or an `installs.watch` or `installs.check` ended because the RomM host or sign-in changed. |
| `storage` | The local database or a local file failed. |
| `internal` | A bug in Grout. The handle stays usable. |
| `invalid_code` | The pairing code is unknown, already used or expired. |
| `rate_limited` | RomM is limiting requests from this device. Wait a minute and try again. |
| `bad_archive` | A downloaded archive is corrupt or unsafe (an entry pointing outside its folder, duplicate names, or more than 64 GiB or 100000 entries). Nothing was placed. |
| `missing_on_server` | RomM has the game in its database but not on its disk. Nothing was placed. `fetch.bios` skips a BIOS file in that state and reports it `unchecked`. |
| `forbidden` | RomM accepted the credentials, but they lack a permission this call needs. |
| `installs_disabled` | Remote installs are off on the RomM server, or RomM no longer knows this device. |

Any call that can return `unauthorized` can return `forbidden`. Remote send needs a token from `auth.pair_start` and `auth.pair_wait`. A token from `auth.exchange_code` is not bound to the device, so RomM answers 403, which is `forbidden`.

## Value sets

| Field | Values |
|---|---|
| Game `kind` | `single`, `multi`, `nested` |
| Game `state` | `not_downloaded`, `partial`, `downloaded` |
| Collection `kind` | `regular`, `smart`, `virtual` |
| `downloaded_games` | `do_nothing`, `mark`, `filter` |
| `log_level` | `DEBUG`, `INFO`, `ERROR` |
| Art `kind` | `cover`, `preview`, `splash`, `video`, `manual`, `bezel`, `marquee`, `thumbnail`, `boxback`, `fanart` |
| BIOS `check` | `verified`, `mismatched`, `unchecked` |
| `art_kind` | `Default`, `Box2D`, `Box3D`, `Miximage`, `Miximage_v2` |
| `download_splash_art`, `additional_downloads.thumbnail` | `""` (none), `Marquee`, `Title` |
| `additional_downloads.marquee` | `""` (none), `Marquee`, `Logo` |
| Exit action `when` | `gamelist_changed`, `games_changed` |
| Firmware gamelist format | `none`, `emulationstation`, `miyoo`, `muos-text` |
| Sync `phase` | `all`, `pre`, `post` |
| Sync `choice` | `keep_local`, `keep_server` |
| Sync `source` | `ui`, `cli`, `launch` |
| Sync run `scope` | `all`, `game` |
| Installs `mode` | `live`, `adaptive` |
| Activity `kind` | `input` |
| Event `via` | `socket`, `poll` |
| Install `state` | `queued`, `downloading`, `done`, `already_installed`, `failed`, `cancelled` |
| `save_backup_limit` | `5`, `10`, `15`, `-1` (keep every backup) |
| Sync `action` | `nothing`, `push`, `adopt`, `download`, `conflict`, `skip` |
| Sync `outcome` | `done`, `planned`, `deferred`, `recorded`, `skipped`, `failed` |
| Sync `format` | `native`, `neutral`, or `""` when no save was read |
| Sync `shape` | `SINGLE`, `MULTI`, `FOLDER`, or `""` when no save was read |
| Sync `reason` | The codes listed in [sync-reasons](../contributing/sync-reasons.md) |
| Pairing `outcome` | `approved`, `denied`, `expired` (a pairing that fails returns the `server_unreachable` error instead) |

## Shared shapes

**Settings**

```json
{
  "hosts": [{ "display_name": "", "root_uri": "https://romm.example", "port": 0, "username": "ana", "has_token": true, "token_name": "Living room RG35XX", "token_expires_at": "2027-11-20T18:00:00Z", "device_id": "c1f0...", "device_name": "Living room RG35XX", "insecure_skip_verify": false }],
  "directory_mappings": { "gba": { "slug": "gba", "relative_path": "" } },
  "show_regular_collections": false,
  "show_smart_collections": false,
  "show_virtual_collections": false,
  "downloaded_games": "do_nothing",
  "api_timeout": 30,
  "download_timeout": 3600,
  "log_level": "ERROR",
  "platform_order": [],
  "download_art": true,
  "unzip_downloads": false,
  "art_kind": "Default",
  "download_art_screenshot_preview": false,
  "download_splash_art": "",
  "additional_downloads": { "marquee": "", "video": false, "thumbnail": "", "bezel": false, "manual": false, "boxback": false, "fanart": false },
  "gamelist_omits_region": false,
  "save_backup_limit": 5
}
```

Timeouts are whole seconds. The token is never returned; `has_token` says whether one is stored. `token_expires_at` is RFC 3339 in UTC, for example `2027-11-20T18:00:00Z`, and empty for a token that never expires. `device_id` is set once the device is registered with RomM, by pairing or by `device.register`. `directory_mappings` is keyed by the platform's `fs_slug`. A platform is enabled when it has a mapping. `save_backup_limit` is how many backups of a game's save Grout keeps before a sync overwrites it; `-1` keeps all of them.

**Platform**

```json
{ "id": 4, "slug": "gba", "fs_slug": "gba", "name": "Game Boy Advance", "rom_count": 120, "enabled": true, "proposed": false, "rom_dirs": ["/mnt/SDCARD/Roms/GBA"] }
```

**BiosFile**

```json
{ "firmware_id": 3, "file_name": "dc_boot.bin", "paths": ["/run/muos/storage/bios/dc/dc_boot.bin"], "check": "verified", "is_verified": true, "present": true }
```

`paths` are every place the firmware definition puts the file. `present` is true when a file exists at all of them. `check` compares the download with the hash RomM stored for the uploaded file, so it proves the transfer arrived intact; `is_verified` is RomM's own flag that the file matches a known good dump.

**ArtResult**

```json
{ "written": [{ "kind": "cover", "path": "/userdata/roms/gba/images/Game.png" }], "failed": ["video"] }
```

`failed` lists the art kinds the settings asked for that could not be fetched or written. Kinds the firmware has no folder for, or the game has no source for, appear in neither list.

**GamelistResult**

```json
{ "written": ["/userdata/roms/gba/gamelist.xml"], "failed": [{ "game_id": 12, "path": "/userdata/roms/gba/gamelist.xml", "message": "gamelist cannot be parsed" }] }
```

`written` lists the gamelist or text files Grout changed. A file whose content would not change is not written and not listed. `failed` holds one entry per game whose entry could not be written, with `path` naming the game's launch file or the gamelist file, and `message` saying why. A gamelist Grout cannot parse is left exactly as it is. Both lists are empty, never `null`, on a firmware with no gamelist.

**ExitAction**

```json
{ "when": "gamelist_changed", "command": ["knulli-es-swissknife", "--restart"] }
```

An action has either `command`, the program and its arguments, or `hook`, the name of an action Grout runs itself (for example `leaf_rescan`). Hooks can only be run through `exit_actions.run`.

**SyncReport**

```json
{ "phase": "all", "dry_run": false, "run_id": "20261211T183000.000Z", "lines": [{ "game_id": 12, "game": "Pokemon Emerald", "rom_file_id": 101, "rom_path": "/mnt/SDCARD/Roms/GBA/emerald.gba", "channel_id": "c9", "channel_label": "default", "format": "native", "shape": "SINGLE", "emulator": "mgba", "core": "mgba", "states": [{ "slot": "auto", "local_hash": "", "server_hash": "", "action": "push", "path": "/mnt/SDCARD/States/GBA/mgba/emerald/resume.state" }], "local_hash": "", "recorded_hash": "", "server_current": 7, "server_hash": "", "action": "push", "reason": "push-local-changed", "outcome": "done", "snapshot": 8, "save_path": "/mnt/SDCARD/Saves/GBA/emerald.srm", "backup": "", "error": "", "migrated_from": null }] }
```

`run_id` names the run in `sync.history`; it is empty for a dry run, a run with no lines, or a run whose history could not be saved. One line per game synced. Lines for untracked ROMs come first, then the games in the order they were asked for. A game that is downloading comes back as a `failed` line with `error` "the game is downloading"; other downloads do not block a sync. `format` and `shape` are empty on untracked lines and on lines that failed before the save was read. `core` is the core the save states were read for, empty when states were not looked at. `states` has one entry per save state slot on the card or in the channel: `slot` is `auto` or a number, `local_hash` and `server_hash` are empty when that side has no state in the slot, `action` is what the sync does with the slot, and `path` is its file on the card. `states` is `null` when states were not looked at, such as on a firmware with no save states, and `[]` when there are none. `server_current` and `snapshot` are snapshot ids, or `null` when there is none. `reason` is one of the codes in [sync-reasons](../contributing/sync-reasons.md) and `action` is the action that reason implies. `outcome` says what happened: `done` (the action ran), `planned` (a dry run would run it), `deferred` (left for a later phase), `recorded` (a conflict was stored for a later `sync.resolve`), `skipped` or `failed`, in which case `error` says why. `backup` is the path of the copy kept before a save was overwritten, and empty when none was made. `migrated_from` is the id of the legacy save a `migrate` run copied into the game's channel (or would copy, in a dry run), and `null` otherwise. A `dry_run` report has `outcome` `planned` for what it would do and changes nothing on the card or on the server.

**SyncChannel**

```json
{ "id": "c9", "label": "default", "is_own": true, "is_hardcore": false, "in_use": true, "current": { "id": 7, "created_at": "2026-12-01T09:30:00Z", "device": "Living room RG35XX", "is_hardcore": false, "format": "native", "shape": "SINGLE", "content_hash": "3f1c..." } }
```

`current` is `null` for a channel with no snapshot yet. `device` is the name of the device that pushed the snapshot, empty when RomM does not know it. `in_use` marks the channel this device syncs the game with.

**GamesQuery**

```json
{ "platform_id": 4, "collection": { "kind": "regular", "remote_id": "12" }, "search": "zelda", "filters": { "genre": ["Adventure"] }, "hide_downloaded": false }
```

Every field is optional. `collection` may be `null`. Filter keys come from `library.dims`. Values within one key match any of them; separate keys must all match.

## Methods

### `status`

Arguments: none.

Result: `{ "config_source": "settings", "host": "https://romm.example", "server_version": "4.9.0", "snapshots": true }`. `config_source` is `settings`, `imported_v2` (settings were imported from Grout v2 on this open) or `new` (no settings file yet).

Errors: `not_configured`, `server_unreachable` (also when the address answers but is not RomM), `server_too_old`, `rate_limited`, `cancelled`. RomM's heartbeat needs no sign-in, so `status` does not check the token.

### `settings.get`

Arguments: none.

Result: Settings.

Errors: none beyond `bad_request` for arguments.

### `settings.set_host`

Arguments: `{ "display_name", "root_uri", "port", "username", "token", "insecure_skip_verify" }`. `root_uri` must be an `http` or `https` URL. This replaces the server settings. When `root_uri` and `port` name the same server as before and no `token` is passed, the sign-in (token, username and device) is kept, so a host can call this on every launch. Pointing at a different server forgets the sign-in unless a new `token` is passed. The device identifier used for pairing is always kept.

Result: Settings.

Errors: `bad_request`, `storage`.

### `settings.set_directory_mapping`

Arguments: `{ "fs_slug", "slug", "relative_path", "enabled" }`. `enabled: false` removes the mapping, which disables the platform. An empty `relative_path` means the firmware's own folder for that platform.

Result: Settings.

Errors: `bad_request` (including an empty `fs_slug`), `storage`.

### `library.refresh`

Arguments: `{ "full": false, "scan": false }`. `full` ignores the stored cursors and fetches everything again. `scan` runs `library.scan` afterwards.

Result: `{ "refresh": { "platforms", "games", "collections", "deleted", "failed_platforms": [], "collection_errors": [], "purge_error": "" }, "scan": ScanResult or null }`.

Platforms or collections that failed are listed in the result and do not fail the call.

Events: `progress`.

Errors: `not_configured`, `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `busy`, `cancelled`, `storage`.

### `library.scan`

Arguments: none. Works without a RomM host, but walks only the ROM folders of platforms an earlier `library.refresh` stored, so before the first refresh it finds nothing.

Result: ScanResult, `{ "files", "matched", "platforms", "skipped_folders": [] }`. Folders that could not be read are listed and skipped.

Events: `progress` with stage `scan`.

Errors: `busy`, `cancelled`, `storage`.

### `library.platforms`

Arguments: `{ "all": false }`. Without `all`, only enabled platforms that have games are returned.

Result: `[Platform]`.

Errors: `cancelled`, `storage`.

### `library.games`

Arguments: GamesQuery plus `{ "offset": 0, "limit": 0 }`. `limit` 0 means all.

Result: `{ "total": 3, "games": [{ "id", "platform_id", "name", "kind", "state" }] }`. `total` counts every match before paging.

Errors: `bad_request` for an unknown filter key, an unknown collection `kind`, or a negative offset or limit; `cancelled`; `storage`.

### `library.filter_values`

Arguments: `{ "query": GamesQuery, "dim": "genre" }`.

Result: `[string]`, the values of `dim` among games that match every other part of the query.

Errors: `bad_request` for an unknown `dim` or collection `kind`; `cancelled`; `storage`.

### `library.dims`

Arguments: none.

Result: `["genre", "franchise", "company", "game_mode", "age_rating", "region", "language", "tag"]`.

Errors: none beyond `bad_request` for arguments.

### `library.collections`

Arguments: none. Only collection kinds turned on in Settings are returned, and only collections with games on enabled platforms. Turn kinds on with `settings.update`.

Result: `[{ "kind", "remote_id", "name", "games" }]`.

Errors: `cancelled`, `storage`.

### `library.collection_platforms`

Arguments: `{ "kind", "remote_id" }`.

Result: `[Platform]`, the platforms holding that collection's games, with per-platform counts in `rom_count`.

Errors: `bad_request` for an unknown collection `kind`; `cancelled`; `storage`.

### `library.game_state`

Arguments: `{ "game_id" }`.

Result: `{ "state" }`.

Errors: `bad_request` for an unknown game; `cancelled`; `storage`.

### `auth.pair_start`

Arguments: `{ "device_name" }`, the name RomM shows for this device. Required.

Result: `{ "user_code": "ABCD2345", "verification_url": "https://romm.example/pair/device?user_code=ABCD2345", "expires_at": "2026-11-20T18:15:00Z" }`. Show the code and a QR code of `verification_url`; the user approves the device in RomM.

Starting a new pairing replaces any earlier one on the handle. Changing the server with `settings.set_host` drops a pending pairing.

Starting a pairing while an `auth.pair_wait` for an earlier one is still running leaves that wait running; cancel it first.

Errors: `not_configured` (no host set), `bad_request` (empty name), `server_unreachable`, `server_too_old`, `rate_limited`, `cancelled`, `storage`.

### `auth.pair_wait`

Arguments: none.

Waits until the user approves or denies the pairing, or it expires, then returns. Cancel it with `grout_cancel` when the user backs out; the pending pairing is kept, so calling `auth.pair_wait` again resumes it.

Result: `{ "outcome": "approved", "username": "ana", "device_id": "c1f0...", "token_expires_at": "" }`. `denied` and `expired` are results too, with the other fields empty, and end the pairing. On `approved` Grout stores the token and device; nothing else is needed before calling library methods.

Errors: `bad_request` (no pending pairing, or the server changed since `auth.pair_start`), `busy` (another `auth.pair_wait` is running), `cancelled`, `server_unreachable` (RomM could not be reached three times in a row, or it approved without a token), `storage`.

### `auth.exchange_code`

Arguments: `{ "code" }`, a pairing code made in RomM's web UI. Case, spaces and dashes do not matter.

Result: `{ "username", "device_id", "token_expires_at", "scopes": [string] }`. `device_id` is empty unless the code belongs to a token already bound to a device; any device stored from an earlier sign-in is forgotten in that case.

The token is stored as soon as RomM hands it out, even if the call is then cancelled, because RomM accepts each code only once. Grout then checks the token; only a token RomM rejects is removed again.

Errors: `not_configured`, `bad_request` (empty code, or the server changed during the call), `invalid_code`, `rate_limited`, `unauthorized` (RomM issued a token that it then rejected), `server_unreachable`, `cancelled`, `storage`. After `server_unreachable`, `rate_limited` or `cancelled` from the check, the token stays stored.

### `auth.logout`

Arguments: none. Forgets the token, username and device on this device. The server address and the device identifier are kept, so pairing again reuses the same RomM device.

Result: Settings.

Errors: `not_configured` (no host set), `storage`.

### `device.register`

Arguments: `{ "name" }`. Registers this device with RomM for save sync, or updates its name and client version if it is already registered. Pairing registers the device already; this is only needed after `auth.exchange_code` returned an empty `device_id`.

Result: `{ "device_id", "name" }`.

Errors: `not_configured` (no host or no token), `bad_request` (empty name, or the server changed during the call), `unauthorized`, `server_unreachable`, `rate_limited`, `cancelled`, `storage`.

### `settings.update`

Arguments: any of `{ "show_regular_collections", "show_smart_collections", "show_virtual_collections", "downloaded_games", "api_timeout", "download_timeout", "log_level", "platform_order", "download_art", "unzip_downloads", "art_kind", "download_art_screenshot_preview", "download_splash_art", "additional_downloads", "gamelist_omits_region", "save_backup_limit" }`. A field that is absent stays as it is. `additional_downloads` is an object holding any of `marquee`, `video`, `thumbnail`, `bezel`, `manual`, `boxback` and `fanart`; keys left out stay as they are. A field set to `null` is `bad_request`.

Limits: `api_timeout` 1 to 300 seconds; `download_timeout` 1 second to 24 hours; `platform_order` has no duplicates; `save_backup_limit` is `5`, `10`, `15` or `-1`; `downloaded_games`, `log_level` and the art kind fields take the values listed under Value sets. A `log_level` change applies to the log file immediately.

Result: Settings.

Errors: `bad_request`, `storage`.

### `library.game_files`

Arguments: `{ "game_id" }`.

Result: `[{ "id", "file_name", "size_bytes", "category", "on_card" }]`, the game's playable files sorted by name. `on_card` is true for the file recorded as downloaded and for a file whose name matches a scanned local file. Offer these as versions when a game has more than one, and pass the chosen `id` to `fetch.game`.

Errors: `bad_request` for a missing or unknown game; `cancelled`; `storage`.

### `fetch.game`

Arguments: `{ "game_id", "file_id" }`. `file_id` is optional and picks one version of a `single` or `nested` game; without it Grout takes the first playable file. A `multi` game always downloads whole, and passing `file_id` for one is `bad_request`.

Downloads the game into the platform's ROM folder: the folder from the user's directory mapping, else the first of the firmware's folders that exists on the card, else the first it lists. Multi-file games are unpacked into their own folder, laid out the way the firmware expects. With `unzip_downloads` on, a single-file game that arrives as a zip or 7z is unpacked. Every file is written under a hidden `.grout-` name and renamed into place, so a failed or cancelled download leaves nothing half-written; a scan removes any `.grout-` leftovers. Downloading a game again replaces files of the same name and keeps everything else in its folder, such as saves stored beside the ROM.

When `download_art` is on, the art the settings ask for follows. Art failures never fail the call. If the call is cancelled after the game is on the card, the game is kept and recorded, the call succeeds, and the art is skipped.

After the art, Grout writes the game's entry in the firmware's gamelist (see "Gamelists and exit actions" in the library guide). A gamelist failure never fails the call.

Result: `{ "game_id", "file_id", "rom_dir", "launch_path", "placed": [string], "art": ArtResult, "gamelist": GamelistResult }`. `launch_path` is the file to launch: the playlist for a multi-disc game when there is one, else the game's folder. A multi-disc game with no playlist gets no gamelist entry and is listed in `gamelist.failed`.

Events: `progress` with stages `download`, `extract` and `art`.

Errors: `not_configured`, `bad_request` (unknown game, a platform with no ROM folder on this firmware, a `file_id` that is not one of the game's files, a `file_id` for a `multi` game, or a game with no files), `bad_archive`, `missing_on_server`, `server_unreachable` (including a transfer that broke off), `unauthorized`, `server_too_old`, `rate_limited`, `busy`, `cancelled`, `storage`.

### `fetch.art`

Arguments: `{ "game_id" }`. Fetches the art missing for a game already on the card. Art that is already there is left alone and not reported. The game's gamelist entry is then updated so new art shows.

Result: ArtResult with a `gamelist` field holding a GamelistResult: `{ "written", "failed", "gamelist" }`.

Events: `progress` with stage `art`.

Errors: `not_configured`, `bad_request` (unknown game, or a game not on the card), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `busy`, `cancelled`, `storage`.

### `fetch.bios`

Arguments: `{ "platform_id" }`. Downloads every BIOS file the user uploaded to RomM for the platform and places each where the firmware definition says. A file whose hash does not match RomM's is not placed. A file RomM lists but cannot serve is skipped and reported `unchecked`.

Result: `{ "files": [BiosFile] }`. On an error, only the error is returned; call `library.bios` to see what is on the card.

Events: `progress` with stage `bios`.

Errors: `not_configured`, `bad_request` (unknown platform), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `busy`, `cancelled`, `storage`.

### `library.bios`

Arguments: `{ "platform_id" }`. Lists the BIOS files RomM has for the platform and whether each is on the card. Does not download anything and can run alongside a download.

Result: `[BiosFile]`, with `check` always `unchecked`.

Errors: `not_configured`, `bad_request` (unknown platform), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `cancelled`.

### `gamelist.refresh`

Arguments: `{ "platform_id" }`, optional. Rewrites the gamelist entries of every game on the card, or of one platform's games. That covers games Grout downloaded and games a scan matched, so games put on the card by hand or by Grout v2 get entries too. Uses only the local library and the card; it needs no server or sign-in.

Result: `{ "games", "written", "failed" }`: the number of games considered, then a GamelistResult.

Errors: `bad_request` (a negative or unknown platform), `busy` (a refresh, scan or another `gamelist.refresh` is running), `cancelled`, `storage`.

### `exit_actions.list`

Arguments: `{ "clear" }`, optional. Lists the firmware's exit actions whose conditions have fired since they were last cleared, in the order the firmware definition lists them, without duplicates. Conditions are saved, so they survive a crash and carry from one handle to the next. With `clear` true the listed conditions are cleared, for a host that runs the commands itself, except a condition that triggered a `hook` action: it stays pending until `exit_actions.run`, since only Grout can run a hook. A condition that fires again after the list is kept.

Result: `{ "actions": [ExitAction] }`.

Errors: `cancelled`, `storage`.

### `exit_actions.run`

Arguments: none. Runs every pending exit action and clears the conditions it read. A call cancelled before it starts runs nothing and clears nothing. Each command starts detached from the host's process, after a 3 second delay, so a frontend restart happens after the host has exited. Hooks run before the call returns. Every action is attempted even when one fails.

Result: `{ "ran": [ExitAction], "failed": [{ "action": ExitAction, "message" }] }`.

Errors: `cancelled`, `storage`.

### `sync.run`

Arguments: `{ "game_id", "rom_path", "phase", "dry_run", "migrate", "source", "games" }`. Syncs saves with RomM. `source` says what started the run and is kept in the history: `ui`, `cli` (the default) or `launch`. Without `game_id` or `rom_path` it syncs every game on the card and every untracked ROM. `game_id` and `rom_path` are mutually exclusive; each syncs one game. `phase` is `all` (the default), `pre` or `post`; `pre` and `post` need `game_id` or `rom_path`. `pre` runs adopts and downloads and defers pushes, `post` runs pushes and defers adopts and downloads, and conflicts are recorded in both. `dry_run` plans without changing anything. A game whose saves on RomM all predate save channels (see `sync.legacy`) is held back with reason `skip-legacy-saves`; with `migrate` true, its newest legacy save is copied into its channel and synced down instead. `migrate` needs `phase` `all`; with `game_id` or `rom_path` it migrates only that game. A run that is not a dry run and has lines is saved to the history. This device must be registered; pairing does it.

`games` names what runs each game. It is an object keyed by ROM path, written as for `rom_path`, and each value is `{ "emulator", "emulator_version", "core", "core_version", "is_hardcore" }`. Every field is optional and an empty string means not given. `emulator` and `core` are at most 50 characters with no `:`, and `emulator_version` and `core_version` at most 100. They are not checked against a list of known emulators. `is_hardcore` says whether the game is being played in hardcore mode; leave it out to let Grout read the emulator's setting. An entry whose path matches no game is ignored. Grout remembers the core of a game after a sync of it whose `outcome` is `done` or `recorded`, so later calls may leave it out.

Result: SyncReport. A sync that fails part way returns `"ok": false` with both `error` and the partial `result`; failed games show `outcome` `failed` in their lines. A game that is not on the card, or that RomM names no channel file for, comes back as a `failed` line with `error` set, not as an error.

Events: `progress` with stage `sync`.

Errors: `not_configured` (no host, no token or no registered device), `bad_request` (unknown `phase` or `source`, a negative or unknown `game_id`, both `game_id` and `rom_path`, a `phase` other than `all` without a game, or `migrate` with a `phase` other than `all`), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `busy` (a sync, refresh or scan is running), `cancelled`, `storage`. A malformed `games` entry is also `bad_request`.

### `sync.legacy`

Arguments: none. Lists the games on the card whose saves on RomM all predate save channels: the game has saves on RomM but none of its channels has a current snapshot. A game whose details or channel file cannot be read is left out.

Result: `{ "games": [{ "game_id", "game", "rom_file_id", "save_id", "saved_at" }] }`. `save_id` is the newest legacy save, the one a `migrate` run copies, and `saved_at` is when it was last updated, RFC 3339 in UTC. Does not change anything.

Errors: `not_configured`, `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `busy` (a refresh or scan is running), `cancelled`, `storage`.

### `sync.resolve`

Arguments: `{ "game_id", "rom_path", "choice", "dry_run", "source", "games" }`. `source` and `games` are as for `sync.run`. Name the game by exactly one of `game_id` and `rom_path` (the card path as Grout recorded it, as for `sync.run`). Settles a game whose last sync reported a conflict. `keep_local` pushes the save on the card as the channel's new current; `keep_server` replaces the save on the card with the channel's current, keeping a backup.

Result: SyncReport.

Errors: `not_configured`, `bad_request` (unknown `choice` or `source`, a missing or unknown game, both `game_id` and `rom_path`, a `rom_path` Grout has no game at, a game that is not on the card, a game with no conflict, or a malformed `games` entry), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `missing_on_server`, `busy`, `cancelled`, `storage`.

### `sync.choose_channel`

Arguments: `{ "game_id", "rom_path", "channel_id", "source", "games" }`. Name the game by exactly one of `game_id` and `rom_path`. `source` and `games` are as for `sync.run`. Makes the channel the one this device syncs the game with, and brings the save on the card in line with it. An empty `channel_id` forgets the stored choice, so Grout picks the channel automatically again. List the choices with `sync.channels`.

Result: SyncReport.

Errors: `not_configured`, `bad_request` (a missing or unknown game, both `game_id` and `rom_path`, a `rom_path` Grout has no game at, a game that is not on the card, an unknown `channel_id`, an unknown `source`, or a malformed `games` entry), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `missing_on_server`, `busy`, `cancelled`, `storage`.

### `sync.channels`

Arguments: `{ "game_id", "rom_path" }`. Name the game by exactly one of `game_id` and `rom_path`.

Result: `{ "channels": [SyncChannel] }`, empty when the game has no channels yet. Does not change anything.

Errors: `not_configured`, `bad_request` (a missing or unknown game, both `game_id` and `rom_path`, a `rom_path` Grout has no game at, or a game that is not on the card), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `missing_on_server`, `cancelled`, `storage`.

### `sync.history`

Arguments: none.

Result: `[{ "id", "source", "scope", "started_at", "ended_at", "stopped", "counts": { "uploaded", "downloaded", "conflict", "skipped", "failed", "up_to_date" } }]`, the saved sync runs newest first. `scope` is `game` for a run that named games and `all` otherwise. Times are RFC 3339 in UTC. `stopped` is true for a run stopped between games. `counts` sorts every line of the run into exactly one group: `failed` for a failed line, `conflict` for a conflict, `uploaded` and `downloaded` for a push or download that ran, `up_to_date` for nothing to do or an adopt, and `skipped` for the rest. Grout keeps 50 runs: the one just saved and the 49 newest of the rest. Does not change anything.

Errors: `bad_request` (any argument), `cancelled`, `storage`.

### `sync.history_run`

Arguments: `{ "id" }`, an `id` from `sync.history` or a SyncReport `run_id`.

Result: `{ "id", "source", "scope", "phase", "started_at", "ended_at", "stopped", "lines": [SyncLine] }`, the run's lines as its SyncReport gave them.

Errors: `bad_request` (a missing or unknown `id`, including a run dropped from the history), `cancelled`, `storage`.

### `sync.conflicts`

Arguments: none.

Result: `[{ "game_id", "game", "rom_path", "reason", "recorded_at" }]`, every conflict waiting for `sync.resolve` whose game is on the card, newest first. Conflicts for games no longer on the card or in the library are left out but kept, and come back if the game returns. A conflict is removed by `sync.resolve`, or by a later `sync.run` of the game that downloads, pushes or adopts, or that finds both sides back in step (action `nothing`). `reason` is a sync reason code, and `recorded_at` is RFC 3339 in UTC. Does not contact RomM.

Errors: `bad_request` (any argument), `cancelled`, `storage`.

### `sync.timeline`

Arguments: `{ "game_id", "rom_path", "cursor" }`. Name the game by exactly one of `game_id` and `rom_path`. Leave `cursor` empty for the first page and pass the previous page's `next` for the one after.

Result:

```json
{ "channels": [{ "id": "c9", "label": "default", "is_own": true, "is_hardcore": false, "current_id": 8, "count": 2 }], "snapshots": [{ "id": 8, "parent_id": 7, "channel_id": "c9", "kind": "channel", "device": "Living room RG35XX", "client": "grout", "is_own": true, "created_at": "2026-12-01T09:30:00Z", "is_hardcore": false, "held_by": [{ "device": "Living room RG35XX", "is_own": true, "synced_at": "2026-12-01T09:30:00Z" }], "file_name": "emerald.srm", "file_size": 131072, "emulator": "mgba", "emulator_version": "", "core": "", "core_version": "", "screenshot": { "id": 4, "download_path": "/api/screenshots/4/content" } }], "next": "" }
```

`channels` lists every channel of the game, with `current_id` 0 for a channel with no snapshot and `count` its number of snapshots. `snapshots` holds one page of every channel's snapshots merged newest first. `kind` is `channel`, `archival` or `branch`; `parent_id` is 0 for a channel's first snapshot; `held_by` lists the devices whose save is that snapshot; `screenshot` is `null` when the snapshot has none. `next` is empty on the last page, which may itself hold no snapshots. Does not change anything.

Errors: `not_configured`, `bad_request` (no game named, both `game_id` and `rom_path`, a `rom_path` Grout has no game at, or a malformed `cursor`), `server_unreachable`, `unauthorized`, `server_too_old`, `rate_limited`, `missing_on_server`, `busy`, `cancelled`, `storage`.

### `installs.watch`

Arguments: `{ "mode", "active_seconds", "idle_max_seconds" }`, all optional. Receives the games the user sends to this device from RomM and installs them, one at a time, oldest first. It runs until the host cancels it with `grout_cancel`, closes the handle, or a fatal error ends it. On start it marks the device as accepting remote installs and claims what is waiting. This device must be registered and signed in by pairing, see Error codes.

`mode` is `adaptive` (the default) or `live`. `live` keeps a socket open to RomM. It claims on every connect, including reconnects, and on `install:queued`. On `install:cancelled` it stops or drops that request without a claim. While the socket is down it reconnects and claims on the adaptive schedule. With the socket connected it also claims on the adaptive schedule while a request waits to be retried or the last claim failed. `adaptive` has no socket and claims on a schedule driven by `installs.activity`: every `active_seconds` (default 30) while input keeps arriving, then backing off to every `idle_max_seconds` (default 480). `0` means the default. In both modes, other calls that talk to RomM on this handle also prompt a claim, except that none is made if a claim ran in the last 30 seconds.

A game is downloaded as `fetch.game` downloads it. A `multi` game is refused when the firmware definition turns off [`multi_file_games`](index.md#writing-a-firmware-definition).

Result: `{}`, though a cancelled watch ends with the `cancelled` error like other long calls.

Events: `installs_online`, `install` and `progress` with stages `download`, `extract` and `art`.

Errors: `not_configured` (no host, no token or no registered device), `bad_request` (unknown `mode`, or a negative or too large number of seconds), `busy` (another `installs.watch` or `installs.check` is running), `unauthorized`, `forbidden`, `installs_disabled`, `cancelled`, `storage`, `internal`. A RomM that cannot be reached does not end the watch; it keeps trying, and reports `online` false unless the socket is still connected.

A change to the RomM host, token or device while a watch or check runs ends it, since it would otherwise go on with the old sign-in. After `auth.logout`, or any change that leaves no host, token or registered device, it ends with `not_configured`. After another change, such as `settings.set_host` with a new address or token, or a new pairing, it ends with `cancelled`, and the host can start it again. Other settings changes do not end it.

### `installs.check`

Arguments: none. Marks the device as accepting remote installs, claims once, handles every claimed request in order, then returns. For a host that would rather choose its own moments, such as app start, wake and return from a game.

Result: `{}`. How each request went is reported by `install` events; a request that fails does not fail the call.

Events: `install` and `progress` with stages `download`, `extract` and `art`.

Errors: `not_configured`, `bad_request` (any argument), `busy` (an `installs.watch` or another `installs.check` is running), `unauthorized`, `forbidden`, `installs_disabled`, `server_unreachable`, `rate_limited`, `cancelled`, `storage`, `internal`.

### `installs.activity`

Arguments: `{ "kind" }`, required. `kind` is `input`. Tells a running adaptive watch that the user is at the menu. It does no I/O, returns at once and does nothing when no watch is running, so a host can call it on every button press. For sleep, wake and gameplay, cancel the watch and start it again after.

Result: `{}`.

Errors: `bad_request` (a missing or unknown `kind`).
