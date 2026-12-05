package navmesh

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
)

// RegionFormat is the region file format version this loader reads.
const RegionFormat = 2

// Region is one data/regions/<region_id>.region.json file, written by client/tools/export_region.gd.
// Never edit these by hand: change the scene and re-export (ADR 0004).
type Region struct {
	ID string
	// SourceHash is the SHA-256 (hex) of the region scene it was exported from.
	SourceHash    string
	Mesh          *Mesh
	PlayerSpawns  []Vec3
	RespawnPoints []Vec3
	// Banks are where players stand to use a bank (a Stash Cave), in scene-tree order: a client names
	// one by its index here.
	Banks []Vec3
	// Stations are the things players make things at (camp fires, knapping stones; data/stations.json),
	// in scene-tree order. A client names one by its kind and its index among the stations of that kind.
	Stations []Station
	// ResourceNodes are the trees, rocks and dig sites: a node type (data/nodes/) at a point within the
	// snap radius of the navmesh.
	ResourceNodes []ResourceNode
	// CreatureSpawns are where creatures live: a creature type (data/creatures/), how many, and the
	// spawn's own wander radius and respawn time (0: the creature's).
	CreatureSpawns []CreatureSpawn
	// NPCs are the people placed in the region: an NPC type (data/npcs/) at a point within the snap
	// radius of the navmesh, facing Yaw.
	NPCs []NPC

	// QuestAreas are the QuestTrigger areas: named boxes and cylinders that quests use for "reach a
	// place" and "kill inside a place" (docs/design/quests.md). Ids are unique in the region.
	QuestAreas []QuestArea
	// Markers whose fields are read by the tasks that use them, so they're kept raw here. Their shapes are
	// in docs/architecture/world-server.md.
	Exits       []json.RawMessage
	EntryPoints []json.RawMessage
}

// Station is a station marker: which kind (a data/stations.json id) stands where.
type Station struct {
	Station string
	Pos     Vec3
}

// StationsOf is where every station of one kind is, in scene-tree order.
func (r *Region) StationsOf(id string) []Vec3 {
	var out []Vec3
	for _, s := range r.Stations {
		if s.Station == id {
			out = append(out, s.Pos)
		}
	}
	return out
}

// MaxStationsPerKind is the most stations of one kind a region can have: a client names one with a u8.
const MaxStationsPerKind = 256

// CreatureSpawn is a creature spawn marker.
type CreatureSpawn struct {
	CreatureID string
	Pos        Vec3
	Count      int
	// WanderRadius (metres) and RespawnS (seconds) are the marker's own, or 0 for the creature's.
	WanderRadius, RespawnS float64
}

// NPC is an NPC marker: which NPC type stands where, facing which way.
type NPC struct {
	NPCID string
	Pos   Vec3
	// Yaw is the rotation about +Y in radians, 0 facing -Z, counter-clockwise seen from above.
	Yaw float64
}

// MaxCreaturesPerSpawn is the most creatures one spawn marker can have.
const MaxCreaturesPerSpawn = 50

type regionFileV1 struct {
	Format     int    `json:"format"`
	RegionID   string `json:"region_id"`
	SourceHash string `json:"source_hash"`
	Navmesh    *struct {
		Vertices [][]float64 `json:"vertices"`
		Polygons [][]int     `json:"polygons"`
	} `json:"navmesh"`
	PlayerSpawns   []spawnV1         `json:"player_spawns"`
	RespawnPoints  []spawnV1         `json:"respawn_points"`
	Banks          []bankV1          `json:"banks"`
	Stations       []stationV1       `json:"stations"`
	CreatureSpawns []creatureSpawnV1 `json:"creature_spawns"`
	ResourceNodes  []resourceNodeV1  `json:"resource_nodes"`
	NPCs           []npcV1           `json:"npcs"`

	QuestAreas  []questAreaV1     `json:"quest_areas"`
	Exits       []json.RawMessage `json:"exits"`
	EntryPoints []json.RawMessage `json:"entry_points"`
}

type spawnV1 struct {
	Pos []float64 `json:"pos"`
}

type bankV1 struct {
	Pos []float64 `json:"pos"`
	Yaw float64   `json:"yaw"`
}

type stationV1 struct {
	Station string    `json:"station"`
	Pos     []float64 `json:"pos"`
}

type creatureSpawnV1 struct {
	CreatureID   string    `json:"creature_id"`
	Pos          []float64 `json:"pos"`
	Count        int       `json:"count"`
	WanderRadius float64   `json:"wander_radius"`
	RespawnS     float64   `json:"respawn_s"`
}

type npcV1 struct {
	NPCID string    `json:"npc_id"`
	Pos   []float64 `json:"pos"`
	Yaw   float64   `json:"yaw"`
}

type resourceNodeV1 struct {
	NodeID string    `json:"node_id"`
	Pos    []float64 `json:"pos"`
}

type questAreaV1 struct {
	ID     string    `json:"id"`
	Shape  string    `json:"shape"`
	Pos    []float64 `json:"pos"`
	Size   []float64 `json:"size"`
	Yaw    float64   `json:"yaw"`
	Radius float64   `json:"radius"`
	Height float64   `json:"height"`
}

