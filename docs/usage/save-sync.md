# Save Sync Guide

Save Sync keeps your game saves synchronized between your RomM server and your handheld device.

---

## Getting Started

Save Sync needs a device registered with your RomM server so it can track which saves belong to which device.

If you signed in with **Device Pairing** (RomM 5.0+), your device is registered automatically as part of pairing:
there's no separate step, and the **Sync** button (`Y`) is available on the main menu right away.

If your device isn't registered yet (for example, you signed in with a **Pairing Code**), open **Save Sync** from
Settings and choose **Register Device**, then enter a device name. The **Sync** button (`Y`) then appears on the main
menu, giving you quick access to the Sync Menu.

---

## Sync Menu

Press `Y` from the main menu to open the Sync Menu. It contains:

- **Sync Now** - Run a manual save sync
- **Synced Games** - Browse games that have been synced on this device, grouped by platform. From here you can view save details and manage save slots for individual games.
- **View History** - See a chronological log of all sync actions (uploads, downloads) for this device

---

## How It Works

When you run Save Sync, Grout:

1. Checks server connectivity
2. Scans your device for games and their save files
3. Matches them with corresponding ROMs in RomM
4. Hashes each save and sends the list to the server's sync orchestrator
5. Executes the plan the server returns (uploads, downloads, conflicts)
6. Prompts you to resolve any conflicts

> [!NOTE]
> Save downloads only apply to games present on your device. If a ROM exists in your RomM library but is not on
> the device, its saves will not be downloaded. Local saves are still uploaded even if the ROM file itself has
> been removed from the device.

---

## ROM Matching

For Save Sync to work, Grout must match your local save files with ROMs in your RomM library.

Grout matches by **platform and filename** - the local save filename (without extension) is matched against the
filenames of the ROMs in your RomM library for the same platform. Any of a multi-file game's alternative versions
counts as a match, and when no exact match is found Grout falls back to a forgiving case-insensitive comparison.
PSP saves, which live in directories, are matched by their Game ID instead of filename.

> [!TIP]
> For the best experience, keep your local ROM filenames consistent with the names in your RomM library.

---

## Sync Logic

Sync decisions are made by your RomM server (RomM 4.9+), not on the device. Grout
hashes each local save and sends the list to the server's sync orchestrator, which
compares it against the server's record of this device and returns a plan: for each
save an **upload**, a **download**, a **conflict**, or nothing to do.

### Uploads

Local saves the server doesn't have yet, or whose content changed since the last
sync, are uploaded. If a local save is byte-identical to what was previously
downloaded from the server, the upload is skipped: the content is already there.
The server timestamps stored saves; your local filenames are left untouched.

### Downloads

When the server has a newer save for this device:

- The current local save is backed up to `.backup/` within the platform's save directory
- If the backup fails, the download is aborted to protect your local save
- The RomM save is downloaded to your device

Downloads only apply to games actually present on the device. On a fresh install
(or after reflashing your SD card), Grout additionally asks the server for saves of
games that have no local save yet, so your saves come back automatically.

### Conflicts

When both the local and the server save have changed since the last sync, the item
is flagged as a conflict. You'll be shown a conflict resolution screen where each
item defaults to **Skip**; nothing is overwritten unless you actively choose
**Keep Local** or **Keep Remote**.

Use `Left/Right` to choose a resolution for each game, then press `Start` to apply.
Pressing `B` cancels; unresolved conflicts are offered again on the next sync.

### No matching ROM in RomM

Save files that can't be matched to a ROM in your RomM library are skipped.

> [!IMPORTANT]
> The filename of the save will match the local filename of the ROM. This will allow you to have a ROM file duplicated
> locally under two names to handle two different saves (e.g. a Nuzlocke run in Pokemon alongside a vanilla
> playthrough).

---

## Save Slots

Save slots let you manage multiple save versions for a single game on RomM. By default, all saves use the "autosave" slot, but you can create named slots and switch between them.

### Switching Slots

You can change which slot a game syncs to from two places:

- **Game Options** - From the game details screen, press `Y` to open Game Options. The **Save Slot** setting shows all available slots plus a **New Slot...** option.
- **Synced Games** - From the Sync Menu, open **Synced Games**, navigate to a game, and press `Y` on the detail screen to change the save slot.

Use `Left/Right` to cycle through available slots. Changing to a different slot triggers a sync automatically.

### Creating a New Slot

