extends GutTest
## The dinosaurs' models (client/assets/models/<shape>.glb, built by assets-src/models/<shape>.py):
## their animations and which one CreatureView shows for what the server said, the triangle budgets,
## feet on the ground and keeping pace with it, the palette's creature row, and the matriarch's
## pounce, tail sweep and call timed to the server's.

const PALETTE_JSON := "res://../assets-src/models/palette.json"
const DATA := "res://../data/creatures/%s.json"
## The creature budgets (docs/design/art.md#budgets): about 2k triangles, 8k for the matriarch.
const BUDGETS: Dictionary[String, int] = {"small_raptor": 2000, "protoceratops": 2000, "raptor_matriarch": 8000}
## Each model's creature in data (whose model.shape it is).
const CREATURES: Dictionary[String, String] = {
	"small_raptor": "small_raptor", "protoceratops": "protoceratops", "raptor_matriarch": "raptor_matriarch",
}
## Welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"


func _model(shape: String) -> CreatureModel:
	var m := CreatureModel.make(shape, Color(0.54, 0.48, 0.25), 1.0)
	add_child_autofree(m)
	return m


func _enter(entity: int, creature: String, speed_cm_s: int = 0, dead: bool = false) -> Proto.EntityEnter:
	var e := Proto.EntityEnter.new()
	e.entity = entity
	e.kind = Proto.EntityKind.CREATURE
	e.type_id = creature
	e.hp = 255
	e.combat_level = 6
	e.dead = dead
	if speed_cm_s > 0:
		var path := Proto.Path.new()
		path.speed = speed_cm_s
		path.waypoints = [Vector3i(0, 0, 0), Vector3i(10000, 0, 0)]
		e.path = path
	return e


func _view(creature: String, speed_cm_s: int = 0, dead: bool = false) -> CreatureView:
	var v := CreatureView.new()
	v.setup(_enter(7, creature, speed_cm_s, dead), 20, CreatureCatalog.shared())
	add_child_autofree(v)
	v.update_view(0.0, 0.0)
	return v


func _data(creature: String) -> Dictionary:
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(ProjectSettings.globalize_path(DATA % creature)))
	assert_true(parsed is Dictionary, "read %s" % creature)
	return parsed if parsed is Dictionary else {}


func test_every_creature_in_data_has_a_model() -> void:
	var c := CreatureCatalog.shared()
	for shape: String in CREATURES:
		assert_eq(c.shape_of(CREATURES[shape]), shape)
		assert_true(ResourceLoader.exists("res://assets/models/%s.glb" % shape), "%s.glb is built" % shape)
	assert_eq(CreatureModel.make("no_such_shape", Color.WHITE, 1.0).shape, CreatureModel.FALLBACK, "an unknown shape draws the fallback")


func test_each_model_has_every_animation_and_its_moves() -> void:
	for shape: String in CreatureModel.MODELS:
		var model := _model(shape)
		for anim in CreatureModel.ANIMATIONS:
			assert_gt(model.animation_length(anim), 0.0, "%s has %s" % [shape, anim])
		var moves: Dictionary = CreatureModel.info(shape)["moves"]
		for move: String in moves:
			assert_gt(model.animation_length(move), 0.0, "%s has %s" % [shape, move])
			var land := moves[move] as float
			assert_lt(land, model.animation_length(move), "%s lands inside it" % move)
		for anim in model.animation_names():
			var loops := model.animation_player().get_animation(anim).loop_mode != Animation.LOOP_NONE
			assert_eq(loops, CreatureModel.LOOPING.has(anim), "%s %s: only idle, walk and run loop" % [shape, anim])
	var moves: Dictionary = CreatureModel.info("raptor_matriarch")["moves"]
	assert_eq(moves.keys(), ["pounce", "tail_sweep", "call"], "the matriarch's three moves")


func test_the_moves_are_the_matriarchs_attacks_in_data() -> void:
	var boss: Dictionary = _data("raptor_matriarch")["boss"]
	var ids: Array[String] = []
	for a: Dictionary in boss["attacks"]:
		ids.append(JsonRead.text(a, "id"))
	var moves: Dictionary = CreatureModel.info("raptor_matriarch")["moves"]
	for id in ids:
		assert_true(moves.has(id), "she has a move for her %s" % id)
		assert_gt(moves[id] as float, 0.0, "%s lands with its shape" % id)


