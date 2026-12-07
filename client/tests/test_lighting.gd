extends GutTest
## The daylight (core/lighting.gd): the region and the character preview use it, so colours read
## as their data does (measured in docs/design/art.md#light; the headless tests can't render).

const REGION := "res://regions/test_greybox/region.tscn"
const PREVIEW := preload("res://ui/caveman_preview/caveman_preview.tscn")


func _assert_daylight(sun: DirectionalLight3D, env: Environment, where: String) -> void:
	assert_almost_eq(sun.light_energy, Lighting.SUN_ENERGY, 0.001, where + ": sun energy")
	assert_true(sun.shadow_enabled, where + ": the sun casts shadows (the numbers assume them)")
	assert_eq(env.ambient_light_source, Environment.AMBIENT_SOURCE_COLOR, where + ": ambient source")
	assert_true(env.ambient_light_color.is_equal_approx(Lighting.AMBIENT_COLOUR), where + ": ambient colour")
	assert_almost_eq(env.ambient_light_energy, Lighting.AMBIENT_ENERGY, 0.001, where + ": ambient energy")
	assert_eq(env.tonemap_mode, Environment.TONE_MAPPER_LINEAR, where + ": no tonemapping")


func test_the_region_is_lit_by_daylight() -> void:
	var scene: PackedScene = load(REGION)
	var region: Node = scene.instantiate()
	var env: WorldEnvironment = region.get_node("Environment")
	_assert_daylight(region.get_node("Sun") as DirectionalLight3D, env.environment, "test_greybox")
	region.free()


func test_the_preview_is_lit_by_daylight() -> void:
	var preview: CavemanPreview = PREVIEW.instantiate()
	add_child_autofree(preview)
	var env: WorldEnvironment = preview.get_node("View/Stage/Env")
	_assert_daylight(preview.get_node("View/Stage/Sun") as DirectionalLight3D, env.environment, "preview")


func test_the_sun_and_ambient_add_up_to_about_daylight() -> void:
	# The sun's shadowed pass is added to the ambient pass after both are turned into sRGB, so a
	# face turned square to the sun gets about this much of its colour: keep it near 1 so pale
	# skin doesn't wash out to white (it was about 1.6 with sun 1.0 and ambient 0.5).
	var ambient := Lighting.AMBIENT_ENERGY * Lighting.AMBIENT_COLOUR.get_luminance()
	var brightest := pow(ambient, 1.0 / 2.2) + pow(Lighting.SUN_ENERGY, 1.0 / 2.2)
	assert_between(brightest, 1.0, 1.25, "a sunlit face's brightness, in sRGB")
