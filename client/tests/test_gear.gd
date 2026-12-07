extends GutTest
## Gear on the caveman and items on the ground (docs/design/art.md#items): every item he can wear
## or hold has a model in the right place, the heaviest kit stays within the triangle budget, worn
## pieces cover the body parts they replace, long things are carried upright, and every item has a
## model to lie on the ground with.

const CAVEMAN := preload("res://entities/player/caveman.tscn")
## The character budget (docs/design/art.md#budgets).
const MAX_TRIANGLES := 3000
## A full hide set with the cape, necklace and ring.
const HIDE_SET: Array[String] = ["hide_cap", "hide_tunic", "hide_gloves", "hide_leggings",
		"hide_boots", "fur_cape", "tooth_necklace", "shell_ring"]


func _model() -> CavemanModel:
	var model: CavemanModel = CAVEMAN.instantiate()
	add_child_autofree(model)
	return model


func _bodies() -> PackedStringArray:
	return AppearanceCatalog.shared().ids("bodyType")


func test_every_equippable_item_has_a_model_for_every_body_type() -> void:
	var items := ItemCatalog.shared()
	var model := _model()
	var checked := 0
	for id in items.ids():
		var slot := items.slot_of(id)
		if slot == "" or slot == "ammo":
			continue
		checked += 1
		for body in _bodies():
			model.apply({"bodyType": body})
			model.apply_worn([id] as Array[String])
			if slot == "main_hand" or slot == "off_hand":
				assert_eq(model.held_showing(), [id] as Array[String], "%s is in his hand (%s)" % [id, body])
			else:
				assert_eq(model.gear_showing(), [id] as Array[String], "%s is worn (%s)" % [id, body])
	assert_eq(checked, ItemModels.held_ids().size() + 10, "every weapon and tool, and the 10 worn pieces")


func test_held_items_go_in_the_right_hand() -> void:
	# A slingshot is held out in the off hand and pulled with the main hand; everything else in the
	# main hand.
	var items := ItemCatalog.shared()
	for id in items.ids():
		if items.slot_of(id) != "main_hand":
			continue
		var ranged := JsonRead.text(items.weapon_of(id), "style") == "ranged"
		assert_eq(ItemModels.hand_of(id), "off_hand" if ranged else "main_hand", id)
	for id in ItemModels.held_ids():
		assert_eq(items.slot_of(id), "main_hand", "%s is held, so it's a weapon or tool" % id)


func test_a_held_item_sits_in_his_fist_and_follows_his_hand() -> void:
	var model := _model()
	model.drive()
	var sk := model.skeleton()
	for body in _bodies():
		model.apply({"bodyType": body})
		model.apply_worn(["bone_club"] as Array[String])
		var mesh := CavemanModel.part_mesh("held__bone_club__" + body)
		assert_not_null(mesh, body)
		if mesh == null:
			continue
		var arrays := mesh.surface_get_arrays(0)
		var bones: PackedInt32Array = arrays[Mesh.ARRAY_BONES]
		var weights: PackedFloat32Array = arrays[Mesh.ARRAY_WEIGHTS]
		var skin := model.drawn().skin
		assert_eq(skin.get_bind_name(bones[0]), &"hand_r", "bound to the right hand")
		assert_eq(weights[0], 1.0, "wholly")
		# At rest, the item's grip (its origin in items.glb) is at the body type's socket: the
		# vertices skinned to their rest place have their middle near it (a club is short).
		var bone := sk.find_bone("hand_r")
		var socket_at := sk.get_bone_global_rest(sk.find_bone("socket_main_hand__" + body)).origin
		var verts: PackedVector3Array = arrays[Mesh.ARRAY_VERTEX]
		var to_rest := sk.get_bone_global_rest(bone) * skin.get_bind_pose(bones[0])
		var nearest := INF
		for v in verts:
			nearest = minf(nearest, (to_rest * v).distance_to(socket_at))
		assert_lt(nearest, 0.08, "%s: the handle is in his fist" % body)


func test_the_heaviest_kit_is_within_the_triangle_budget() -> void:
	# The heaviest worn piece in each slot (gloves, boots and leggings replace his hands, feet and
	# legs, so they're counted too), and the heaviest thing to hold.
	var c := AppearanceCatalog.shared()
	var model := _model()
	var heaviest := ""
	var most_held := 0
	for id in ItemModels.held_ids():
		var tris := ItemModels.held_mesh(id).surface_get_array_index_len(0) / 3
		if tris > most_held:
			most_held = tris
			heaviest = id
	var kits: Array = [
		HIDE_SET + ([heaviest] as Array[String]),
		["hide_tunic", "pelt_loincloth", "fur_cape", "shell_necklace", "shell_ring", heaviest] as Array[String],
	]
	var most := 0
	for kit: Array[String] in kits:
		model.apply_worn(kit)
		for body in c.ids("bodyType"):
			for hair in c.ids("hairStyle"):
				for beard in c.ids("beard"):
					model.apply({"bodyType": body, "hairStyle": hair, "beard": beard})
					most = maxi(most, model.triangles_showing())
	gut.p("the most triangles a caveman shows: %d (holding %s, %d)" % [most, heaviest, most_held])
	assert_gt(most, 0)
	assert_lte(most, MAX_TRIANGLES)


