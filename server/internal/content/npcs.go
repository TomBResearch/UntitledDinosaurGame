package content

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
)

// loadDialogue builds the NPC types and dialogues, and checks each NPC's look against
// data/appearance.json.
func (c *Content) loadDialogue(npcFiles []named[dialogue.NPCFile], dialogueFiles []named[dialogue.File]) []error {
	dfiles := make([]dialogue.NamedFile, len(dialogueFiles))
	for i, f := range dialogueFiles {
		dfiles[i] = dialogue.NamedFile{Name: f.name, File: f.file}
	}
	nfiles := make([]dialogue.NamedNPCFile, len(npcFiles))
	for i, f := range npcFiles {
		nfiles[i] = dialogue.NamedNPCFile{Name: f.name, File: f.file}
	}
	skill := func(id string) bool { _, ok := c.SkillSet.Index(id); return ok }
	var problems []error
	c.Dialogue, problems = dialogue.NewCatalog(dfiles, nfiles, dialogue.Content{Items: c.Items, Skill: skill, MaxLevel: c.Progression.MaxLevel})
	if c.Appearance == nil {
		return problems
	}
	for _, f := range npcFiles {
		if problem := c.checkNPCLook(f.file.Model.Look); problem != "" {
			problems = append(problems, fmt.Errorf("%s: model.look %s", f.name, problem))
		}
	}
	return problems
}

// checkNPCLook says what's wrong with an NPC's look ({bodyType, skinTone, hairStyle, hairColour,
// beard}, as a character's), or "" if nothing is. A part left out is the default look's.
func (c *Content) checkNPCLook(look map[string]string) string {
	raw, err := json.Marshal(look)
	if err != nil {
		return err.Error()
	}
	l := c.Appearance.Default
	if err := json.Unmarshal(raw, &l); err != nil {
		return err.Error()
	}
	for key := range look {
		switch key {
		case "bodyType", "skinTone", "hairStyle", "hairColour", "beard":
		default:
			return fmt.Sprintf("has unknown part %q", key)
		}
	}
	if !c.Appearance.Valid(l) {
		return "isn't made of choices in appearance.json"
	}
	return ""
}

// clientNPC is what the client knows about an NPC type: what to call it and how to draw it. Which
// dialogue it has, and everything in it, stays on the server.
type clientNPC struct {
	ID      string                `json:"id"`
	Name    string                `json:"name"`
	Examine string                `json:"examine"`
	Model   dialogue.NPCModelFile `json:"model"`
}

// emitNPCs writes npcs.json: every NPC type's client-safe fields, sorted by id.
func (c *Content) emitNPCs(dir string) error {
	out := struct {
		About string      `json:"about"`
		NPCs  []clientNPC `json:"npcs"`
	}{About: "Generated from data/npcs/ by dataval -emit-client. Don't edit.", NPCs: []clientNPC{}}
	names := make([]string, 0)
	for name := range c.files {
		if strings.HasPrefix(name, "npcs/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var f dialogue.NPCFile
		if err := json.Unmarshal(c.files[name], &f); err != nil {
			return err
		}
		out.NPCs = append(out.NPCs, clientNPC{ID: f.ID, Name: f.Name, Examine: f.Examine, Model: f.Model})
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "npcs.json"), append(b, '\n'), 0o644)
}
