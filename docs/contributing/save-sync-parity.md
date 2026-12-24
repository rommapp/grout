# Save sync parity with Argosy

Grout syncs saves on RomM save channels and snapshots, and must behave exactly like Argosy, RomM's official Android client, on every rule the two clients share. This page lists those rules, with links to the code in both projects that each rule mirrors.

Where Argosy and RomM disagree, the rule is listed under [Open disagreements](#open-disagreements) and is a bug to fix upstream, not a choice Grout makes. Grout does not ship while that section has an entry without a ruling. Golden tests in Grout cover only [agreed rules](#agreed-rules).

Pinned sources:

- RomM `master` at [`f4faf6a`](https://github.com/rommapp/romm/tree/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad), which includes save channels and snapshots ([#5198](https://github.com/rommapp/romm/pull/5198), merged as `8a1e628`).
- The client contract in [rommapp/romm#5175](https://github.com/rommapp/romm/issues/5175), read on 2026-11-24.
- Argosy `main` at [`fb75216`](https://github.com/rommapp/argosy-launcher/tree/fb75216c894258eff3961c5c0267320cea4d91c8), which builds its saves with sigil at `7d2e26b`.

## Open disagreements

Each entry needs a ruling from the owner. The proposed ruling is what Grout would do until the upstream fix lands.

### O1. Which file a channel belongs to

- **Argosy** keys channels to the RomM file whose name equals the file it launched. Only when none matches does it fall back to RomM's rule. [`SnapshotFileResolver.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotFileResolver.kt#L12-L34)
- **RomM** picks one file per ROM, `sync_file`: game files present on disk, sorted by lowercase name, the first `.cue`, `.gdi`, `.ccd`, `.mds` or `.toc`, else the first file. `GET /api/roms/{id}` returns it as `channel_file_id`. The migration and legacy slot uploads key channels to it. [`legacy.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/legacy.py#L51-L73), [`rom.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/responses/rom.py#L777-L791)
- **Effect:** on a multi-file ROM where Argosy launches a file other than RomM's pick (a `.bin`, a second disc, an extracted file named like a RomM file), Argosy and the web player use separate channels and never see each other's saves.
- **Examples:**

    | Files in RomM | RomM picks | Argosy picks | Same channel |
    |---|---|---|---|
    | `Game.gba` | `Game.gba` | `Game.gba` | yes |
    | `Game.cue`, `Game (Track 1).bin`, `Game (Track 2).bin` | `Game.cue` | `Game.cue` | yes |
    | `Game (Disc 1).chd`, `Game (Disc 2).chd`, `Game.m3u` | `Game (Disc 1).chd` | `Game.m3u` | no |
    | `Game (Disc 1).chd`, `Game (Disc 2).chd`, started from disc 2 | `Game (Disc 1).chd` | `Game (Disc 2).chd` | no, and each disc gets its own history |

- **Grout:** the firmware's frontend launches games, not Grout, so the launched file is not known to Grout. The nearest it has is the launch file it set up at download, which may be a playlist.
- **Proposed ruling:** Grout uses `channel_file_id`, so a game has one channel whichever disc or playlist was started, shared with the web player and with migrated legacy saves. Argosy is asked to do the same. Until it does, Grout and Argosy use different channels for a multi-file game where Argosy launches a file other than RomM's pick.
- **Ruling:** as proposed (owner, 2026-11-24).

### O2. Which channel a device joins the first time

- **Contract:** "join the channel the user picked last, else the most recent. Create one labelled `default` only when the file has none."
- **RomM** stores no "picked last". `GET /api/channels?rom_file_id=` lists the caller's channels newest `updated_at` first. [`channels.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/channels.py#L50-L112), [`channel.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/models/channel.py#L17-L59)
- **Argosy** uses the channel id it stored for the game. Without one, it takes the user's own channel labelled `default` (case-insensitive) with the newest current, and ignores channels with any other label. It moves to another channel only when the user picks one. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L449-L481)
- **Effect:** a user who switches to a channel named "Speedrun" in the web UI stays on `default` in Argosy, while a client following the contract joins "Speedrun".
- **Proposed ruling:** Grout follows Argosy: the stored channel, else the own `default` channel with the newest current, else a new `default`. RomM is asked either to store the user's pick or to drop "picked last" from the contract.
- **Ruling:** as proposed (owner, 2026-11-24).

### O3. Duplicate `default` channels

- **Argosy** creates a channel by its first push, with a random UUID and the label `default`. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L741-L764)
- **RomM** does not make labels unique. A push with a new `channel_id` and a label creates a channel every time. [`write.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/write.py#L656-L679)
- **Effect:** two devices that first push the same game before either lists the other's channel create two `default` channels. Nothing merges them. Each client then follows whichever has the newest current, so the older one's progress sits in a channel nobody uses.
- **Proposed ruling:** Grout lists channels immediately before creating one, and otherwise follows O2. RomM is asked to return the existing `default` channel for a file instead of creating a second one.
- **Ruling:** as proposed (owner, 2026-11-24).

### O4. Comparing native saves that carry a clock

- **RomM** computes an `identity_hash` for every save, ignoring members whose names end in `.rtc`, so a clock tick is not new progress. [`hashing.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/hashing.py#L18-L41)
- **Argosy** reads the server's `identity_hash` only when the save's format is not `native`. For a native save it compares by content hash alone. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L967-L969)
- **Effect:** a native multi-file save with a `.rtc` member that differs only in its clock is a conflict on Argosy's first sync, but RomM treats it as unchanged.
- **Proposed ruling:** Grout uses `identity_hash` for both formats, as RomM defines it. Argosy is asked to do the same.
- **Ruling:** as proposed (owner, 2026-11-24).

### O5. The parent of a "keep mine" push

- **Contract:** after a conflict, keeping the local save is a push "expecting current, which lands on top".
- **RomM** carries forward the parent's states for every core a push does not list. [`manifest.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/manifest.py#L57-L75)
- **Argosy** names its held snapshot as the parent on every push, including keep-mine over a newer current. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L334-L420)
- **Effect:** the new current takes its states from the older held snapshot. States another device pushed since then drop out of the current. They remain in history.
- **Proposed ruling:** Grout leaves the parent out on keep-mine, so the parent is the current. Argosy is asked to do the same.
- **Ruling:** as proposed (owner, 2026-11-24).

### O6. The sigil version that builds neutral saves

- **Argosy** builds neutral saves with sigil at `7d2e26b`, after `2.0.0-rc.2`.
- **Effect:** both clients must build identical neutral units from identical files, or every sync between them looks like a change.
- **Proposed ruling:** Grout moves to the sigil release that contains Argosy's pin and runs the golden tests against it. sigil is asked to tag that commit.
- **Ruling:** as proposed (owner, 2026-11-24). Grout pins sigil at `7d2e26b`, the commit Argosy pins, until sigil tags a release containing it (owner, 2026-12-23).

## Argosy bugs Grout does not copy

These break a rule the contract states. Grout follows the contract, and each is reported to Argosy. Each needs the owner's agreement that Grout does not match it.

- **A1. A claim before the save is written.** Argosy sends `GET /api/snapshots/{id}?hold=true` before it downloads and places the save. If placement fails, RomM believes the device holds a snapshot it never received. Grout downloads, verifies the hash, backs up, places, then claims. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L804-L859) Ruling: Grout does not copy it (owner, 2026-11-24).
- **A2. Placement ignores the save's format.** Argosy chooses sigil restore or a native copy by its own routing for the game, not by the snapshot's `format`, so a native save from another client goes through sigil restore. Grout chooses by `format`. [`SaveDownloader.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/repository/SaveDownloader.kt#L124-L249) Ruling: Grout does not copy it (owner, 2026-11-24).
- **A3. Queued pushes lose hardcore.** Offline and queued pushes always send `is_hardcore: false`. [`SnapshotSyncRouter.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncRouter.kt#L94-L109) Ruling: Grout does not copy it (owner, 2026-11-24).
- **A4. Force upload over another device's save.** The game-details sync button runs the pre-snapshot check over `/api/saves`, then pushes the local save on top of whatever is current. Argosy documents this bug in its own `docs/save-sync-flow.md`. [`SaveSyncRepository.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/repository/SaveSyncRepository.kt#L610-L638) Ruling: Grout does not copy it (owner, 2026-11-24).

## Argosy state gaps Grout does not copy

Argosy syncs states with fewer safeguards than the state sync design asks for. Grout does not copy these, and each is reported to Argosy.

- **G1. No state backups.** `commitBank` overwrites live states and deletes the slots the snapshot lacks without a copy. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L941-L953) Ruling: Grout backs up every state it overwrites or removes under the save backup rules and `save_backup_limit` (owner, 2026-12-23).
- **G2. Only the built-in emulator syncs states.** `liveStates` and `stageBank` return nothing for any other emulator. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L627-L630), [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L894-L897) Ruling: every firmware whose definition has a `[states]` section syncs states, and a host names each game's emulator and core (owner, 2026-12-23).
- **G3. A download silently replaces locally changed states.** When the save is unchanged and the channel moved on, Argosy downloads the current and `stageBank` replaces every slot that differs, including slots changed on the device since the held snapshot. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L224-L229), [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L894-L939) Ruling: when any state changed since the held snapshot (by the definition's `auto_pushes` rule) and differs from the current, Grout records `conflict-states-both-changed` instead of downloading. A held snapshot Grout cannot read counts as changed when the device has states (controller, 2026-12-24).
- **G4. Adopting ignores states.** When the local save equals the current's, Argosy records the current as held and leaves the states as they are, so the next push lists the stale local bank and drops slots another device pushed. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L217-L223), [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L798-L802) Ruling: Grout adopts only when the states agree. Otherwise it decides the game's bank with `decideStates`, against no held bank on first sync and the held bank after, and downloads the differing slots or records `conflict-states-first-sync` or `conflict-states-both-changed`. A download commits the states before it places the save, so a failure between the two leaves a device the next run downloads to (controller, 2026-12-24).
- **G5. The save alone after a failed states push.** When a push carrying states fails, Argosy sends the save again once without its states. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L670-L675) Ruling: Grout does not copy it. A failed push with states fails the line and the next run retries the whole unit (controller, 2026-12-24).

