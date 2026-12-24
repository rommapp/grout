# Sync reason codes

Every save sync decision returns one of these reason codes.

## nothing

| Code | Meaning |
|---|---|
| `nothing-no-save` | The channel has no current and the device has no save. |
| `nothing-up-to-date` | The device holds the current and its save is unchanged. |
| `nothing-states-up-to-date` | The device holds the current and its save states are unchanged. |

## push

| Code | Meaning |
|---|---|
| `push-empty-channel` | The channel has no current; the device's save becomes it. |
| `push-local-changed` | The device holds the current and its save changed since. |
| `push-states-empty-channel` | The channel has no current, or the current holds no save states; the device's states become them. |
| `push-states-changed` | The device holds the current and only its save states changed since. |

## adopt

| Code | Meaning |
|---|---|
| `adopt-matches-current` | First sync on this device; its save already equals the current. |
| `adopt-changed-to-current` | The channel moved on and the device's save changed to equal it. |
| `adopt-states-match-current` | The device's save states already equal the current's. |

## download

| Code | Meaning |
|---|---|
| `download-first-sync` | First sync on this device, which has no save. |
| `download-local-missing` | The device holds the current but its save is gone. |
| `download-server-ahead` | The channel moved on and the device's save is unchanged. |
| `download-states-first-sync` | First sync on this device; the current holds every local save state, or the device has none. |
| `download-states-local-missing` | The device holds the current but its save states are gone. |
| `download-states-server-ahead` | The channel moved on and the device's save states are unchanged. |

## conflict

| Code | Meaning |
|---|---|
| `conflict-first-sync` | First sync on this device; its save differs from the current. |
| `conflict-both-changed` | The channel moved on and the device's save changed too. |
| `conflict-moved` | A push lost a race: the channel moved on from the current it expected. |
| `conflict-moved-from-older` | A push lost a race: it built on a snapshot older than the current it expected. |
| `conflict-hardcore-downgrade` | A softcore save would replace a hardcore current. |
| `conflict-states-first-sync` | First sync on this device; its save states differ from the current's. |
| `conflict-states-both-changed` | The channel moved on and the device's save states changed too. |

## skip

| Code | Meaning |
|---|---|
| `needs-channel-choice` | The channel this device was set to use is gone; pick another. |
| `needs-sigil-choice` | sigil found more than one place the save could be: alternates, profiles or an ambiguous card. |
| `untracked` | The file on the card matches no game in RomM. |
| `unsupported` | The current is a multi-file or folder save in the other format, which Grout cannot place. |
| `skip-legacy-saves` | The channel has no current and RomM holds saves for the game from before channels. |
| `failed` | Reading, sending or placing the save failed; the line says why. |