func test_each_model_is_one_mesh_within_its_budget() -> void:
	for shape: String in BUDGETS:
		var model := _model(shape)
		var meshes := model.find_children("*", "MeshInstance3D", true, false)
		assert_eq(meshes.size(), 1, "%s is one mesh" % shape)
		assert_eq(model.drawn().mesh.get_surface_count(), 1, "%s is one draw" % shape)
		var tris := model.triangles()
		gut.p("%s: %d triangles (budget %d)" % [shape, tris, BUDGETS[shape]])
		assert_gt(tris, 200)
		assert_lt(tris, BUDGETS[shape], "%s is within its budget" % shape)


func test_their_feet_stay_on_the_ground() -> void:
	# Every animation but the fall and the pounce (a leap) keeps a foot on the ground all the way
	# through: neither sinking into it nor floating.
	for shape: String in CreatureModel.MODELS:
		var model := _model(shape)
		var sk := model.skeleton()
		var feet: Array[int] = []
		for bone: String in CreatureModel.info(shape)["feet"]:
			var f := sk.find_bone(bone)
			assert_gt(f, -1, "%s has %s" % [shape, bone])
			feet.append(f)
		var rest := sk.get_bone_global_rest(feet[0]).origin.y
		assert_lt(absf(rest), 0.06, "%s: its feet rest on the ground" % shape)
		for anim in model.animation_names():
			if anim in ["die", "pounce", "RESET"]:
				continue
			var lowest := INF
			var highest := -INF
			for k in 31:
				model.animate(anim, model.animation_length(anim) * float(k) / 30.0, 0.0)
				var y := INF
				for f in feet:
					y = minf(y, sk.get_bone_global_pose(f).origin.y)
				lowest = minf(lowest, y)
				highest = maxf(highest, y)
			assert_gt(lowest, rest - 0.01, "%s %s: no foot sinks into the ground" % [shape, anim])
			assert_lt(highest, rest + 0.06, "%s %s: a foot is always down" % [shape, anim])


func test_the_feet_dont_slide() -> void:
	# A walk or run cycle is one stride (MODELS walk, run) along the path: the foot on the ground has
	# to travel back about that far through the cycle, or it slides. Measured as the lower foot's
	# backward travel (it faces -Z, so back is +Z), of the first pair (a Protoceratops's back feet).
	for shape: String in CreatureModel.MODELS:
		var model := _model(shape)
		var sk := model.skeleton()
		var feet: Array[int] = []
		for bone: String in (CreatureModel.info(shape)["feet"] as Array).slice(0, 2):
			feet.append(sk.find_bone(bone))
		for gait: String in [CreatureModel.WALK, CreatureModel.RUN]:
			var length := model.animation_length(gait)
			var travel := 0.0
			var frames := 120
			for k in frames:
				model.animate(gait, length * float(k) / float(frames), 0.0)
				var down := feet[0]
				for f in feet:
					if sk.get_bone_global_pose(f).origin.y < sk.get_bone_global_pose(down).origin.y:
						down = f
				var before: Vector3 = sk.get_bone_global_pose(down).origin
				model.animate(gait, length * float(k + 1) / float(frames), 0.0)
				travel += maxf(0.0, sk.get_bone_global_pose(down).origin.z - before.z)
			var stride := CreatureModel.info(shape)[gait] as float
			gut.p("%s %s: the planted foot travels %.3f m a cycle; the stride is %.3f m" % [shape, gait, travel, stride])
			assert_almost_eq(travel, stride, stride * 0.1, "%s %s: the feet keep pace with the ground" % [shape, gait])


