package region

import (
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// XP and levels (docs/design/progression.md). This is the API the region's other systems use:
// gathering and processing (M2), combat (M3) and quests grant XP with grantXP, and requirements
// (equipping an item, using a node) ask levelOf. Everything here runs on the tick goroutine.

// grantXP gives player e amount XP in skill (an index into Config.Skills), capped at max_xp. If it
// added any, the player gets xp_gained in this tick's frame, followed by level_up if their level
// rose (one level_up per grant, carrying the new level, even if it was worth several levels), and
// maximum HP and the combat level follow the new level (levelledUp). The new XP is saved with the next periodic save, or when they leave.
func (r *Region) grantXP(e *entity, skill int, amount int64) skills.Gain {
	g := e.skills.Grant(skill, amount)
	if g.Amount == 0 {
		return g
	}
	e.xpChanged = true
	r.Stats.XPGrants++
	r.mXP = proto.XPGained{Skill: uint8(skill), Amount: uint32(g.Amount), XP: uint32(g.XP)}
	e.out = mustAppend(e.out, &r.mXP)
	if g.LevelledUp() {
		r.Stats.LevelUps++
		r.mLevel = proto.LevelUp{Skill: uint8(skill), Level: uint8(g.To)}
		e.out = mustAppend(e.out, &r.mLevel)
		r.levelledUp(e, skill, g.To)
	}
	return g
}

// levelOf is player e's level in the skill with this id (data/skills.json), or false if there's no
// such skill.
func (r *Region) levelOf(e *entity, skill string) (int, bool) {
	return e.skills.LevelOf(skill)
}

// totalLevel is the sum of player e's levels in every skill.
func (r *Region) totalLevel(e *entity) int {
	return e.skills.Total()
}
