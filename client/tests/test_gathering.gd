extends GutTest
## Gathering in the client: the node data, nodes drawn from the server's entities with a used-up
## look, the gathering animation, the right-click menu, and the server's messages in words. The
## client decides nothing: a click on a node only sends gather.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577
const UGG := 2097152
const TREE := 5
const ROCK := 6


## A NetClient that records the intents the game sends instead of opening a socket.
class FakeNet:
	extends NetClient
	var gathers: Array[int] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_gather(entity: int) -> void:
		gathers.append(entity)


func _node_enter(entity: int, node_id: String, at: Vector3i) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = entity
	m.kind = Proto.EntityKind.RESOURCE_NODE
	m.type_id = node_id
	m.position = at
	m.hp = 255
	return m


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _gather_msg(note: Proto.GatherNote, node_id: String) -> Proto.GatherMessage:
	var m := Proto.GatherMessage.new()
	m.note = note
	m.node_id = node_id
	return m


func test_the_catalog_reads_the_node_data() -> void:
	var c := NodeCatalog.shared()
	for id: String in ["fern_tree", "hardwood_tree", "rock", "flint_rock", "obsidian_rock", "bone_pit", "fossil_bed"]:
		assert_true(c.has(id), id)
		assert_ne(c.examine_of(id), "", id)
	assert_eq(c.name_of("fern_tree"), "Fern tree")
	assert_eq(c.action_of("fern_tree"), "Chop")
	assert_eq(c.action_of("rock"), "Mine")
	assert_eq(c.action_of("bone_pit"), "Dig")
	assert_eq(c.tool_of("flint_rock"), "pick")
	assert_eq(c.skill_of("fossil_bed"), "digging")
	assert_eq(c.shape_of("fern_tree"), "tree")
	assert_eq(c.shape_of("bone_pit"), "dig_site")
	assert_ne(c.colour_of("rock", false), c.colour_of("rock", true), "used up looks different")
	assert_eq(c.menu_labels("fern_tree"), PackedStringArray(["Chop Fern tree", "Examine Fern tree", "Cancel"]))
	assert_eq(c.name_of("from_the_future"), "from_the_future", "an unknown node shows its id")


func test_a_node_view_has_a_click_shape_and_a_used_up_look() -> void:
	var c := NodeCatalog.shared()
	for id: String in ["fern_tree", "rock", "bone_pit"]:
		var n := ResourceNodeView.new()
		n.setup(_node_enter(TREE, id, Vector3i(-1600, 98, 600)), c)
		add_child_autofree(n)
		assert_eq(n.position, Vector3(-16.0, 0.98, 6.0))
		var click: StaticBody3D = n.get_node("Click")
		assert_eq(click.collision_layer, 2, "nodes are clicked on their own layer")
		assert_eq(ResourceNodeView.entity_of(click), TREE)
		var body: MeshInstance3D = n.get_node("Body")
		var before := body.get_aabb().size * body.scale
		n.set_depleted(true)
		assert_true(n.depleted)
		var after := body.get_aabb().size * body.scale
		assert_lt(after.y, before.y, "%s: used up is lower" % id)
		n.set_depleted(false)
		assert_almost_eq((body.get_aabb().size * body.scale).y, before.y, 0.001, "%s: back again" % id)
	var tree := ResourceNodeView.new()
	tree.setup(_node_enter(TREE, "fern_tree", Vector3i.ZERO), c)
	add_child_autofree(tree)
	tree.set_depleted(true)
	var stump := (tree.get_node("Body") as MeshInstance3D).mesh
	assert_eq(stump, ResourceNodeView.model_mesh("fern_tree", true), "a chopped tree is its stump model")
	assert_eq(ResourceNodeView.entity_of(null), 0)


