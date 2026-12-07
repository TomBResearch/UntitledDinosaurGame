class_name SettingsPanel
extends PanelContainer
## The settings window, opened by the HUD's Settings button: one volume for every sound (0-100%)
## and Mute. Changes are heard at once and saved on this device (SoundSettings); nothing goes to
## the server.

var settings: SoundSettings = null

var _slider := HSlider.new()
var _percent := Label.new()
var _mute := CheckBox.new()
var _close := Button.new()


func _ready() -> void:
	custom_minimum_size.x = 260
	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 6)
	add_child(box)
	var header := HBoxContainer.new()
	box.add_child(header)
	var title := Label.new()
	title.text = "Settings"
	title.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	header.add_child(title)
	_close.name = "Close"
	_close.text = "×"
	_close.focus_mode = Control.FOCUS_NONE
	_close.pressed.connect(func() -> void: visible = false)
	header.add_child(_close)
	var row := HBoxContainer.new()
	box.add_child(row)
	var label := Label.new()
	label.text = "Volume"
	row.add_child(label)
	_slider.name = "Volume"
	_slider.min_value = 0
	_slider.max_value = 100
	_slider.step = 1
	_slider.focus_mode = Control.FOCUS_NONE
	_slider.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_slider.size_flags_vertical = Control.SIZE_SHRINK_CENTER
	_slider.value_changed.connect(func(v: float) -> void:
		if settings != null:
			settings.set_volume(v / 100.0))
	row.add_child(_slider)
	_percent.name = "Percent"
	_percent.custom_minimum_size.x = 44
	_percent.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	row.add_child(_percent)
	_mute.name = "Mute"
	_mute.text = "Mute all sound"
	_mute.focus_mode = Control.FOCUS_NONE
	_mute.toggled.connect(func(on: bool) -> void:
		if settings != null:
			settings.set_muted(on))
	box.add_child(_mute)
	visible = false
	_draw()


## Shows and changes these settings.
func bind(s: SoundSettings) -> void:
	settings = s
	s.changed.connect(_draw)
	_draw()


func volume_slider() -> HSlider:
	return _slider


func mute_box() -> CheckBox:
	return _mute


func percent_label() -> Label:
	return _percent


func close_button() -> Button:
	return _close


func _draw() -> void:
	if settings == null:
		return
	_slider.set_value_no_signal(roundf(settings.volume * 100.0))
	_mute.set_pressed_no_signal(settings.muted)
	_percent.text = "%d%%" % roundi(settings.volume * 100.0)
