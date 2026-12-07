shader_type spatial;
// A creature's one material (docs/design/art.md#colour). Every face of the model takes its colour
// from one square of the shared palette. The creature row (palette.json's colours with a
// creature_tint) is drawn from the creature's data colour (data/creatures/*.json model.colour), set
// per colour by CreatureModel, which also sets `tints` from CreatureModel.TINTS (one per square: the
// colour times x, then mixed towards white by y; the same as palette.json's creature_tint).
render_mode cull_back, specular_disabled;

uniform sampler2D palette : source_color, filter_nearest, repeat_disable;
uniform vec3 body_colour : source_color = vec3(0.54, 0.48, 0.25);
uniform vec2 tints[8];
uniform float cells = 16.0;
uniform float tint_row = 6.0;

void fragment() {
	vec2 cell = floor(UV * cells);
	vec3 c = texture(palette, UV).rgb;
	if (abs(cell.y - tint_row) < 0.5) {
		vec2 t = tints[clamp(int(cell.x), 0, 7)];
		c = mix(body_colour * t.x, vec3(1.0), t.y);
	}
	ALBEDO = c;
	ROUGHNESS = 1.0;
}
