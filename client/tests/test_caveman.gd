extends GutTest
## The caveman model (client/assets/models/caveman.glb, built by assets-src/models/caveman.py):
## its animations and which one PlayerView shows for what the server said, the triangle budget,
## the gear sockets, and the palette's tint row.

const CAVEMAN := preload("res://entities/player/caveman.tscn")
const PLAYER := preload("res://entities/player/player_view.tscn")
const PALETTE_JSON := "res://../assets-src/models/palette.json"
## The character budget (docs/design/art.md#budgets).
const MAX_TRIANGLES := 3000


func _model() -> CavemanModel:
	var model: CavemanModel = CAVEMAN.instantiate()
	add_child_autofree(model)
	return model


func _player(speed_cm_s: int = 0, worn: Array[String] = [], dead: bool = false) -> PlayerView:
	var e := Proto.EntityEnter.new()
	e.entity = 5
	e.kind = Proto.EntityKind.PLAYER
	e.name = "Ugg"
	e.worn = worn
	e.dead = dead
	if speed_cm_s > 0:
		var path := Proto.Path.new()
		path.speed = speed_cm_s
		path.waypoints = [Vector3i(0, 0, 0), Vector3i(10000, 0, 0)]
		e.path = path
	var view: PlayerView = PLAYER.instantiate()
	view.setup(e, 20, false)
	add_child_autofree(view)
	view.update_view(0.0, 0.0)
	return view


func test_the_model_has_every_animation() -> void:
	var model := _model()
	for anim in CavemanModel.ANIMATIONS:
		assert_gt(model.animation_length(anim), 0.0, "%s is in the model" % anim)
	for anim: String in PlayerView.ATTACKS.values():
		assert_has(CavemanModel.ANIMATIONS, anim)
	for anim: String in PlayerView.GATHERS.values():
		assert_has(CavemanModel.LOOPING, anim, "%s loops" % anim)
	var looping := 0
	for anim in model.animation_names():
		if (model.get_node("Rig/AnimationPlayer") as AnimationPlayer).get_animation(anim).loop_mode != Animation.LOOP_NONE:
			looping += 1
			assert_has(CavemanModel.LOOPING, anim, "only the looping ones loop")
	assert_eq(looping, CavemanModel.LOOPING.size(), "every looping one loops")


func test_his_feet_stay_on_the_ground() -> void:
	# Every animation but the run (which has a moment in the air) and the fall keeps a foot on the
	# ground all the way through (assets-src/models/caveman.py AIRBORNE): neither sinking into it nor
	# floating, so he stands on the navmesh's height.
	var model := _model()
	model.drive()
	var sk := model.skeleton()
	var r := sk.find_bone("foot_r")
	var l := sk.find_bone("foot_l")
	var rest := sk.get_bone_global_rest(r).origin.y
	for anim in CavemanModel.ANIMATIONS:
		if anim in ["run", "run_carry", "die"]:
			continue
		var lowest := INF
		var highest := -INF
		for k in 31:
			model.animate(anim, model.animation_length(anim) * float(k) / 30.0, 0.0)
			var y := minf(sk.get_bone_global_pose(r).origin.y, sk.get_bone_global_pose(l).origin.y)
			lowest = minf(lowest, y)
			highest = maxf(highest, y)
		assert_gt(lowest, rest - 0.01, "%s: no foot sinks into the ground" % anim)
		assert_lt(highest, rest + 0.06, "%s: a foot is always down" % anim)


func test_every_look_with_the_most_gear_is_within_the_triangle_budget() -> void:
	var c := AppearanceCatalog.shared()
	var model := _model()
	# One item in each slot that has a model, the heaviest there is.
	model.apply_worn(["hide_tunic", "hide_leggings", "fur_cape", "tooth_necklace"] as Array[String])
	var most := 0
	for body in c.ids("bodyType"):
		for hair in c.ids("hairStyle"):
			for beard in c.ids("beard"):
				model.apply({"bodyType": body, "hairStyle": hair, "beard": beard})
				most = maxi(most, model.triangles_showing())
	assert_gt(most, 0)
	assert_lte(most, MAX_TRIANGLES, "the most triangles any caveman shows")


