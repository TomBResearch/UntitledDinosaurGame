# Characters

What a player's characters are, and how they're made. The API rules are in [backend.md](../architecture/backend.md#routes); the screens are in [client.md](../architecture/client.md#characters-worlds-and-joining).

## Slots

- Up to **3 characters** per account, one per slot. A character is the same on every world.
- Only one character per account can be in a world at a time.

## Names

Decided on 2026-11-23 ([backend.md](../architecture/backend.md#routes) has the full rules):
- 3–12 characters: plain letters `A–Z` and numbers `0–9`, with single spaces between words.
- Unique in the game, ignoring case. Checked against the same word filter as platform usernames, plus the chat filter, and staff-like names are reserved.
- A character can be renamed once every 30 days. The old name is held for the character for 30 days.
- Deleting a character needs its name typed to confirm. Its name is held for 7 days, until the character is removed for good.

## Appearance

Open question S2, answered by the owner on 2026-11-25: **body type, skin tone, hair style, hair colour and beard**. More looks come later through items.

The choices are content, in [`data/appearance.json`](../../data/appearance.json). The API refuses an id that isn't in the file, and the client reads the same file to show the choices and draw them. The first set:

| Part | Choices |
|---|---|
| Body type | Sturdy, Lean, Broad (each has its own width and height; the width is built into its model) |
| Skin tone | Tone 1 to Tone 6, light to dark |
| Hair style | Shaggy, Short, Long, Topknot, Bald |
| Hair colour | Black, Dark brown, Brown, Auburn, Blond, Grey |
| Beard | None, Stubble, Short, Long |

- `default` in the file is how a character with no valid choice is drawn, and dev players too unless their dev ticket names a look ([networking.md](../architecture/networking.md#dev-tickets)).
- **Everyone sees your look.** The API puts it in your join ticket, the world sends it to every player who sees you (`entity_enter`), and each client draws it from its own copy of the file.
- **Adding a choice:** add it to the file. A colour needs only its `colour`: the model takes skin and hair colours from the data ([art.md](art.md#colour)). A new body type, hair style or beard also needs its part in the caveman's model script (`assets-src/models/caveman.py`: `SHAPES`, `HAIR` or `BEARDS`) and a rebuild (`tools/build-models.py`). The client's tests check every listed option has a part. Any change to the file makes the caveman's `.glb` stale until it's rebuilt, since body widths are built into it.
- **Removing a choice** doesn't break old characters: they keep the id, and are drawn with the default for that part. But players lose that look, so it's the owner's call.
- The caveman was a capsule with box pieces until M7's art pass, which replaced it with a real model drawn from the same ids ([art.md](art.md#the-caveman)).

## Starting gear

Every character starts in a **pelt loincloth**, drawn on the model. Items don't exist until M2, so for now it's part of the look, not an item. The placeholder's club is gone: the first weapon is the bone club in M3.

## Not yet

- Combat level on the character list. Combat level itself is decided (C2, [combat.md](combat.md#decided-by-the-owner-2026-12-02)) and shown in the world; the API's character list doesn't carry it yet.