func test_they_walk_and_run_at_their_speeds_in_data() -> void:
	# The client never has the speeds (they're server data), so each model's run_from sits between
	# its creature's walk and run speeds: it walks when it wanders and runs when it chases.
	for shape: String in CREATURES:
		var d := _data(CREATURES[shape])
		var walk := JsonRead.number(d, "walk_speed_m_s")
		var run := JsonRead.number(d, "run_speed_m_s")
		var from := CreatureModel.info(shape)["run_from"] as float
		assert_gt(from, walk, "%s walks at its walking speed" % shape)
		assert_lt(from, run + 0.001, "%s runs at its running speed" % shape)
		var walker := _view(CREATURES[shape], int(walk * 100.0))
		walker.update_view(2.0, 100.0)
		assert_eq(walker.model().animation(), CreatureModel.WALK, "%s walking" % shape)
		var runner := _view(CREATURES[shape], int(run * 100.0))
		runner.update_view(2.0, 100.0)
		assert_eq(runner.model().animation(), CreatureModel.RUN, "%s running" % shape)
		assert_eq(_view(CREATURES[shape]).model().animation(), CreatureModel.IDLE, "%s standing" % shape)


func test_the_walk_cycle_follows_the_distance() -> void:
	# A raptor walking 2 m/s for 0.2 s covers 0.4 m: that far through its stride.
	var v := _view("small_raptor", 200)
	v.update_view(4.0, 200.0)
	var stride := CreatureModel.info("small_raptor")["walk"] as float
	var length := v.model().animation_length(CreatureModel.WALK)
	assert_almost_eq(v.model().animation_position(), 0.4 / stride * length, 0.01)
	# The matriarch's stride is her model's at her size (data's model.scale, 1.8).
	var her := _view("raptor_matriarch", 250)
	var hers := CreatureModel.info("raptor_matriarch")["walk"] as float
	assert_almost_eq(her.stride_m(CreatureModel.WALK), hers * 1.8, 0.001)


func test_the_creature_row_matches_the_palette_file() -> void:
	var path := ProjectSettings.globalize_path(PALETTE_JSON)
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(path))
	assert_true(parsed is Dictionary, "read %s" % path)
	if not parsed is Dictionary:
		return
	var pal: Dictionary = parsed
	assert_eq(JsonRead.number(pal, "cells"), float(CreatureModel.PALETTE_CELLS))
	var found := 0
	for c: Dictionary in pal["colours"]:
		var at: Array = c["at"]
		var x: float = at[0]
		var y: float = at[1]
		if not c.has("creature_tint"):
			assert_ne(int(y), CreatureModel.TINT_ROW, "%s isn't in the creature row" % c["id"])
			continue
		found += 1
		assert_eq(int(y), CreatureModel.TINT_ROW, "%s is in the creature row" % c["id"])
		var t: Array = c["creature_tint"]
		var scale: float = t[0]
		var lighten: float = t[1]
		assert_eq(CreatureModel.TINTS[int(x)], Vector2(scale, lighten), "tint %s" % c["id"])
	assert_eq(found, CreatureModel.TINTS.size())


