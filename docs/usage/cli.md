# Command Line

Grout can run without its screen. A firmware's own scripts can call it to sync a game's save right before the game starts and right after it exits, or to sync every game before the device powers off. Each command prints its result as JSON and says through its exit code whether anything needs you.

The command line is the same Grout binary, started with arguments. Run it the way Grout's launch script runs it:

- from Grout's own folder (the one holding its settings and library), since Grout keeps its data in the folder it runs from. Run from anywhere else, it finds no settings, exits 5, and leaves a new, empty data folder behind there;
- with the binary that launch script starts for the device (on Spruce, `grout32` or `grout64`) and the same environment (`CFW`, `PLATFORM`, `LD_LIBRARY_PATH`), so it finds its libraries and the firmware it runs on.

The examples below write `grout` for that binary.

Before syncing, sign in to RomM and register the device in Grout (pairing does both). The commands sync the games Grout knows are on the card, so open Grout or run a library scan after copying ROMs by hand.

---

## Sync commands

Every game-scoped command names the game by exactly one of `--path` (the ROM's path on the card, as Grout recorded it) or `--game` (RomM's game id). A hook usually knows the path.

### Sync one game

```sh
grout sync rom --path "/mnt/SDCARD/Roms/GBA/Pokemon Emerald (USA).gba" --phase pre
```

`--phase` is `all` (the default), `pre` or `post`. `pre` is for a hook that runs before the game starts: it brings in a newer save from RomM and holds back any upload. `post` is for a hook that runs after the game exits: it sends the new save and holds back any download. `all` does both.

### Sync every game

```sh
grout sync all
```

Syncs every game on the card. ROMs that match no game in RomM are listed in the output but do not change the exit code.

### Settle a conflict

```sh
grout sync resolve --path "/mnt/SDCARD/Roms/GBA/Pokemon Emerald (USA).gba" --choice keep-local
```

`keep-local` sends the save on the card to RomM as the newest. `keep-remote` replaces the save on the card with RomM's, keeping a backup of the one it replaces.

### Choose a channel

```sh
grout sync channels --path "/mnt/SDCARD/Roms/GBA/Pokemon Emerald (USA).gba"
grout sync choose --path "/mnt/SDCARD/Roms/GBA/Pokemon Emerald (USA).gba" --channel 3f1c2a9e-...
```

`sync channels` lists the game's save channels on RomM and marks the one this device uses. `sync choose` switches the device to another channel and syncs the game with it.

### Try without changing anything

Add `--dry-run` to `sync rom`, `sync all` or `sync resolve` to see what would happen. Nothing is written to the card or sent to RomM, and the exit code says whether the real run would need you.

---

## Exit codes

| Code | Meaning | What a hook can do |
|---|---|---|
| 0 | Everything synced, or had nothing to do | Carry on |
| 1 | The command was used wrong (a missing or unknown flag, both `--path` and `--game`, or for `resolve`, `choose` and `channels` a path Grout has no game at) | Fix the call |
| 2 | RomM could not be reached, or a local file or database failed | Carry on, sync again later |
| 3 | A conflict is waiting: the card and RomM both changed | Ask the user, then `sync resolve` |
| 4 | The RomM server is too old for save sync | Tell the user to update RomM |
| 5 | Grout is not set up: no server, no sign-in, or no registered device | Open Grout |
| 6 | RomM rejected the sign-in | Open Grout and sign in again |
| 7 | Grout is busy with a sync, refresh or scan | Try again shortly |
| 8 | Another Grout is using the same data | Wait for it to finish |
| 9 | The command was cancelled | Nothing |
| 10 | A channel choice is needed | `sync channels`, then `sync choose` |
| 11 | Grout found more than one place the save could be and will not guess | Open Grout |
| 12 | A save from another device is in a form Grout cannot place here | Nothing; the save stays on RomM |
| 13 | Some saves failed to sync; the output says why | Sync again later |
| 14 | The ROM matches no game in RomM (also `sync rom` on a path Grout has no game at) | Nothing to sync for it |
| 15 | More than one of 3 and 10 to 14 happened | Read the output |

---

## Output

A command used wrong (exit 1 before Grout opens) prints its error and usage on standard error and nothing on standard output. Otherwise each command prints one JSON object on standard output: `{"ok": true, "result": ...}`, or `{"ok": false, "error": {...}}` with a partial `result` when a sync stopped part way. The result of a sync is a report with one line per game, giving the save's location, the channel, the hashes compared, what Grout decided and why. The field names, values and reason codes are listed in the [contract reference](../library/contract.md) under `sync.run`, `sync.resolve`, `sync.choose_channel` and `sync.channels`.