func test_worn_pieces_cover_the_parts_they_replace() -> void:
	var model := _model()
	model.apply({"bodyType": "lean", "hairStyle": "shaggy", "beard": "short"})
	model.apply_worn(["pelt_loincloth"] as Array[String])
	for part: String in ["body__lean", "legs__lean", "hands__lean", "feet__lean", "hair__shaggy"]:
		assert_has(model.parts_showing(), part)
	model.apply_worn(HIDE_SET)
	var parts := model.parts_showing()
	for part: String in ["legs__lean", "hands__lean", "feet__lean", "hair__shaggy"]:
		assert_does_not_have(parts, part, "covered by the hide set")
	assert_has(parts, "hair__shaggy__capped", "his hair is cut short under the cap")
	assert_has(parts, "body__lean")
	assert_eq(model.gear_showing(), HIDE_SET)
	model.apply({"bodyType": "lean", "hairStyle": "bald"})
	for part in model.parts_showing():
		assert_false(part.begins_with("hair__"), "a bald head under the cap: %s" % part)


func test_he_carries_long_things_upright() -> void:
	var model := _model()
	model.drive()
	for id: String in ["flint_spear", "fern_staff", "basalt_fishing_spear", "stone_shovel"]:
		model.apply_worn([id] as Array[String])
		assert_true(ItemModels.is_upright(id), id)
		assert_true(model.carrying(), id)
		model.animate(CavemanModel.WALK, 0.2, 0.0)
		assert_eq(model.animation(), "walk_carry", id)
		model.animate("attack_spear", 0.2, 0.0)
		assert_eq(model.animation(), "attack_spear", "attacks aren't changed")
	for id: String in ["bone_club", "stone_axe", "fern_slingshot", "sharp_tooth_dagger"]:
		model.apply_worn([id] as Array[String])
		assert_false(model.carrying(), id)
		model.animate(CavemanModel.IDLE, 0.2, 0.0)
		assert_eq(model.animation(), CavemanModel.IDLE, id)
	for anim: String in CavemanModel.CARRIED:
		var carried: String = CavemanModel.CARRIED[anim]
		assert_has(CavemanModel.LOOPING, carried)
		assert_almost_eq(model.animation_length(carried), model.animation_length(anim), 0.001,
				"%s keeps %s's stride" % [carried, anim])


func test_gathering_shows_the_tool_the_server_picked() -> void:
	var e := Proto.EntityEnter.new()
	e.entity = 5
	e.kind = Proto.EntityKind.PLAYER
	e.name = "Ugg"
	e.worn = ["pelt_loincloth", "flint_spear"] as Array[String]
	var view: PlayerView = preload("res://entities/player/player_view.tscn").instantiate()
	view.setup(e, 20, false)
	add_child_autofree(view)
	var model := view.model()
	assert_eq(model.held_showing(), ["flint_spear"] as Array[String])
	view.set_gathering(true, Vector3(0, 0, -1), "lumberjacking", "stone_axe")
	assert_eq(model.held_showing(), ["stone_axe"] as Array[String], "the axe takes the spear's place")
	assert_eq(model.gear_showing(), ["pelt_loincloth"] as Array[String])
	assert_false(model.carrying(), "an axe isn't carried upright")
	view.update_view(0.0, 300.0)
	view.set_gathering(true, Vector3(0, 0, -1), "lumberjacking", "obsidian_axe")
	assert_eq(model.held_showing(), ["obsidian_axe"] as Array[String], "a better tool picked up")
	view.update_view(0.0, 100.0)
	assert_almost_eq(model.animation_position(), 0.4, 0.02, "the swing carries on")
	view.set_gathering(false, Vector3.ZERO)
	assert_eq(model.held_showing(), ["flint_spear"] as Array[String], "back to his spear")
	assert_true(model.carrying())
	view.set_gathering(true, Vector3(0, 0, -1), "herbology", "")
	assert_eq(model.held_showing(), ["flint_spear"] as Array[String], "picking by hand changes nothing")
	# Worn changes while gathering keep the tool in his hand.
	view.set_gathering(true, Vector3(0, 0, -1), "excavating", "stone_pick")
	view.apply_worn(["hide_tunic", "bone_club"] as Array[String])
	assert_eq(model.held_showing(), ["stone_pick"] as Array[String])
	assert_eq(model.gear_showing(), ["hide_tunic"] as Array[String])


func test_krag_holds_his_spear() -> void:
	assert_has(NpcCatalog.shared().worn_of("krag"), "flint_spear")
	assert_eq(ItemModels.hand_of("flint_spear"), "main_hand")


func test_every_item_has_a_ground_model() -> void:
	var items := ItemCatalog.shared()
	for id in items.ids():
		var mesh := ItemModels.ground_mesh(id)
		assert_not_null(mesh, "%s has a ground model" % id)
		if mesh == null:
			continue
		var box := ItemModels.ground_transform(id) * mesh.get_aabb()
		# Rocks and stems are bedded in a little.
		assert_between(box.position.y, -0.04, 0.02, "%s lies on the ground" % id)
		assert_lt(maxf(box.size.x, box.size.z), 2.0, "%s is a small thing" % id)
		assert_gt(maxf(box.size.x, box.size.z), 0.12, "%s is big enough to see from the camera" % id)


func test_a_ground_item_shows_its_model() -> void:
	var m := Proto.GroundItem.new()
	m.entity = 9
	m.item_id = "flint_spear"
	m.qty = 1
	var v := GroundItemView.new()
	add_child_autofree(v)
	v.setup(m, ItemCatalog.shared())
	assert_eq(v.model().mesh, ItemModels.ground_mesh("flint_spear"))
	assert_eq(v.model().material_override, ItemModels.MATERIAL)