func test_each_creature_is_mostly_its_data_colour() -> void:
	# What the shader draws, face by face (CreatureModel.TINTS on the creature row, the palette
	# elsewhere), weighted by area: the colour covering the most of each creature is its data colour
	# exactly, and most of it is shades of that colour, so the data wins (rule 3). The light then
	# keeps it (tests/test_lighting.gd; the shader has no specular to wash it out).
	var palette := CreatureModel.PALETTE.get_image()
	var cells := float(CreatureModel.PALETTE_CELLS)
	var c := CreatureCatalog.shared()
	for id: String in CREATURES.values():
		var want := c.colour_of(id)
		var model := CreatureModel.make(c.shape_of(id), want, 1.0)
		add_child_autofree(model)
		var arrays := model.drawn().mesh.surface_get_arrays(0)
		var verts: PackedVector3Array = arrays[Mesh.ARRAY_VERTEX]
		var uvs: PackedVector2Array = arrays[Mesh.ARRAY_TEX_UV]
		var index: PackedInt32Array = arrays[Mesh.ARRAY_INDEX]
		var area_of: Dictionary[String, float] = {}
		var total := 0.0
		var tinted := 0.0
		for t in range(0, index.size(), 3):
			var a := verts[index[t]]
			var area := (verts[index[t + 1]] - a).cross(verts[index[t + 2]] - a).length() / 2.0
			var uv := (uvs[index[t]] + uvs[index[t + 1]] + uvs[index[t + 2]]) / 3.0
			var cell := Vector2i(floori(uv.x * cells), floori(uv.y * cells))
			var colour: Color
			if cell.y == CreatureModel.TINT_ROW:
				var tint := CreatureModel.TINTS[cell.x]
				colour = (want * tint.x).lerp(Color.WHITE, tint.y)
				tinted += area
			else:
				colour = palette.get_pixelv(Vector2i((Vector2(cell) + Vector2(0.5, 0.5)) * float(palette.get_width()) / cells))
			var key := colour.to_html(false)
			area_of[key] = area_of.get(key, 0.0) + area
			total += area
		var most := ""
		for key in area_of:
			if most == "" or area_of[key] > area_of[most]:
				most = key
		gut.p("%s: %.0f%% its data colour #%s, %.0f%% shades of it" % [id, 100.0 * area_of.get(want.to_html(false), 0.0) / total, want.to_html(false), 100.0 * tinted / total])
		assert_eq(most, want.to_html(false), "%s is mostly its data colour" % id)
		assert_gt(tinted / total, 0.8, "%s is drawn in shades of its data colour" % id)


func test_one_material_per_colour() -> void:
	var a := CreatureModel.material_for(Color.RED)
	assert_eq(CreatureModel.material_for(Color.RED), a, "shared")
	assert_ne(CreatureModel.material_for(Color.GREEN), a)
	var v := _view("small_raptor")
	assert_eq(v.model().body_colour(), CreatureCatalog.shared().colour_of("small_raptor"), "its data colour")


func test_a_bite_plays_through_once_then_it_stands() -> void:
	var v := _view("small_raptor")
	v.attack()
	v.update_view(0.0, 100.0)
	assert_eq(v.model().animation(), CreatureModel.ATTACK)
	v.update_view(0.0, 1000.0 * v.model().animation_length(CreatureModel.ATTACK))
	v.update_view(0.0, 16.0)
	assert_eq(v.model().animation(), CreatureModel.IDLE)


func test_a_hit_flinches_only_when_standing() -> void:
	var v := _view("protoceratops")
	v.flinch()
	v.update_view(0.0, 50.0)
	assert_eq(v.model().animation(), CreatureModel.HIT)
	var busy := _view("protoceratops")
	busy.attack()
	busy.flinch()
	busy.update_view(0.0, 50.0)
	assert_eq(busy.model().animation(), CreatureModel.ATTACK, "a bite isn't cut short")
	var walker := _view("protoceratops", 150)
	walker.update_view(2.0, 50.0)
	walker.flinch()
	walker.update_view(2.1, 50.0)
	assert_eq(walker.model().animation(), CreatureModel.WALK, "it doesn't stop to flinch")


func test_dying_falls_and_stays_down() -> void:
	var v := _view("small_raptor")
	v.set_dead(true)
	v.attack()
	v.update_view(0.0, 5000.0)
	assert_eq(v.model().animation(), CreatureModel.DIE)
	assert_almost_eq(v.model().animation_position(), v.model().animation_length(CreatureModel.DIE), 0.01, "lying still")


func test_the_pounce_lands_when_its_shape_does() -> void:
	var her := _view("raptor_matriarch")
	var land := CreatureModel.info("raptor_matriarch")["moves"]["pounce"] as float
	# Her shape lands in 0.5 s: the build-up (land seconds of it) plays in that time.
	her.special("pounce", 0.5)
	her.update_view(0.0, 250.0)
	assert_eq(her.model().animation(), "pounce")
	assert_almost_eq(her.action_position(), land / 2.0, 0.001, "halfway to the landing")
	her.update_view(0.0, 250.0)
	assert_almost_eq(her.action_position(), land, 0.001, "lands with the shape")
	her.update_view(0.0, 100.0)
	assert_almost_eq(her.action_position(), land + 0.1, 0.001, "then at her own pace")
	her.update_view(0.0, 1000.0)
	assert_eq(her.model().animation(), CreatureModel.IDLE, "and stands")
	# Too late to see the build-up: from the landing on.
	her.special("pounce", -0.2)
	her.update_view(0.0, 0.0)
	assert_almost_eq(her.action_position(), land, 0.001)
	# A small raptor has no pounce.
	var small := _view("small_raptor")
	small.special("pounce", 0.5)
	small.update_view(0.0, 100.0)
	assert_eq(small.model().animation(), CreatureModel.IDLE)


