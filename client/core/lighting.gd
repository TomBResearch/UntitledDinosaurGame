class_name Lighting
## The daylight every outdoor scene and the character preview use (docs/design/art.md#light).
##
## Tuned so a face turned towards the camera renders close to its colour in the data and the
## palette: measured on the caveman, every skin tone and hair colour comes out at 0.8 to 1.07 times
## its data colour's brightness, and the darkest come out a little darker.
##
## Why the numbers are low: in the Compatibility renderer (WebGL 2), a directional light that casts
## shadows is drawn in its own pass, added on top of the ambient pass after both are turned into
## sRGB. So the sun and the ambient add up brighter than they would in linear light: sun 1.0 with
## ambient 0.5 (each about right alone) washed the pale skin tones out to white. Check with a
## render (docs/design/art.md#light) before changing these.

## The sun's light_energy (it casts shadows).
const SUN_ENERGY := 0.45
## The ambient light's colour and energy (Environment.AMBIENT_SOURCE_COLOR).
const AMBIENT_COLOUR := Color(0.75, 0.8, 0.85)
const AMBIENT_ENERGY := 0.25
## The sky behind everything.
const SKY_COLOUR := Color(0.62, 0.78, 0.9)


## Sets a scene's sun and environment to the daylight. Shadows stay on: the numbers assume them.
static func apply(sun: DirectionalLight3D, env: Environment) -> void:
	sun.light_energy = SUN_ENERGY
	sun.shadow_enabled = true
	env.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	env.ambient_light_color = AMBIENT_COLOUR
	env.ambient_light_energy = AMBIENT_ENERGY