func test_every_part_is_bound_to_the_skeleton_the_same_way() -> void:
	# The parts are merged into one mesh drawn with one skin, so they must all share its binds.
	var rig: Node = (load("res://assets/models/caveman.glb") as PackedScene).instantiate()
	autofree(rig)
	var first: Skin = null
	var parts := 0
	for child in rig.get_node("Armature/Skeleton3D").get_children():
		var part := child as MeshInstance3D
		if part == null:
			continue
		parts += 1
		if first == null:
			first = part.skin
			continue
		assert_eq(part.skin.get_bind_count(), first.get_bind_count(), part.name)
		for b in first.get_bind_count():
			assert_eq(part.skin.get_bind_name(b), first.get_bind_name(b), "%s bind %d" % [part.name, b])
			assert_eq(part.skin.get_bind_pose(b), first.get_bind_pose(b), "%s bind %d" % [part.name, b])
	assert_gt(parts, 20)


func test_he_is_drawn_as_one_mesh_shared_by_the_same_look() -> void:
	var a := _model()
	var b := _model()
	var meshes := 0
	for child in a.skeleton().get_children():
		if child is MeshInstance3D:
			meshes += 1
	assert_eq(meshes, 1, "one draw (and its shadow)")
	assert_eq(a.drawn().mesh, b.drawn().mesh, "the same parts share one merged mesh")
	assert_eq(a.drawn().mesh.get_surface_count(), 1)
	b.apply({"hairStyle": "long"})
	assert_ne(a.drawn().mesh, b.drawn().mesh)


func test_there_is_a_socket_for_every_worn_slot() -> void:
	var model := _model()
	for slot in ItemCatalog.SLOT_IDS:
		if slot == "ammo":
			continue
		assert_true(CavemanModel.SLOT_SOCKETS.has(slot), "%s has sockets" % slot)
		for socket_name: String in CavemanModel.SLOT_SOCKETS.get(slot, PackedStringArray()):
			assert_not_null(model.socket(socket_name), "%s's socket %s is in the skeleton" % [slot, socket_name])
	assert_null(model.socket("tail"))
	assert_eq(model.socket("main_hand"), model.socket("main_hand"), "made once")
	# Each one is where it belongs on him (he faces -Z, his right hand is on +X).
	var sk := model.skeleton()
	var at := {}
	for socket_name: String in ["main_hand", "off_hand", "head", "back", "feet_l"]:
		at[socket_name] = sk.get_bone_global_rest(sk.find_bone("socket_" + socket_name)).origin
	var main_hand: Vector3 = at["main_hand"]
	var off_hand: Vector3 = at["off_hand"]
	var head: Vector3 = at["head"]
	var back: Vector3 = at["back"]
	var feet_l: Vector3 = at["feet_l"]
	assert_gt(main_hand.x, 0.3, "the main hand is his right")
	assert_lt(off_hand.x, -0.3)
	assert_lt(main_hand.y, 0.9, "at his side, hanging down")
	assert_gt(head.y, 1.6)
	assert_gt(back.z, 0.1, "his back is +Z")
	assert_lt(feet_l.y, 0.15)


func test_the_tint_row_matches_the_palette_file() -> void:
	var path := ProjectSettings.globalize_path(PALETTE_JSON)
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(path))
	assert_true(parsed is Dictionary, "read %s" % path)
	if not parsed is Dictionary:
		return
	var pal: Dictionary = parsed
	assert_eq(JsonRead.number(pal, "cells"), float(CavemanModel.PALETTE_CELLS))
	var tints: Array = pal["tints"]
	assert_eq(tints.size(), CavemanModel.TINTS.size())
	for t: Dictionary in tints:
		var at: Array = t["at"]
		var x: float = at[0]
		var y: float = at[1]
		var id := JsonRead.text(t, "id")
		assert_eq(int(y), CavemanModel.PALETTE_CELLS - 1, "%s is in the tint row" % id)
		var want := Vector3(JsonRead.number(t, "hair"), JsonRead.number(t, "scale"), JsonRead.number(t, "lighten"))
		assert_eq(CavemanModel.TINTS[int(x)], want, "tint %s" % id)


func test_one_material_per_pair_of_colours() -> void:
	var a := CavemanModel.material_for(Color.RED, Color.BLUE)
	assert_eq(CavemanModel.material_for(Color.RED, Color.BLUE), a, "shared")
	assert_ne(CavemanModel.material_for(Color.RED, Color.GREEN), a)
	var skin: Color = a.get_shader_parameter("skin_colour")
	assert_eq(skin, Color.RED)


