# Death and respawn

The owner's decision: **death is safe.** You lose no items, XP or levels.

- When your HP reaches 0, a death animation plays and creatures lose interest in you (they walk home and heal). While you're down you can still chat and change stance, but nothing else.
- After 3 s (`data/combat.json` `death.respawn_ms`) you reappear at the **nearest respawn point in the same region** (a camp fire), with full HP. Respawn points are placed in Godot as `RespawnPoint` markers; nearest is a straight-line 3D distance from where you fell.
- Logging out while you're down saves you at that respawn point with full HP, as if you'd got up.
- A creature that dies drops its loot for the player who did the most damage, its body lies there for 2.5 s, and it comes back at its spawn after its respawn time.
- Everything you were carrying and wearing stays with you. Active potion boosts end.
- Boss lairs (later) may send you to the entrance instead.

Death is still meant to sting a little, through lost time, travel back, and food spent. That's why safe death works: it costs time, not items.
