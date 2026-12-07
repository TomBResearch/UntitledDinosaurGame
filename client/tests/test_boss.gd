extends GutTest
## The Raptor matriarch in the client: the server runs her attacks and her call; the client draws her
## (a big raptor), shows her ground shapes like any other, and says in the chat box when she calls.


func test_creature_call_is_dispatched() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var call := Proto.CreatureCall.new()
	call.entity = 70001
	var w := Proto.Writer.new()
	assert_true(Proto.encode_into(w, call))
	assert_true(net.handle_frame(w.buf, 0.0))
	var got := get_signal_parameters(net, "creature_call", 0)[0] as Proto.CreatureCall
	assert_eq(got.entity, 70001)


func test_the_call_names_her() -> void:
	assert_eq(ChatLog.creature_call_text("raptor_matriarch", CreatureCatalog.shared()), "The Raptor matriarch calls for help!")


func test_she_is_drawn_as_a_big_raptor() -> void:
	var c := CreatureCatalog.shared()
	assert_true(c.has("raptor_matriarch"))
	assert_eq(c.shape_of("raptor_matriarch"), "raptor_matriarch")
	assert_gt(c.scale_of("raptor_matriarch"), c.scale_of("small_raptor"))
	assert_eq(c.level_of("raptor_matriarch"), 80)
	var m := Proto.EntityEnter.new()
	m.entity = 9
	m.kind = Proto.EntityKind.CREATURE
	m.type_id = "raptor_matriarch"
	m.name = "Raptor matriarch"
	m.position = Vector3i(-6800, 1200, -7200)
	m.hp = 255
	m.combat_level = 80
	var v := CreatureView.new()
	v.setup(m, 20, c)
	add_child_autofree(v)
	v.update_view(0.0, 0.0)
	assert_eq(v.label_text(), "Raptor matriarch (level 80)")
	assert_almost_eq((v.get_node("Model") as Node3D).scale.x, 1.8, 0.001)


func test_her_drop_is_a_known_item() -> void:
	assert_eq(ItemCatalog.shared().name_of("raptors_eye"), "Raptor's eye")
