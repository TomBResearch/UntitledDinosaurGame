package content

import (
	"fmt"
	"sort"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// checkQuestLinks checks that quests and dialogue name each other correctly (docs/design/quests.md):
//   - every quest a dialogue names (a quest condition, start_quest or set_stage) is in data/quests/;
//   - every NPC a quest stage names (talk, bring, use on an NPC) is in data/npcs/;
//   - a talk stage's option is the id (or number) of an option in that NPC's dialogue.
//
// Without these a typo would leave a quest that can't be started or can't move on, found only by
// playing it.
func checkQuestLinks(quests *quest.Catalog, talk *dialogue.Catalog) []error {
	var problems []error
	for _, d := range talk.Dialogues() {
		for _, n := range nodesByID(d) {
			where := fmt.Sprintf("dialogue/%s.json: node %q", d.ID, n.ID)
			for _, b := range n.Branch {
				problems = append(problems, unknownQuests(where, b.If, nil, quests)...)
			}
			for _, o := range n.Options {
				problems = append(problems, unknownQuests(fmt.Sprintf("%s option %s", where, o.Label), o.If, o.Do, quests)...)
			}
		}
	}
	for _, q := range quests.All() {
		for i, s := range q.Stages {
			t := s.Until
			if t.NPC == "" {
				continue
			}
			npc := talk.NPC(t.NPC)
			where := fmt.Sprintf("quests/%s.json: stages[%d]", q.ID, i)
			switch {
			case npc == nil:
				problems = append(problems, fmt.Errorf("%s: unknown NPC %q (data/npcs/)", where, t.NPC))
			case t.Option != "" && !hasOption(npc.Dialogue, t.Option):
				problems = append(problems, fmt.Errorf("%s: %s's dialogue (%s) has no option %q", where, t.NPC, npc.Dialogue.ID, t.Option))
			}
		}
	}
	return problems
}

func unknownQuests(where string, conds []dialogue.Cond, effects []dialogue.Effect, quests *quest.Catalog) []error {
	var problems []error
	for _, c := range conds {
		if c.Kind == dialogue.CondQuest && quests.Get(c.Quest) == nil {
			problems = append(problems, fmt.Errorf("%s: unknown quest %q (data/quests/)", where, c.Quest))
		}
	}
	for _, e := range effects {
		if (e.Kind == dialogue.EffectStartQuest || e.Kind == dialogue.EffectSetStage) && quests.Get(e.Quest) == nil {
			problems = append(problems, fmt.Errorf("%s: unknown quest %q (data/quests/)", where, e.Quest))
		}
	}
	return problems
}

// hasOption says whether a dialogue has an option with this label (its id, or its number if it has
// none): what the dialogue engine reports when it's picked.
func hasOption(d *dialogue.Dialogue, label string) bool {
	for _, n := range d.Nodes {
		for _, o := range n.Options {
			if o.Label == label {
				return true
			}
		}
	}
	return false
}

// nodesByID is a dialogue's nodes in id order, so problems come out the same every run.
func nodesByID(d *dialogue.Dialogue) []*dialogue.Node {
	out := make([]*dialogue.Node, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