func test_left_alone_he_idles() -> void:
	var model := _model()
	model._process(0.5)
	assert_eq(model.animation(), CavemanModel.IDLE)


func test_standing_still_idles_and_walking_runs_at_player_speed() -> void:
	assert_eq(_player().model().animation(), CavemanModel.IDLE)
	var runner := _player(400)
	runner.update_view(2.0, 100.0)
	assert_eq(runner.model().animation(), CavemanModel.RUN, "4 m/s is a run")
	var walker := _player(150)
	walker.update_view(2.0, 100.0)
	assert_eq(walker.model().animation(), CavemanModel.WALK, "slow paths walk")
	assert_almost_eq(PlayerView.step_m(4.0), PlayerView.RUN_STEP_M, 0.0001)
	assert_almost_eq(PlayerView.step_m(1.5), PlayerView.WALK_STEP_M, 0.0001)


func test_a_footstep_lands_when_a_foot_comes_down_in_the_animation() -> void:
	var view := _player(400)
	var model := view.model()
	var landed: Array[float] = []
	view.stepped.connect(func() -> void:
		landed.append(model.animation_position() / model.animation_length(CavemanModel.RUN)))
	# 2 s at 80 frames a second (a tick is 50 ms): each frame runs 5 cm, this much of a stride.
	var frame_of_stride := 0.05 / (2.0 * PlayerView.RUN_STEP_M)
	for frame in range(1, 161):
		view.update_view(float(frame) / 4.0, 12.5)
	assert_gt(landed.size(), 4, "2 s of running is several steps")
	for phase in landed:
		var after := fposmod(phase, 0.5)
		assert_lt(after, frame_of_stride + 0.001, "a step lands in the frame a foot comes down, at the start or middle of the stride (%.3f)" % phase)
	# Those are the contacts in the animation: at the start the right foot is out in front (he
	# faces -Z), at the middle the left.
	var sk := model.skeleton()
	var foot_z := func(bone: String) -> float:
		return sk.get_bone_global_pose(sk.find_bone(bone)).origin.z
	for gait: String in [CavemanModel.WALK, CavemanModel.RUN]:
		var length := model.animation_length(gait)
		model.animate(gait, 0.0, 0.0)
		var right_ahead: float = foot_z.call("foot_l") - foot_z.call("foot_r")
		model.animate(gait, length * 0.5, 0.0)
		var left_ahead: float = foot_z.call("foot_r") - foot_z.call("foot_l")
		assert_gt(right_ahead, 0.15, "%s starts on the right foot" % gait)
		assert_gt(left_ahead, 0.15, "%s is on the left foot halfway" % gait)


func test_the_feet_dont_slide() -> void:
	# A walk or run cycle is one stride (two steps) of PlayerView.WALK_STEP_M or RUN_STEP_M along
	# the path: the foot on the ground has to travel back about that far through the cycle, or it
	# slides. Measured as the lower foot's backward travel (he faces -Z, so back is +Z).
	var model := _model()
	model.drive()
	var sk := model.skeleton()
	var feet: Array[int] = [sk.find_bone("foot_r"), sk.find_bone("foot_l")]
	for gait: String in [CavemanModel.WALK, CavemanModel.RUN]:
		var length := model.animation_length(gait)
		var travel := 0.0
		var frames := 120
		for k in frames:
			model.animate(gait, length * float(k) / float(frames), 0.0)
			var a: Vector3 = sk.get_bone_global_pose(feet[0]).origin
			var b: Vector3 = sk.get_bone_global_pose(feet[1]).origin
			var down: int = feet[0] if a.y <= b.y else feet[1]
			var before: Vector3 = sk.get_bone_global_pose(down).origin
			model.animate(gait, length * float(k + 1) / float(frames), 0.0)
			travel += maxf(0.0, sk.get_bone_global_pose(down).origin.z - before.z)
		var stride := 2.0 * PlayerView.step_m(4.0 if gait == CavemanModel.RUN else 1.5)
		gut.p("%s: the planted foot travels %.2f m a cycle; the stride is %.2f m" % [gait, travel, stride])
		assert_almost_eq(travel, stride, stride * 0.15, "%s: the feet keep pace with the ground" % gait)


