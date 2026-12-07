extends GutTest
## Sound (docs/architecture/client.md#sound): every sound built from its recipe is there and used,
## which sound plays for what the server sends, footsteps and gathering strikes from what the
## client already draws, range, the settings saved on this device, and the settings window.

const GAME := preload("res://screens/game/game.tscn")
const PLAYER := preload("res://entities/player/player_view.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577
const UGG := 2097152
const TREE := 5
const POOL := 6
const FAR_RAPTOR := 7
const AUDIO_DIR := "res://assets/audio"


## A NetClient that never opens a socket.
class FakeNet:
	extends NetClient

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _enter(entity: int, kind: Proto.EntityKind, type_id: String, at: Vector3i) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = entity
	m.kind = kind
	m.type_id = type_id
	m.position = at
	m.hp = 255
	return m


## A connection, an entity manager and a sound player with its own flat sounds, after welcome.
func _world() -> Array:
	var net: NetClient = autofree(NetClient.new())
	var manager: EntityManager = autofree(EntityManager.new())
	add_child(manager)
	manager.attach(net)
	var flat: UiSound = autofree(UiSound.new(SettingsStore.memory()))
	add_child(flat)
	var sounds: SoundPlayer = autofree(SoundPlayer.new())
	add_child(sounds)
	sounds.attach(net, manager, null, flat)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	return [net, manager, sounds, flat]


# --- The sounds themselves --------------------------------------------------------------------


func test_every_sound_has_its_file_and_every_file_is_used() -> void:
	for id in SoundMap.ALL:
		assert_not_null(SoundMap.stream(id), "%s.wav (run tools/synth-audio.py)" % id)
	var files: Array[String] = []
	for f in DirAccess.get_files_at(AUDIO_DIR):
		if f.ends_with(".wav"):
			files.append(f.get_basename())
	files.sort()
	var all := SoundMap.ALL.duplicate()
	all.sort()
	assert_eq(files, all, "every built sound is played, and nothing else is in assets/audio")
	assert_null(SoundMap.stream("from_the_future"), "an unknown id plays nothing")


func test_only_the_ambient_sound_loops() -> void:
	for id in SoundMap.ALL:
		var s := SoundMap.stream(id) as AudioStreamWAV
		assert_not_null(s, id)
		if s == null:
			continue
		var loops := s.loop_mode != AudioStreamWAV.LOOP_DISABLED
		assert_eq(loops, id == SoundMap.AMBIENT_VALLEY, "%s loops: %s" % [id, loops])
		assert_true(s.get_length() > 0.0 and s.get_length() <= 8.0, "%s is short" % id)


# --- What plays for what --------------------------------------------------------------------


func test_a_hit_or_a_miss() -> void:
	assert_eq(SoundMap.for_hit(7), SoundMap.HIT)
	assert_eq(SoundMap.for_hit(1), SoundMap.HIT)
	assert_eq(SoundMap.for_hit(0), SoundMap.MISS, "0 is a miss, or a hit that did nothing")


func test_each_gathering_skill_has_its_strike() -> void:
	assert_eq(SoundMap.for_gather("lumberjacking", 0), SoundMap.CHOP)
	assert_eq(SoundMap.for_gather("excavating", 4), SoundMap.MINE)
	assert_eq(SoundMap.for_gather("digging", 1), SoundMap.DIG)
	assert_eq(SoundMap.for_gather("herbology", 2), SoundMap.PICK)
	assert_eq(SoundMap.for_gather("angling", 0), SoundMap.SPLASH)
	assert_eq(SoundMap.for_gather("angling", 1), "", "a splash only every third swing")
	assert_eq(SoundMap.for_gather("angling", 2), "")
	assert_eq(SoundMap.for_gather("angling", 3), SoundMap.SPLASH)
	assert_eq(SoundMap.for_gather("", 0), "", "making things at a station is quiet")
	assert_eq(SoundMap.for_gather("from_the_future", 0), "")
	var c := NodeCatalog.shared()
	for id: String in ["fern_tree", "rock", "bone_pit", "muddy_shallows", "horsetail_patch"]:
		assert_ne(SoundMap.for_gather(c.skill_of(id), 0), "", "every kind of node in data has a sound: %s" % id)


func test_every_region_has_the_valley_ambience() -> void:
	assert_eq(SoundMap.ambient_for("test_greybox"), SoundMap.AMBIENT_VALLEY)


# --- Sounds from the server's messages -----------------------------------------------------------


func test_hits_misses_and_deaths_play_where_they_happen() -> void:
	var w := _world()
	var net: NetClient = w[0]
	var sounds: SoundPlayer = w[2]
	var hit := Proto.Hit.new()
	hit.target = UGG
	hit.source = GRUG
	hit.amount = 4
	var miss := Proto.Hit.new()
	miss.target = GRUG
	miss.source = UGG
	var died := Proto.Died.new()
	died.entity = UGG
	net.handle_frame(_frame([hit, miss, died]), NetClient.now_ms())
	assert_eq(sounds.played, [SoundMap.HIT, SoundMap.MISS, SoundMap.DEATH] as Array[String])


func test_nothing_plays_past_the_range_or_for_what_isnt_in_view() -> void:
	var w := _world()
	var net: NetClient = w[0]
	var sounds: SoundPlayer = w[2]
	var far := _enter(FAR_RAPTOR, Proto.EntityKind.CREATURE, "small_raptor", Vector3i(9000, 0, 9000))
	net.handle_frame(_frame([far]), NetClient.now_ms())
	var hit := Proto.Hit.new()
	hit.target = FAR_RAPTOR
	hit.amount = 3
	var gone := Proto.Hit.new()
	gone.target = 999
	gone.amount = 3
	net.handle_frame(_frame([hit, gone]), NetClient.now_ms())
	assert_eq(sounds.played, [] as Array[String], "127 m away, and not in view")
	assert_true(sounds.play_at(SoundMap.HIT, sounds.listener_position() + Vector3(SoundPlayer.RANGE_M - 1.0, 0, 0)))
	assert_false(sounds.play_at(SoundMap.HIT, sounds.listener_position() + Vector3(SoundPlayer.RANGE_M + 1.0, 0, 0)))


func test_the_listener_is_at_your_head() -> void:
	var w := _world()
	var manager: EntityManager = w[1]
	var sounds: SoundPlayer = w[2]
	sounds._follow()
	assert_almost_eq(sounds.listener_position(),
			manager.self_view.global_position + Vector3.UP * SoundPlayer.LISTENER_HEIGHT_M, Vector3.ONE * 0.001)


func test_level_ups_and_eating_play_flat() -> void:
	var w := _world()
	var net: NetClient = w[0]
	var sounds: SoundPlayer = w[2]
	var flat: UiSound = w[3]
	var lvl := Proto.LevelUp.new()
	lvl.skill = 1
	lvl.level = 2
	var ate := Proto.Ate.new()
	ate.item_id = "cooked_lungfish"
	net.handle_frame(_frame([lvl, ate]), NetClient.now_ms())
	assert_eq(flat.played, [SoundMap.LEVEL_UP, SoundMap.EAT] as Array[String])
	assert_eq(sounds.played, [] as Array[String], "not placed in the world")


func test_too_many_footsteps_never_cut_other_sounds_off() -> void:
	var w := _world()
	var sounds: SoundPlayer = w[2]
	var at := sounds.listener_position()
	var steps := 0
	for i in SoundPlayer.VOICES + 4:
		if sounds.play_at(SoundMap.STEP, at, false):
			steps += 1
	assert_eq(steps, SoundPlayer.VOICES, "footsteps wait for a free voice")
	assert_true(sounds.play_at(SoundMap.HIT, at), "a hit always gets a voice")


# --- Footsteps and gathering strikes ---------------------------------------------------------------


func test_a_footstep_every_stride() -> void:
	var view: PlayerView = autofree(PLAYER.instantiate())
	add_child(view)
	var enter := _enter(1, Proto.EntityKind.PLAYER, "", Vector3i.ZERO)
	var path := Proto.Path.new()
	path.speed = 400
	path.waypoints = [Vector3i(0, 0, 0), Vector3i(2000, 0, 0)]
	enter.path = path
	view.setup(enter, 20, false)
	watch_signals(view)
	view.update_view(0.0, 0.0)
	for t in range(1, 61):
		view.update_view(float(t) / 4.0, 12.5)
	# 15 ticks at 20 Hz and 4 m/s: 3 m, running, with a foot down every RUN_STEP_M.
	assert_signal_emit_count(view, "stepped", floori(3.0 / PlayerView.RUN_STEP_M))
	view.update_view(200.0, 50.0)
	view.update_view(201.0, 50.0)
	assert_signal_emit_count(view, "stepped", floori(3.0 / PlayerView.RUN_STEP_M), "at the end of the path: no more steps")


func test_a_strike_at_the_bottom_of_each_gathering_swing() -> void:
	assert_eq(PlayerView.strikes_by(0.0), 0)
	assert_eq(PlayerView.strikes_by(PlayerView.GATHER_SWING_S * 0.49), 0)
	assert_eq(PlayerView.strikes_by(PlayerView.GATHER_SWING_S * 0.51), 1, "where the swing strikes")
	assert_eq(PlayerView.strikes_by(PlayerView.GATHER_SWING_S * 2.51), 3)


func test_gathering_strikes_play_the_nodes_sound() -> void:
	var w := _world()
	var net: NetClient = w[0]
	var manager: EntityManager = w[1]
	var sounds: SoundPlayer = w[2]
	net.handle_frame(_frame([_enter(TREE, Proto.EntityKind.RESOURCE_NODE, "fern_tree", Vector3i(-1600, 98, 600)),
			_enter(POOL, Proto.EntityKind.RESOURCE_NODE, "muddy_shallows", Vector3i(-1600, 98, 900))]), NetClient.now_ms())
	var started := Proto.GatherStarted.new()
	started.entity = GRUG
	started.node = TREE
	net.handle_frame(_frame([started]), NetClient.now_ms())
	var grug := manager.view(GRUG)
	assert_eq(grug.gather_skill, "lumberjacking")
	var t := net.server_tick_now()
	for i in 4:
		grug.update_view(t, PlayerView.GATHER_SWING_S * 500.0)
	assert_eq(sounds.played, [SoundMap.CHOP, SoundMap.CHOP] as Array[String], "two swings, two chops")

	sounds.played.clear()
	started.node = POOL
	net.handle_frame(_frame([started]), NetClient.now_ms())
	for i in 8:
		grug.update_view(t, PlayerView.GATHER_SWING_S * 500.0)
	assert_eq(sounds.played, [SoundMap.SPLASH, SoundMap.SPLASH] as Array[String], "four swings: a splash on the first and fourth")

	sounds.played.clear()
	grug.set_gathering(true, Vector3.ZERO)
	for i in 4:
		grug.update_view(t, PlayerView.GATHER_SWING_S * 500.0)
	assert_eq(sounds.played, [] as Array[String], "making things at a station is quiet")


# --- Settings ---------------------------------------------------------------------------------------


func test_settings_default_and_survive_a_reload() -> void:
	var store := SettingsStore.memory()
	var s := SoundSettings.loaded(store)
	assert_almost_eq(s.volume, SoundSettings.DEFAULT_VOLUME, 0.0001)
	assert_false(s.muted)
	s.set_volume(0.35)
	s.set_muted(true)
	var again := SoundSettings.loaded(store)
	assert_almost_eq(again.volume, 0.35, 0.0001)
	assert_true(again.muted)
	again.set_muted(false)
	assert_false(SoundSettings.loaded(store).muted)
	SoundSettings.new().apply()


func test_settings_saved_in_a_file_survive_a_restart() -> void:
	var path := "user://test_sound_settings_%d.cfg" % Time.get_ticks_usec()
	var s := SoundSettings.loaded(SettingsStore.file(path))
	s.set_volume(0.6)
	s.set_muted(true)
	var again := SoundSettings.loaded(SettingsStore.file(path))
	assert_almost_eq(again.volume, 0.6, 0.0001)
	assert_true(again.muted)
	DirAccess.remove_absolute(path)
	SoundSettings.new().apply()


func test_odd_saved_values_fall_back_to_sensible_ones() -> void:
	var store := SettingsStore.memory()
	store.write(SoundSettings.KEY_VOLUME, "loud")
	store.write(SoundSettings.KEY_MUTED, "maybe")
	var s := SoundSettings.loaded(store)
	assert_almost_eq(s.volume, SoundSettings.DEFAULT_VOLUME, 0.0001)
	assert_false(s.muted)
	store.write(SoundSettings.KEY_VOLUME, "7")
	assert_almost_eq(SoundSettings.loaded(store).volume, 1.0, 0.0001, "clamped to 100%")
	store.write(SoundSettings.KEY_VOLUME, "-1")
	assert_almost_eq(SoundSettings.loaded(store).volume, 0.0, 0.0001)


func test_settings_go_on_the_master_bus() -> void:
	var s := SoundSettings.loaded(SettingsStore.memory())
	s.set_volume(0.5)
	assert_almost_eq(AudioServer.get_bus_volume_db(0), linear_to_db(0.25), 0.01, "volume squared, so the slider feels even")
	assert_false(AudioServer.is_bus_mute(0))
	s.set_muted(true)
	assert_true(AudioServer.is_bus_mute(0))
	s.set_muted(false)
	s.set_volume(0.0)
	assert_true(AudioServer.is_bus_mute(0), "the slider at 0 is silent")
	assert_eq(s.volume_db(), SoundSettings.SILENT_DB)
	SoundSettings.new().apply()
	assert_false(AudioServer.is_bus_mute(0))


# --- Clicks and the settings window ------------------------------------------------------------


func test_buttons_and_menus_click() -> void:
	var ui: UiSound = autofree(UiSound.new(SettingsStore.memory()))
	add_child(ui)
	var b: Button = autofree(Button.new())
	add_child(b)
	b.pressed.emit()
	var menu: ContextMenu = autofree(ContextMenu.new())
	add_child(menu)
	menu.add_item("Cancel")
	menu.index_pressed.emit(0)
	assert_eq(ui.played, [SoundMap.CLICK, SoundMap.CLICK] as Array[String])


func test_the_settings_window_changes_and_saves_the_settings() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var store := SettingsStore.memory()
	var s := SoundSettings.loaded(store)
	g.settings_panel.bind(s)
	assert_false(g.settings_panel.visible)
	g.settings_button.toggled.emit(true)
	assert_true(g.settings_panel.visible)
	assert_eq(g.settings_panel.volume_slider().value, 80.0, "shows the saved volume")
	g.settings_panel.volume_slider().value = 40.0
	g.settings_panel.mute_box().button_pressed = true
	assert_eq(store.read(SoundSettings.KEY_VOLUME), "0.4")
	assert_eq(store.read(SoundSettings.KEY_MUTED), "1")
	assert_eq(g.settings_panel.percent_label().text, "40%")
	g.settings_panel.close_button().pressed.emit()
	assert_false(g.settings_panel.visible)
	assert_false(g.settings_button.button_pressed, "the button follows the window")
	SoundSettings.new().apply()


func test_the_settings_button_sits_left_of_characters_and_log_out() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	opts.use_platform = true
	g.start(opts, autofree(FakeNet.new()) as FakeNet, "ticket")
	var characters: Button = g.get_node("Hud/Characters")
	assert_true(g.settings_button.offset_right < characters.offset_left, "doesn't cover Characters")


func test_the_game_plays_the_regions_ambience() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	var net: FakeNet = autofree(FakeNet.new())
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	assert_eq(g.sounds.ambient, SoundMap.AMBIENT_VALLEY)
	assert_true(g.sounds.ambient_playing())