## RomM contract text that does not match RomM's code

Grout follows the code (owner, 2026-11-24). Each is reported to RomM so the contract or the code is corrected.

- **C1. No `SNAPSHOTS` flag.** The heartbeat's `SAVE_SYNC` holds only `SNAPSHOT_RETENTION` and `SNAPSHOT_BRANCH_LIFETIME_DAYS`. Its presence means snapshots are supported, which is how Argosy and Grout detect it. [`heartbeat.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/heartbeat.py#L212-L215)
- **C2. No `PUT /api/snapshots/{id}/devices/{device_id}`.** A device claims a snapshot with `GET /api/snapshots/{id}?hold=true`. [`snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/snapshots.py#L394-L435)
- **C3. No `GET /api/snapshots?current=true&rom_file_id=`.** That route requires `channel_id`. A file's channels and their currents come from `GET /api/channels?rom_file_id=`. [`snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/snapshots.py#L337-L366)
- **C4. Snapshots carry `channel_id`, not a `channel` object.** [`responses/snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/responses/snapshots.py#L70-L92)
- **C5. Uploading a card for conversion takes query parameters.** `POST /api/saves/{id}/content` takes `core`, `option`, `profile`, `companion` and `container_path` as query parameters and only a `container` file part, not a `request` JSON part. [`saves.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/saves.py#L854-L899)
- **C6. RomM never hashes with sigil.** The contract says RomM hashes a unit with sigil when the binding is present. The code always uses the Python rule under [Hashing](#hashing), with a 512 MiB unpacked budget, not 256 MiB. [`assets_handler.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/filesystem/assets_handler.py#L223-L278)
- **C7. Archive entry limit.** The contract says more than 65,536 entries is refused. The code refuses more than 10,000. [`assets_handler.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/filesystem/assets_handler.py#L43-L48)
- **C8. Neutral checks.** The contract says RomM refuses `neutral` on platforms that have no neutral layout. The code refuses it only on FDS and Arcade, and accepts any neutral unit on PS1, PS2, PSP, GameCube, Switch and the other platforms with no layout. [`neutral.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/neutral.py#L31-L93)
- **C9. "Picked last" is not stored.** See [O2](#o2-which-channel-a-device-joins-the-first-time).
- **C10. Hardcore snapshots hold no states.** A hardcore push drops every state, its own and its parent's. The contract does not say so. [`manifest.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/manifest.py#L57-L75)
- **C11. Likely bug: a push without `expected_current_id`.** After a push creates a new current, RomM records the device's latest known snapshot as the old current. A following push that leaves out `expected_current_id` is then refused as `moved_from_older`, where the contract says it becomes the current. Found by reading the code, not by running it. Grout always sends `expected_current_id`. [`write.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/write.py#L718-L832), [`snapshots_handler.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/database/snapshots_handler.py#L1277-L1303)

## Agreed rules

Argosy and RomM agree on these. Each becomes a golden test in Grout.

### Format and shape

- A save is `neutral` when sigil built it from the emulator's files, and `native` when it is the emulator's own files. Argosy pushes `neutral` for every game sigil has a layout for, and `native` for the rest. [`SigilSaveHandler.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/platform/SigilSaveHandler.kt#L618-L625), [`assets.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/models/assets.py#L42-L52)
- Shapes are `SINGLE` (one raw file, never a zip), `MULTI` and `FOLDER` (a zip). [`SigilSaveHandler.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/platform/SigilSaveHandler.kt#L355-L377), [`snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/snapshots.py#L438-L441)
- A neutral `SINGLE` upload is named after its member, for example `save.sram`, because RomM checks that name.
- Shape and format are part of what makes two uploads the same, so a save keeps the shape and format it was first pushed with. [`manifest.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/manifest.py#L78-L95)

### Hashing

- A file that is not a zip hashes as the MD5 of its bytes, lowercase hex.
- A zip whose first entry starts at byte 0 hashes member by member: drop directory entries, sort the names as stored (case-sensitive, by code point), write `name:md5` for each, join with `\n` and no trailing newline, and take the MD5 of that text as UTF-8. Argosy hashes a save folder the same way, with names `<folder>/<relative path>`. [`SaveArchiver.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/SaveArchiver.kt#L1046-L1073), [`assets_handler.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/filesystem/assets_handler.py#L223-L263)
- A neutral unit's hashes are the ones sigil computes for it.
- Two saves are the same when their identity hashes or their content hashes match, subject to [O4](#o4-comparing-native-saves-that-carry-a-clock). [`SnapshotDecision.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotDecision.kt#L3-L6)

### Channels

- The default channel is labelled `default`. Argosy files its own `autosave` and `default` names under it. RomM's migration made a `default` channel for every legacy `autosave` or `default` slot. [`SnapshotChannels.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotChannels.kt#L10-L21), [`legacy.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/legacy.py#L13-L33)
- The client mints the channel's UUID and sends it with the label on the push that creates it.
- A conflict branch that the user keeps as its own channel is labelled `<device name> <YYYY-MM-DD>`, with ` (2)`, ` (3)` and so on when taken. Argosy's device name is the phone's manufacturer and model. [`SnapshotChannels.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotChannels.kt#L23-L31)

### Decisions

Per channel, comparing the snapshot the device holds, the channel's current, and the local save against the hash recorded at the last sync. A missing local save is never a change. [`SnapshotDecision.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotDecision.kt#L29-L61)

| Held | Current | Local | Action |
|------|---------|-------|--------|
| any | none | present | push, expecting none |
| any | none | absent | nothing |
| nothing | exists | absent | download the current |
| nothing | exists | same as current | adopt the current |
| nothing | exists | differs | conflict |
| the current | exists | unchanged | nothing |
| the current | exists | changed | push, expecting the current |
| an older one | exists | unchanged | download the current |
| an older one | exists | changed, same as current | adopt the current |
| an older one | exists | changed, differs from current | conflict |

### Push

- `POST /api/snapshots?device_id=<id>`, multipart with a `manifest` JSON part and only the parts RomM lacks.
- Always send `expected_current_id`, as a number or as `null` for an empty channel.
- `400 {"missing": [...]}`: send again once with the listed parts. [`SnapshotPusher.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotPusher.kt#L42-L63)
- A state goes in the part `state:<core>:<slot>`, and its manifest hash is that file's content hash under [Hashing](#hashing). [`write.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/write.py#L445-L485), [`assets_handler.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/filesystem/assets_handler.py#L464-L475)
- `missing` names a state by its part name, as in `{"missing": ["save", "state:mgba:auto"]}`. [`write.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/write.py#L386-L409)
- `404 {"detail": "Parent snapshot not found"}`: send again once without `parent_snapshot_id`.
- `200`: the push matched the current. The device now holds it, and the local hash becomes the recorded one.
- `409` with `current`, `branch` and `reason`: the channel moved on and the push was kept as a branch. This is a conflict for the user.
- `409 {"hardcore_downgrade": true}`: a softcore save over a hardcore current. It is never approved automatically. Approval sends again with `approve_hardcore_downgrade: true`. [`snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/snapshots.py#L572-L594)
- `is_hardcore` reports the session's hardcore mode. A save pushed with a different flag from the current is a new snapshot even when the bytes are the same.

### States

- States travel in the same snapshot as the save: the manifest lists `states` beside `save`, and `save` is left out when the device has none, so RomM carries the parent's save. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L731-L765), [`snapshots.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/endpoints/snapshots.py#L147-L168)
- Slots are named `auto` and `0` to `9`. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L864-L871), [`LibretroStateSlots.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/libretro/LibretroStateSlots.kt#L9-L12)
- Banks are keyed by the raw libretro core id, such as `mgba` or `fceumm`, the core the push names in `core`. A listed core replaces the parent's bank and a slot left out is deleted. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L627-L648), [`manifest.py`](https://github.com/rommapp/romm/blob/f4faf6aee73f836d048c4b7fb1c7f6e1f3c009ad/backend/handler/snapshots/manifest.py#L33-L41)
- The auto state alone makes no snapshot. With the save unchanged, Argosy pushes states only when a numbered slot differs from the held bank. The auto state travels with the next save or numbered slot push. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L297-L306) Grout makes this the default of the definition's `auto_pushes` (owner, 2026-12-23).
- A game with no save on the device and none held is decided on its states with `decideStates`, comparing the held bank, the current's bank and the local bank for the game's core. [`SnapshotDecision.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotDecision.kt#L63-L99), [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L265-L295)

    | Held | Current | Local states | Action |
    |------|---------|--------------|--------|
    | any | none | none | nothing |
    | any | none | some | push, expecting none |
    | nothing | exists | none | download the current |
    | nothing | has a save | not all held by the current | conflict |
    | nothing | has a save | all held by the current | download the current |
    | nothing | no save | same as current | adopt the current |
    | nothing | no save, no states | some | push, expecting the current |
    | nothing | no save | not all held by the current | conflict |
    | nothing | no save | all held by the current | download the current |
    | the current | exists | changed | push, expecting the current |
    | the current | has states | none | download the current |
    | the current | exists | unchanged | nothing |
    | an older one | exists | changed, same as current | adopt the current |
    | an older one | exists | changed, differs from current | conflict |
    | an older one | exists | unchanged or none | download the current |

- A download stages the bank before anything moves: `stageBank` keeps slots whose hash already matches and fetches the rest into a staging folder, and `commitBank` renames them into place, then deletes every local slot the snapshot lacks. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L894-L953)
- A hardcore snapshot's bank is empty, so a download of it empties the local slots. [`SnapshotSyncEngine.kt`](https://github.com/rommapp/argosy-launcher/blob/fb75216c894258eff3961c5c0267320cea4d91c8/app/src/main/kotlin/com/nendo/argosy/data/sync/snapshot/SnapshotSyncEngine.kt#L900-L904) Grout makes this the default of the definition's `hardcore_download`, `clear`, with `keep` leaving local states alone (owner, 2026-12-23).