Select **New Slot...** from the slot selector to create a new named slot. An on-screen keyboard will appear where you can type the slot name. When you confirm, Grout immediately uploads your local saves to the new slot on RomM.

### Multi-Slot Downloads

When downloading saves for the first time from a game that has multiple slots on RomM, Grout shows a slot selection screen. This lets you choose which slot to download from. The game name is prefixed with its platform slug (e.g., `[gba] Pokemon Emerald`) so you can identify games across platforms.

Use `Left/Right` to pick a slot for each game, then press `Start` to confirm. Pressing `B` skips those downloads.

### Slot Preferences

Your slot preferences are stored in `save_slots.json`, separate from the main config file. Each entry maps a ROM ID to the preferred slot name. Games without a preference default to the "autosave" slot.

---

## Backup Retention

When Grout downloads a newer save from RomM, it backs up your current local save to a `.backup/` directory. You can
control how many backups are kept per game in **Settings > Save Sync > Save Backups**:

- **5** / **10** / **15** - Keep the N most recent backups per game, automatically deleting older ones
- **No Limit** - Keep all backups (default)

---

## Syncing on Game Launch (muOS)

On muOS, Grout can sync a game's saves on its own, right before the game starts and right after it exits. Turn it on in
**Settings > Save Sync > Sync on Game Launch**. The change takes effect when you leave Grout.

When it's on:

- **Before the game starts**, a newer save from RomM is downloaded (your local save is backed up first, as usual).
- **After the game exits**, the save you just made is uploaded.
- Only that game's save files are synced, so the delay stays short however large your library is. Save states are
  not synced.
- If the device isn't connected to a network, the game starts right away and nothing is synced.
- If it is connected but RomM doesn't answer within 5 seconds, the game goes on without syncing. Run **Sync Now** later
  to catch up. The same goes for the sync after the game exits.
- Nothing is asked while you play: a **conflict**, or a first download with several **save slots** to choose from, is
  left alone and offered again the next time you run **Sync Now** from Grout.
- Games that aren't in your RomM library are skipped.

What happened on each launch is written to `logs/sync.log` in Grout's folder.

> [!NOTE]
> Grout adds a `prep` and a `done` step to each core in muOS's `core.json`
> (`/opt/muos/share/info/manifest/core.json`). A copy of the original is kept next to it as `core.json.grout-backup`.
> A core that already has a `prep` or `done` step of its own keeps it, so that half of the sync is skipped for that
> core. Turning the setting off takes Grout's steps out again. Each time you leave Grout the steps are checked, so they
> come back after a muOS update replaces `core.json`.

---

## Syncing on Startup and Shutdown (muOS)

On muOS, Grout can also sync when the system starts and when it shuts down, without opening Grout. Turn each one on in
**Settings > Save Sync**: **Sync on Startup** and **Sync on Shutdown**. The changes take effect when you leave Grout.

> [!IMPORTANT]
> muOS runs these only with **Settings > Advanced > User Init Scripts** turned on in muOS.

**Sync on Startup** runs in the background once the system has booted:

- It waits up to a minute for Wi-Fi to connect, then gives RomM 5 seconds to answer. If either doesn't happen, nothing is
  synced until the next time.
- It syncs every game, like **Sync Now**: newer saves from RomM are downloaded and your changed saves are uploaded.
- If you start a game before it's done, that game's save is left alone: the emulator is still using it.

**Sync on Shutdown** uploads the saves you changed while the system powers off:

- Nothing is downloaded: muOS gives a shutdown step only about 10 seconds, and a download cut short could leave a broken
  save. Newer saves from RomM come down on the next startup or launch.
- If the device isn't connected to a network, it powers off right away. If RomM doesn't answer within 5 seconds, it
  powers off without syncing.
- **muOS 2606 has no shutdown step for apps to use**, so the option only shows up on a muOS version that has one.

As with launch syncing, nothing is asked: conflicts and save slot choices wait for the next **Sync Now**, and what
happened is written to `logs/sync.log` in Grout's folder.