// QuestAreaShape is a quest area's shape.
type QuestAreaShape uint8

const (
	// QuestAreaBox is a box, rotated about +Y only.
	QuestAreaBox QuestAreaShape = iota + 1
	// QuestAreaCylinder is an upright cylinder.
	QuestAreaCylinder
)

// QuestArea is a QuestTrigger area: Pos is the shape's centre. A box has Size (full width, height and
// depth) and Yaw (radians about +Y, 0 facing -Z); a cylinder has Radius and Height.
type QuestArea struct {
	ID     string
	Shape  QuestAreaShape
	Pos    Vec3
	Size   Vec3
	Yaw    float64
	Radius float64
	Height float64
}

// MaxQuestAreaM is the largest a quest area can be across (metres).
const MaxQuestAreaM = 500

// Contains reports whether p is inside the area (on its edge counts).
func (a *QuestArea) Contains(p Vec3) bool {
	d := p.Sub(a.Pos)
	switch a.Shape {
	case QuestAreaBox:
		sin, cos := math.Sincos(a.Yaw)
		// The box's own axes: x is (cos, 0, -sin) and z is (sin, 0, cos) for a turn of Yaw about +Y.
		x := d.X*cos - d.Z*sin
		z := d.X*sin + d.Z*cos
		return math.Abs(x) <= a.Size.X/2 && math.Abs(d.Y) <= a.Size.Y/2 && math.Abs(z) <= a.Size.Z/2
	case QuestAreaCylinder:
		return d.X*d.X+d.Z*d.Z <= a.Radius*a.Radius && math.Abs(d.Y) <= a.Height/2
	}
	return false
}

// QuestArea is the quest area with this id, or nil.
func (r *Region) QuestArea(id string) *QuestArea {
	for i := range r.QuestAreas {
		if r.QuestAreas[i].ID == id {
			return &r.QuestAreas[i]
		}
	}
	return nil
}

// ResourceNode is a resource node marker: which node type stands where.
type ResourceNode struct {
	NodeID string
	Pos    Vec3
}

