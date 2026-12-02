package region

// heal gives a player back up to amount HP, never above their maximum, and returns how much it
// healed (0 if they're dead or full).
//
// STUB until the combat task (M3: melee, creatures, HP and death) lands players' HP: its heal, with
// this same signature, lives in combat.go and also sends own_hp and hp_changed. Until then everyone
// is always at full HP, so food heals nothing. Whichever of the two PRs merges second deletes this
// file.
func (r *Region) heal(*entity, int32) int32 { return 0 }
