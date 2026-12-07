class_name SoundMap
extends RefCounted
## Which sound plays for what (docs/architecture/client.md#sound). Every sound is built from its
## recipe in assets-src/audio/ by tools/synth-audio.py into res://assets/audio/<id>.wav. Sounds only
## follow what the server sent (a hit, a death, a level, a meal) or what the client already draws
## (a footstep as a walker's bob lands, a strike at the bottom of the gathering swing): they decide
## nothing.

const STEP := "step"
const HIT := "hit"
const MISS := "miss"
const DEATH := "death"
const CHOP := "chop"
const MINE := "mine"
const DIG := "dig"
const SPLASH := "splash"
const PICK := "pick"
const EAT := "eat"
const LEVEL_UP := "level_up"
const CLICK := "click"
const AMBIENT_VALLEY := "ambient_valley"
## Every sound the client plays. A test checks each has a file and every file is here.
const ALL: Array[String] = [STEP, HIT, MISS, DEATH, CHOP, MINE, DIG, SPLASH, PICK, EAT, LEVEL_UP,
		CLICK, AMBIENT_VALLEY]
const PATH := "res://assets/audio/%s.wav"

## The gathering strike's sound for each skill with nodes (data/nodes/<skill>.json).
const GATHER: Dictionary[String, String] = {
	"lumberjacking": CHOP,
	"excavating": MINE,
	"digging": DIG,
	"angling": SPLASH,
	"herbology": PICK,
}
## Skills whose sound plays only on every so many swings (a splash on every lean would be a lot).
const GATHER_EVERY: Dictionary[String, int] = {"angling": 3}

static var _streams: Dictionary[String, AudioStream] = {}


## A hit message's sound: a hit, or a miss (amount 0: a miss, or a hit that did nothing).
static func for_hit(amount: int) -> String:
	return HIT if amount > 0 else MISS


## The sound for a gathering swing's strike (swing counts from 0 for each gather_started), or ""
## for none: an unknown skill, a swing that's skipped, or making something (skill "").
static func for_gather(skill: String, swing: int) -> String:
	var id: String = GATHER.get(skill, "")
	if id == "":
		return ""
	var every: int = GATHER_EVERY.get(skill, 1)
	return id if swing % every == 0 else ""


## The ambient loop for a region. Every region is the valley for now.
static func ambient_for(_region_id: String) -> String:
	return AMBIENT_VALLEY


## The sound's stream, loaded once; null for an unknown id.
static func stream(id: String) -> AudioStream:
	if id in _streams:
		return _streams[id]
	var path := PATH % id
	var s: AudioStream = null
	if id in ALL and ResourceLoader.exists(path):
		s = load(path) as AudioStream
	_streams[id] = s
	return s