var (
	regionIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
	hashPattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// LoadRegion reads and validates a region file.
func LoadRegion(path string) (*Region, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r, err := ParseRegion(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// ParseRegion decodes and validates a region file: strict JSON (unknown fields are errors), format 2,
// a valid navmesh, and spawn points on it.
func ParseRegion(raw []byte) (*Region, error) {
	// Check the version first, so a newer file gets a clear message rather than "unknown field".
	var head struct {
		Format *int `json:"format"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("region file: %w", err)
	}
	if head.Format == nil {
		return nil, errors.New(`region file: no "format" field`)
	}
	if *head.Format != RegionFormat {
		return nil, fmt.Errorf("region file: format %d, but this server reads format %d", *head.Format, RegionFormat)
	}

	var f regionFileV1
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("region file: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("region file: unexpected data after the top-level object")
	}

	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("region file: "+format, args...))
	}
	if !regionIDPattern.MatchString(f.RegionID) {
		bad("bad region_id %q (lower-case letters, digits, underscores)", f.RegionID)
	}
	if !hashPattern.MatchString(f.SourceHash) {
		bad("source_hash must be 64 lower-case hex digits, got %q", f.SourceHash)
	}
	if f.Navmesh == nil {
		bad("no navmesh")
		return nil, errors.Join(problems...)
	}
	verts := make([]Vec3, len(f.Navmesh.Vertices))
	for i, v := range f.Navmesh.Vertices {
		if len(v) != 3 {
			bad("navmesh vertex %d has %d coordinates, want 3", i, len(v))
			continue
		}
		verts[i] = Vec3{v[0], v[1], v[2]}
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	mesh, err := Build(verts, f.Navmesh.Polygons)
	if err != nil {
		return nil, err
	}
	r := &Region{
		ID: f.RegionID, SourceHash: f.SourceHash, Mesh: mesh,
		Exits: f.Exits, EntryPoints: f.EntryPoints,
	}
	points := func(name string, in []spawnV1) []Vec3 {
		out := make([]Vec3, 0, len(in))
		for i, s := range in {
			if len(s.Pos) != 3 {
				bad("%s[%d].pos has %d coordinates, want 3", name, i, len(s.Pos))
				continue
			}
			p := Vec3{s.Pos[0], s.Pos[1], s.Pos[2]}
			if _, ok := mesh.ClosestPoint(p, DefaultLimits.SnapRadius); !ok {
				bad("%s[%d] at %v is more than %g m from the navmesh", name, i, p, DefaultLimits.SnapRadius)
			}
			out = append(out, p)
		}
		return out
	}
	r.PlayerSpawns = points("player_spawns", f.PlayerSpawns)
	r.RespawnPoints = points("respawn_points", f.RespawnPoints)
	banks := make([]spawnV1, len(f.Banks))
	for i, b := range f.Banks {
		banks[i] = spawnV1{Pos: b.Pos}
	}
	r.Banks = points("banks", banks)
	if len(r.Banks) > 256 {
		bad("%d banks: a client names one with a u8, so at most 256", len(r.Banks))
	}
	perKind := map[string]int{}
	for i, st := range f.Stations {
		if !regionIDPattern.MatchString(st.Station) {
			bad("stations[%d] has a bad station id %q", i, st.Station)
		}
		if perKind[st.Station]++; perKind[st.Station] == MaxStationsPerKind+1 {
			bad("more than %d %s stations: a client names one with a u8", MaxStationsPerKind, st.Station)
		}
		p := points(fmt.Sprintf("stations[%d]", i), []spawnV1{{Pos: st.Pos}})
		if len(p) == 1 {
			r.Stations = append(r.Stations, Station{Station: st.Station, Pos: p[0]})
		}
	}
	for i, n := range f.ResourceNodes {
		if n.NodeID == "" {
			bad("resource_nodes[%d] has no node_id", i)
		}
		p := points(fmt.Sprintf("resource_nodes[%d]", i), []spawnV1{{Pos: n.Pos}})
		if len(p) == 1 {
			r.ResourceNodes = append(r.ResourceNodes, ResourceNode{NodeID: n.NodeID, Pos: p[0]})
		}
	}
	for i, n := range f.NPCs {
		if n.NPCID == "" {
			bad("npcs[%d] has no npc_id", i)
		}
		if !(n.Yaw >= -2*math.Pi && n.Yaw <= 2*math.Pi) {
			bad("npcs[%d]: yaw must be within a turn either way, got %v", i, n.Yaw)
		}
		p := points(fmt.Sprintf("npcs[%d]", i), []spawnV1{{Pos: n.Pos}})
		if len(p) == 1 {
			r.NPCs = append(r.NPCs, NPC{NPCID: n.NPCID, Pos: p[0], Yaw: n.Yaw})
		}
	}
	for i, c := range f.CreatureSpawns {
		switch {
		case c.CreatureID == "":
			bad("creature_spawns[%d] has no creature_id", i)
		case c.Count < 1 || c.Count > MaxCreaturesPerSpawn:
			bad("creature_spawns[%d]: count must be 1..%d, got %d", i, MaxCreaturesPerSpawn, c.Count)
		case !(c.WanderRadius >= 0 && c.WanderRadius <= 50):
			bad("creature_spawns[%d]: wander_radius must be 0..50, got %v", i, c.WanderRadius)
		case !(c.RespawnS >= 0 && c.RespawnS <= 3600):
			bad("creature_spawns[%d]: respawn_s must be 0..3600, got %v", i, c.RespawnS)
		}
		p := points(fmt.Sprintf("creature_spawns[%d]", i), []spawnV1{{Pos: c.Pos}})
		if len(p) == 1 {
			r.CreatureSpawns = append(r.CreatureSpawns, CreatureSpawn{CreatureID: c.CreatureID, Pos: p[0], Count: c.Count,
				WanderRadius: c.WanderRadius, RespawnS: c.RespawnS})
		}
	}
	areaIDs := map[string]bool{}
	for i, a := range f.QuestAreas {
		qa := QuestArea{ID: a.ID, Yaw: a.Yaw, Radius: a.Radius, Height: a.Height}
		ok := func(v float64) bool { return v > 0 && v <= MaxQuestAreaM }
		switch {
		case !regionIDPattern.MatchString(a.ID):
			bad("quest_areas[%d] has a bad id %q (lower-case letters, digits, underscores)", i, a.ID)
		case areaIDs[a.ID]:
			bad("quest_areas[%d]: duplicate id %q", i, a.ID)
		case len(a.Pos) != 3:
			bad("quest_areas[%d].pos has %d coordinates, want 3", i, len(a.Pos))
		case a.Shape == "box" && (len(a.Size) != 3 || !ok(a.Size[0]) || !ok(a.Size[1]) || !ok(a.Size[2]) || a.Radius != 0 || a.Height != 0):
			bad("quest_areas[%d]: a box needs a size of 3 numbers in 0..%d m, and no radius or height", i, MaxQuestAreaM)
		case a.Shape == "box" && !(a.Yaw >= -2*math.Pi && a.Yaw <= 2*math.Pi):
			bad("quest_areas[%d]: yaw must be within ±2π", i)
		case a.Shape == "cylinder" && (len(a.Size) != 0 || a.Yaw != 0 || !ok(a.Radius) || !ok(a.Height)):
			bad("quest_areas[%d]: a cylinder needs a radius and height in 0..%d m, and no size or yaw", i, MaxQuestAreaM)
		case a.Shape != "box" && a.Shape != "cylinder":
			bad("quest_areas[%d]: shape must be box or cylinder, got %q", i, a.Shape)
		default:
			qa.Pos = Vec3{a.Pos[0], a.Pos[1], a.Pos[2]}
			if a.Shape == "box" {
				qa.Shape, qa.Size = QuestAreaBox, Vec3{a.Size[0], a.Size[1], a.Size[2]}
			} else {
				qa.Shape = QuestAreaCylinder
			}
			r.QuestAreas = append(r.QuestAreas, qa)
		}
		areaIDs[a.ID] = true
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return r, nil
}