> [!NOTE]
> Grout puts a `grout-sync.sh` script in muOS's user scripts on the SD card: `MUOS/init` on muOS 2606, and
> `MUOS/hook/startup` and `MUOS/hook/shutdown` on newer muOS. Turning a setting off removes its script. With
> **Sync on Startup** on, Grout also adds the launch steps described in
> [Syncing on Game Launch](#syncing-on-game-launch-muos), only to know which game is being played.

---

## Sync Results

After syncing, you'll see a summary showing:

- **Downloaded saves** - Saves transferred from RomM to your device
- **Uploaded saves** - Saves transferred from your device to RomM
- **Conflicts** - Saves that required manual conflict resolution
- **Errors** - Any problems that occurred during sync

---

## Save Directory Mapping

Some platforms have multiple emulators available (e.g., GBA on muOS), each with its
own save directory. Grout syncs one save directory per platform.

To choose which emulator's save directory a platform syncs with:

1. Open **Settings > Save Sync > Save Mapping**
2. Use `Left/Right` to pick the save directory for each platform
3. Press `Start` to save your selection

Only platforms with more than one emulator save directory are listed. Selecting the
default entry clears the override.

On muOS versions with the Pickles frontend, muOS decides per ROM folder whether Pickles or
RetroArch runs it, and Grout follows that. A folder on Pickles syncs with Pickles' save
directory for its core, listed as **Pickles (core)**. To use RetroArch for a folder, assign it
a RetroArch core in muOS.

> [!IMPORTANT]
> **Kid Mode Impact:** When Kid Mode is enabled, the Settings and Game Options
> screens are hidden, so save mappings and save slots can't be changed while it
> is active.

---

## Important Notes

### Save files only

Save Sync works with save files, **NOT** save states. Save states are emulator-specific snapshots that require both
sides to use the same emulator and sometimes even the same version.

### Supported save formats

Grout supports a wide range of save file extensions: `.srm`, `.sav`, `.dsv`, `.mcr`, `.mcd`, `.brm`, `.eep`, `.sra`,
`.fla`, `.mpk`, and `.nv`.

We have this filter in place as some CFWs place the save files alongside the ROM files.

If you notice that a save that is not being synced has an extension not in this list, please [create an issue on GitHub](https://github.com/rommapp/grout/issues/new?template=bug-report.md).

On NextUI, a downloaded save is named the way the **Save format** setting says, whatever it was called on the server:
`Game.gba.sav` for MinUI (the default), `Game.srm` for RetroArch, and `Game.sav` for Generic.
MinUI has no such setting and always uses `Game.gba.sav`, so that is how saves are written there.

### Dreamcast (Flycast)

Flycast has no `.srm`: it keeps saves on virtual memory cards (VMUs). Where those cards live depends on the
`reicast_per_content_vmus` core option (**Per-Game VMUs** in RetroArch's Quick Menu > Core Options), and Grout
can only sync them when each game has its own card:

- `"disabled"`: every game shares the same cards, `vmu_save_A1.bin` and so on, kept in RetroArch's system (BIOS)
  folder under `dc/`. The saves folder then only holds a `.ldci` file, which records the last disc used, not a save.
  A shared card can't be tied to a single game, so **nothing is synced**. This is the default on muOS and Spruce.
- `"VMU A1"`: each game gets its own A1 card in the saves folder, `Game.A1.bin`. **Synced.**
- `"All VMUs"`: each game gets one card per controller port, `Game.A1.bin` to `Game.D1.bin`. Grout syncs the **A1**
  card only, which is where games save; the others are blank cards and are ignored. This is forced on Knulli and
  Batocera.

To sync Dreamcast saves on a firmware that defaults to `"disabled"`, set the option to `"VMU A1"`. Saves already on
the shared card are not moved to the new per-game cards. Downloaded saves are only loaded by Flycast once the option
is changed.

A downloaded Dreamcast save is always written as `Game.A1.bin` so Flycast picks it up.

Recent Flycast builds (v2.5 and later, the default Dreamcast core on Knulli and Batocera outside of
H700/A133/RK3326 devices) name per-game cards after the disc's product ID instead, e.g. `T-8111N.A1.bin`. Those
files are not matched to their game yet. A save downloaded by Grout as `Game.A1.bin` is still loaded by these
builds, which rename it to the product ID on first launch.

### Syncs can be obscured by autoload { data-toc-label="Autoload Warning" }

If you use save states with autoload enabled, the emulator will load the state instead of the save file. To use synced
saves:

- Use the in-game menu to reset the emulator, forcing the save to be used
- Disable autoload for save states
- Delete the save state after downloading a synced save

### User-specific

Saves are tied to your RomM user account. If you share your RomM account with others, your saves will also be shared.

---

## Related

- [Settings Reference](settings.md) - Configure Save Sync options
- [User Guide](guide.md) - Complete feature documentation
- [Quick Start Guide](../getting-started/index.md) - Get up and running quickly