func test_nodes_and_gathering_come_from_the_server() -> void:
	var net: NetClient = autofree(NetClient.new())
	var manager: EntityManager = autofree(EntityManager.new())
	add_child(manager)
	manager.attach(net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	var depleted := Proto.NodeState.new()
	depleted.entity = ROCK
	depleted.depleted = true
	net.handle_frame(_frame([_node_enter(TREE, "fern_tree", Vector3i(-1600, 98, 600)),
			_node_enter(ROCK, "rock", Vector3i(400, 168, 1000)), depleted]), NetClient.now_ms())
	assert_eq(manager.node_count(), 2)
	assert_eq(manager.count(), 2, "nodes aren't players")
	assert_false(manager.node_view(TREE).depleted)
	assert_true(manager.node_view(ROCK).depleted, "a node that's used up when it comes into view")

	var started := Proto.GatherStarted.new()
	started.entity = UGG
	started.node = TREE
	net.handle_frame(_frame([started]), NetClient.now_ms())
	var ugg := manager.view(UGG)
	assert_true(ugg.gathering)
	ugg.update_view(net.server_tick_now(), PlayerView.GATHER_SWING_S * 250.0)
	assert_eq(ugg.model().animation(), "chop", "the gathering animation for the tree's skill plays")
	var stopped := Proto.GatherStopped.new()
	stopped.entity = UGG
	var back := Proto.NodeState.new()
	back.entity = ROCK
	net.handle_frame(_frame([stopped, back]), NetClient.now_ms())
	assert_false(ugg.gathering)
	ugg.update_view(net.server_tick_now(), 16.0)
	assert_eq(ugg.model().animation(), CavemanModel.IDLE)
	assert_false(manager.node_view(ROCK).depleted)

	var leave := Proto.EntityLeave.new()
	leave.entity = TREE
	net.handle_frame(_frame([leave]), NetClient.now_ms())
	assert_null(manager.node_view(TREE))
	assert_eq(manager.node_count(), 1)


func test_each_gathering_animation_is_one_swing_long() -> void:
	var scene: PackedScene = load("res://entities/player/caveman.tscn")
	var model: CavemanModel = scene.instantiate()
	add_child_autofree(model)
	for anim: String in PlayerView.GATHERS.values():
		assert_almost_eq(model.animation_length(anim), PlayerView.GATHER_SWING_S, 0.001, anim)


func test_gather_messages_are_explained() -> void:
	var n := NodeCatalog.shared()
	var i := ItemCatalog.shared()
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.INVENTORY_FULL, "fern_tree"), n, i), "Your inventory is full.")
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.DEPLETED, "rock"), n, i), "There's nothing left to mine here.")
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.NO_TOOL, "fern_tree"), n, i), "You need an axe to chop that.")
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.NO_TOOL, "bone_pit"), n, i), "You need a shovel to dig that.")
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.TOOL_TIER, "rock"), n, i), "You need a better pick to mine that.")
	assert_eq(ChatLog.gather_text(_gather_msg(Proto.GatherNote.CANT_REACH, "rock"), n, i), "You can't reach that.")
	var level := _gather_msg(Proto.GatherNote.LEVEL_TOO_LOW, "hardwood_tree")
	level.skill = "lumberjacking"
	level.level = 15
	assert_eq(ChatLog.gather_text(level, n, i), "You need level 15 Lumberjacking to chop that.")
	var tool := _gather_msg(Proto.GatherNote.TOOL_LEVEL, "fern_tree")
	tool.skill = "lumberjacking"
	tool.level = 30
	tool.item_id = "obsidian_axe"
	assert_eq(ChatLog.gather_text(tool, n, i), "You need level 30 Lumberjacking to use your obsidian axe.")


func test_gather_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var state := Proto.NodeState.new()
	state.entity = TREE
	state.depleted = true
	var started := Proto.GatherStarted.new()
	started.entity = GRUG
	started.node = TREE
	var stopped := Proto.GatherStopped.new()
	stopped.entity = GRUG
	assert_true(net.handle_frame(_frame([state, started, stopped, _gather_msg(Proto.GatherNote.DEPLETED, "fern_tree")]), 0.0))
	assert_true((get_signal_parameters(net, "node_state_changed", 0)[0] as Proto.NodeState).depleted)
	assert_eq((get_signal_parameters(net, "gather_started", 0)[0] as Proto.GatherStarted).node, TREE)
	assert_eq((get_signal_parameters(net, "gather_stopped", 0)[0] as Proto.GatherStopped).entity, GRUG)
	assert_eq((get_signal_parameters(net, "gather_message", 0)[0] as Proto.GatherMessage).node_id, "fern_tree")


func test_the_game_screen_sends_gather_and_shows_examine_and_messages() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_node_enter(TREE, "fern_tree", Vector3i(-1600, 98, 600))]), NetClient.now_ms())
	var chat: ChatBox = g.get_node("Hud/ChatBox")

	g.choose_node_option(TREE, GameScreen.NODE_GATHER)
	assert_eq(net.gathers, [TREE] as Array[int], "a left click (or Chop) only sends gather")
	g.choose_node_option(TREE, GameScreen.NODE_EXAMINE)
	assert_string_contains(chat.shown_text(), NodeCatalog.shared().examine_of("fern_tree"))
	assert_eq(net.gathers.size(), 1, "examine doesn't ask the server")
	g.choose_node_option(999, GameScreen.NODE_GATHER)
	assert_eq(net.gathers.size(), 1, "a node that isn't in view")

	var p := GameScreen.Picked.new()
	p.node = TREE
	g.open_world_menu([p] as Array[GameScreen.Picked], Vector2(100, 100))
	var menu: WorldMenu = g.get_node("Hud/WorldMenu")
	assert_eq(menu.labels(), PackedStringArray(["Chop Fern tree", "Walk here", "Examine Fern tree", "Cancel"]))
	menu.id_pressed.emit(0)
	assert_eq(net.gathers, [TREE, TREE] as Array[int], "picking Chop from the menu")
	menu.hide()

	net.handle_frame(_frame([_gather_msg(Proto.GatherNote.INVENTORY_FULL, "fern_tree")]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "Your inventory is full.")