func test_the_pounce_crouches_where_she_stands_then_flies() -> void:
	# The server moves her steadily from the cast to the landing; she's drawn crouching at the start
	# until she takes off, then catches up, landing where the path ends.
	var her := _view("raptor_matriarch", 1000)
	her.special("pounce", 1.0)
	her.update_view(2.0, 100.0)
	var model := her.model()
	assert_almost_eq(her.position.x + model.position.x, 0.0, 0.01, "still where she took off from")
	her.update_view(14.0, 600.0)
	assert_gt(model.position.x, -her.position.x, "in the air, catching up")
	assert_lt(model.position.x, 0.0)
	her.update_view(20.0, 300.0)
	assert_eq(model.position, Vector3.ZERO, "landed where the path is")


func test_the_tail_sweep_and_call() -> void:
	var her := _view("raptor_matriarch")
	her.special("tail_sweep", 1.4)
	her.update_view(0.0, 700.0)
	assert_eq(her.model().animation(), "tail_sweep")
	assert_almost_eq(her.action_position(), 0.7, 0.001, "her sweep's build-up matches her warning")
	her.call_out()
	her.update_view(0.0, 100.0)
	assert_eq(her.model().animation(), "call")
	her.attack()
	her.update_view(0.0, 100.0)
	assert_eq(her.model().animation(), "call", "a bite doesn't cut her call short")


func test_the_entity_manager_shows_her_moves() -> void:
	var net: NetClient = autofree(NetClient.new())
	var manager: EntityManager = autofree(EntityManager.new())
	add_child(manager)
	manager.attach(net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	var w := Proto.Writer.new()
	assert_true(Proto.encode_into(w, _enter(9, "raptor_matriarch")))
	assert_true(Proto.encode_into(w, _enter(10, "small_raptor")))
	net.handle_frame(w.buf, NetClient.now_ms())
	var her := manager.creature_view(9)
	var small := manager.creature_view(10)
	var tick := int(net.server_tick_now())
	var shape := Proto.GroundShape.new()
	shape.id = 1
	shape.kind = Proto.ShapeKind.RING
	shape.radius = 400
	shape.inner = 100
	shape.land_tick = tick + 28
	shape.source = 9
	shape.attack = "tail_sweep"
	var test_shape := Proto.GroundShape.new()
	test_shape.id = 2
	test_shape.radius = 100
	test_shape.land_tick = tick + 10
	test_shape.source = 10
	var call := Proto.CreatureCall.new()
	call.entity = 9
	var hit := Proto.Hit.new()
	hit.target = 10
	hit.source = 1048577
	hit.amount = 3
	hit.hp = 200
	w = Proto.Writer.new()
	for m: Proto.Message in [shape, test_shape, hit]:
		assert_true(Proto.encode_into(w, m))
	net.handle_frame(w.buf, NetClient.now_ms())
	her.update_view(0.0, 0.0)
	small.update_view(0.0, 0.0)
	assert_eq(her.model().animation(), "tail_sweep")
	# Its shape lands in 28 ticks (1.4 s); she's drawn 100 ms behind, so 1.5 s for the build-up.
	her.update_view(0.0, 750.0)
	assert_almost_eq(her.action_position(), 0.7, 0.05)
	assert_eq(small.model().animation(), CreatureModel.HIT, "a shape with no attack is no move; the hit flinches")
	w = Proto.Writer.new()
	assert_true(Proto.encode_into(w, call))
	net.handle_frame(w.buf, NetClient.now_ms())
	her.update_view(0.0, 16.0)
	assert_eq(her.model().animation(), "call")