func test_each_weapon_style_has_its_attack() -> void:
	var cases := {
		"": "attack_punch",
		"bone_club": "attack_club",
		"flint_spear": "attack_spear",
		"sharp_tooth_dagger": "attack_dagger",
		"fern_slingshot": "attack_slingshot",
		"fern_staff": "attack_staff",
	}
	for item: String in cases:
		var worn: Array[String] = ["pelt_loincloth"]
		if item != "":
			worn.append(item)
		var view := _player(0, worn)
		view.attack()
		view.update_view(0.0, 50.0)
		var want: String = cases[item]
		assert_eq(view.model().animation(), want, "wielding %s" % (item if item != "" else "nothing"))


func test_an_attack_plays_through_once_then_he_stands() -> void:
	var view := _player(0, ["bone_club"] as Array[String])
	view.attack()
	view.update_view(0.0, 200.0)
	var pos := view.model().animation_position()
	view.attack()
	view.update_view(0.0, 50.0)
	assert_gt(view.model().animation_position(), pos, "a second attack straight after (a shot's hit) doesn't restart it")
	view.update_view(0.0, 1000.0)
	assert_eq(view.model().animation(), CavemanModel.IDLE)


func test_bind_and_blast_cast() -> void:
	var view := _player(0, ["fern_staff"] as Array[String])
	view.show_ability("bind", 2.0)
	view.update_view(0.0, 50.0)
	assert_eq(view.model().animation(), CavemanModel.CAST)
	view.attack()
	view.update_view(0.0, 50.0)
	assert_eq(view.model().animation(), CavemanModel.CAST, "the charm stone's shot doesn't cut the cast short")
	var dasher := _player()
	dasher.show_ability("dash", 0.3)
	dasher.update_view(0.0, 50.0)
	assert_eq(dasher.model().animation(), CavemanModel.IDLE)


func test_a_hit_flinches_only_when_standing() -> void:
	var view := _player()
	view.flinch()
	view.update_view(0.0, 50.0)
	assert_eq(view.model().animation(), CavemanModel.HIT)
	var runner := _player(400)
	runner.update_view(1.0, 50.0)
	runner.flinch()
	runner.update_view(1.5, 50.0)
	assert_eq(runner.model().animation(), CavemanModel.RUN, "running on")
	var worker := _player()
	worker.set_gathering(true, Vector3(0, 0, -1), "excavating")
	worker.flinch()
	worker.update_view(0.0, 50.0)
	assert_eq(worker.model().animation(), "mine", "mining on")


func test_gathering_plays_the_skills_animation() -> void:
	for skill: String in PlayerView.GATHERS:
		var view := _player()
		view.set_gathering(true, Vector3(0, 0, -1), skill)
		view.update_view(0.0, 300.0)
		assert_eq(view.model().animation(), PlayerView.GATHERS[skill], "gathering %s" % skill)
		assert_almost_eq(view.model().animation_position(), 0.3, 0.02, "in step with the swing")


func test_dying_falls_and_stays_down_until_respawn() -> void:
	var view := _player()
	view.set_dead(true)
	view.update_view(0.0, 100.0)
	assert_eq(view.model().animation(), CavemanModel.DIE)
	for i in 10:
		view.update_view(0.0, 500.0)
	var length := view.model().animation_length(CavemanModel.DIE)
	assert_almost_eq(view.model().animation_position(), length, 0.01, "lying still at the end")
	assert_eq(view.model().animation(), CavemanModel.DIE)
	view.set_dead(false)
	view.update_view(0.0, 50.0)
	assert_eq(view.model().animation(), CavemanModel.IDLE)
	var body := _player(0, [], true)
	assert_eq(body.model().animation(), CavemanModel.DIE)
	assert_almost_eq(body.model().animation_position(), length, 0.01, "already down when he comes into view")


func test_the_weapon_style_comes_from_the_main_hand() -> void:
	assert_eq(PlayerView.weapon_style_of(["pelt_loincloth", "flint_spear"] as Array[String]), "stab")
	assert_eq(PlayerView.weapon_style_of(["pelt_loincloth", "stone_axe"] as Array[String]), "", "a tool isn't a weapon")
	assert_eq(PlayerView.weapon_style_of([] as Array[String]), "")
