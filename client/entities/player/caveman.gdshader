shader_type spatial;
// The caveman's one material (docs/design/art.md#colour). Every face of the model takes its colour
// from one square of the shared palette. The last row of squares is the tint row: those are drawn
// from the look's skin tone and hair colour (data/appearance.json), set per look by CavemanModel,
// which also sets `tints` from CavemanModel.TINTS (one per square: how far the skin tone goes
// towards the hair colour, then times, then towards white; the same as palette.json's tints).
render_mode cull_back, specular_disabled;

uniform sampler2D palette : source_color, filter_nearest, repeat_disable;
uniform vec3 skin_colour : source_color = vec3(0.79, 0.58, 0.44);
uniform vec3 hair_colour : source_color = vec3(0.42, 0.26, 0.15);
uniform vec3 tints[8];
uniform float cells = 16.0;

void fragment() {
	vec2 cell = floor(UV * cells);
	vec3 c = texture(palette, UV).rgb;
	if (cell.y >= cells - 1.0) {
		vec3 t = tints[clamp(int(cell.x), 0, 7)];
		c = mix(skin_colour, hair_colour, t.x) * t.y;
		c = mix(c, vec3(1.0), t.z);
	}
	ALBEDO = c;
	ROUGHNESS = 1.0;
}
