#!/usr/bin/env python3
"""Builds every game sound from its text recipe (docs/architecture/content-pipeline.md#sound).

Each recipe is a JSON file in assets-src/audio/<id>.json. This script synthesises it with
nothing but the Python 3 standard library and writes client/assets/audio/<id>.wav: mono, 16-bit
PCM. The output is deterministic: the same recipes always give the same bytes, on any machine, so
the fast check can rebuild them and compare (--check).

    tools/synth-audio.py            # rebuild every sound
    tools/synth-audio.py --check    # fail if a committed sound differs from its recipe
    tools/synth-audio.py step hit   # rebuild only these
"""

import argparse
import json
import math
import random
import struct
import sys
import zlib
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
RECIPES = REPO / "assets-src" / "audio"
OUT = REPO / "client" / "assets" / "audio"

DEFAULT_RATE = 22050
WAVES = ("sine", "triangle", "square", "saw", "noise")
NOISES = ("white", "pink", "brown")
FILTERS = ("lowpass", "highpass", "bandpass")
# Filter coefficients are recomputed this often (samples) while the cutoff glides.
FILTER_STEP = 32
SOUND_KEYS = {"about", "rate", "length_s", "peak_db", "loop", "crossfade_s", "layers"}
LAYER_KEYS = {
    "about", "wave", "noise", "hz", "to_hz", "start_s", "length_s", "gain_db", "env", "filter",
    "tremolo", "vibrato", "hits", "scatter", "seed",
}


class RecipeError(Exception):
    pass


# ---------------------------------------------------------------------------------------------
# Reading recipes


def _num(d, key, default=None, lo=None, hi=None, where=""):
    v = d.get(key, default)
    if v is None:
        raise RecipeError(f"{where}: '{key}' is required")
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        raise RecipeError(f"{where}: '{key}' must be a number")
    if lo is not None and v < lo:
        raise RecipeError(f"{where}: '{key}' must be at least {lo}")
    if hi is not None and v > hi:
        raise RecipeError(f"{where}: '{key}' must be at most {hi}")
    return float(v)


def _check_keys(d, allowed, where):
    if not isinstance(d, dict):
        raise RecipeError(f"{where}: must be an object")
    extra = sorted(set(d) - allowed)
    if extra:
        raise RecipeError(f"{where}: unknown field(s) {', '.join(extra)}")


def load_recipe(path):
    try:
        recipe = json.loads(path.read_text())
    except json.JSONDecodeError as e:
        raise RecipeError(f"{path.name}: not valid JSON: {e}") from e
    where = path.name
    _check_keys(recipe, SOUND_KEYS, where)
    if not isinstance(recipe.get("about"), str) or not recipe["about"]:
        raise RecipeError(f"{where}: 'about' (what the sound is) is required")
    layers = recipe.get("layers")
    if not isinstance(layers, list) or not layers:
        raise RecipeError(f"{where}: 'layers' must be a non-empty list")
    for i, layer in enumerate(layers):
        lw = f"{where} layer {i}"
        _check_keys(layer, LAYER_KEYS, lw)
        if layer.get("wave") not in WAVES:
            raise RecipeError(f"{lw}: 'wave' must be one of {', '.join(WAVES)}")
        if layer["wave"] == "noise" and layer.get("noise", "white") not in NOISES:
            raise RecipeError(f"{lw}: 'noise' must be one of {', '.join(NOISES)}")
        if layer["wave"] != "noise" and "hz" not in layer:
            raise RecipeError(f"{lw}: a {layer['wave']} layer needs 'hz'")
        f = layer.get("filter")
        if f is not None:
            _check_keys(f, {"type", "hz", "to_hz", "q", "lfo_hz", "lfo_depth"}, f"{lw} filter")
            if f.get("type") not in FILTERS:
                raise RecipeError(f"{lw} filter: 'type' must be one of {', '.join(FILTERS)}")
        if "env" in layer:
            _check_keys(layer["env"], {"attack_s", "hold_s", "decay_s"}, f"{lw} env")
        for key in ("tremolo", "vibrato"):
            if key in layer:
                _check_keys(layer[key], {"hz", "depth"}, f"{lw} {key}")
        if "hits" in layer and "scatter" in layer:
            raise RecipeError(f"{lw}: use 'hits' or 'scatter', not both")
        if "hits" in layer:
            if not isinstance(layer["hits"], list) or not layer["hits"]:
                raise RecipeError(f"{lw}: 'hits' must be a non-empty list")
            for j, h in enumerate(layer["hits"]):
                _check_keys(h, {"at_s", "hz", "gain_db"}, f"{lw} hit {j}")
        if "scatter" in layer:
            _check_keys(layer["scatter"], {"count", "from_s", "to_s", "hz_jitter", "gain_jitter_db"},
                        f"{lw} scatter")
    return recipe


# ---------------------------------------------------------------------------------------------
# Synthesis


def db(x):
    return 10.0 ** (x / 20.0)


def envelope(n, rate, env):
    """Per-sample levels: a linear attack, a hold at full level, then an exponential decay to
    -60 dB over decay_s. With no env the layer is at full level throughout."""
    if not env:
        return [1.0] * n
    a = max(1, int(env.get("attack_s", 0.002) * rate))
    h = int(env.get("hold_s", 0.0) * rate)
    d = env.get("decay_s")
    out = [0.0] * n
    for i in range(n):
        if i < a:
            out[i] = i / a
        elif i < a + h or d is None:
            out[i] = 1.0
        else:
            t = (i - a - h) / rate
            out[i] = math.exp(-6.907755 * t / d)  # ln(1000): -60 dB at decay_s
    return out


def event_length(layer, rate, sound_len):
    if "length_s" in layer:
        return int(layer["length_s"] * rate)
    env = layer.get("env")
    if env and "decay_s" in env:
        return int((env.get("attack_s", 0.002) + env.get("hold_s", 0.0) + env["decay_s"]) * rate)
    return sound_len


class Biquad:
    """An RBJ cookbook biquad (lowpass, highpass or bandpass with constant peak gain)."""

    def __init__(self, kind, rate):
        self.kind = kind
        self.rate = rate
        self.x1 = self.x2 = self.y1 = self.y2 = 0.0

    def set(self, hz, q):
        hz = min(max(hz, 10.0), self.rate * 0.45)
        w = 2.0 * math.pi * hz / self.rate
        cw, sw = math.cos(w), math.sin(w)
        alpha = sw / (2.0 * q)
        if self.kind == "lowpass":
            b0, b1, b2 = (1 - cw) / 2, 1 - cw, (1 - cw) / 2
        elif self.kind == "highpass":
            b0, b1, b2 = (1 + cw) / 2, -(1 + cw), (1 + cw) / 2
        else:
            b0, b1, b2 = alpha, 0.0, -alpha
        a0 = 1 + alpha
        self.b0, self.b1, self.b2 = b0 / a0, b1 / a0, b2 / a0
        self.a1, self.a2 = -2 * cw / a0, (1 - alpha) / a0

    def run(self, x):
        y = self.b0 * x + self.b1 * self.x1 + self.b2 * self.x2 - self.a1 * self.y1 - self.a2 * self.y2
        self.x2, self.x1 = self.x1, x
        self.y2, self.y1 = self.y1, y
        return y


def glide(start, end, frac):
    """An exponential glide from start to end (frequencies sound even that way)."""
    if end is None or end == start:
        return start
    return start * (end / start) ** frac


def render_event(layer, rate, n, rng, hz_scale=1.0):
    """One sounding of a layer: n samples of its wave, filtered, with its envelope."""
    wave = layer["wave"]
    hz0 = layer.get("hz", 0.0) * hz_scale
    hz1 = layer["to_hz"] * hz_scale if "to_hz" in layer else None
    vib = layer.get("vibrato")
    trem = layer.get("tremolo")
    env = envelope(n, rate, layer.get("env"))
    out = [0.0] * n
    phase = 0.0
    # Noise state (pink: Paul Kellet's economy filter; brown: leaky integrated white).
    p0 = p1 = p2 = 0.0
    brown = 0.0
    for i in range(n):
        frac = i / n
        if wave == "noise":
            white = rng.random() * 2.0 - 1.0
            kind = layer.get("noise", "white")
            if kind == "white":
                s = white
            elif kind == "pink":
                p0 = 0.99765 * p0 + white * 0.0990460
                p1 = 0.96300 * p1 + white * 0.2965164
                p2 = 0.57000 * p2 + white * 1.0526913
                s = (p0 + p1 + p2 + white * 0.1848) * 0.25
            else:
                brown = (brown + white * 0.02) * 0.998
                s = brown * 3.5
        else:
            hz = glide(hz0, hz1, frac)
            if vib:
                hz *= 1.0 + vib["depth"] * math.sin(2.0 * math.pi * vib["hz"] * i / rate)
            phase += hz / rate
            phase -= math.floor(phase)
            if wave == "sine":
                s = math.sin(2.0 * math.pi * phase)
            elif wave == "triangle":
                s = 4.0 * abs(phase - 0.5) - 1.0
            elif wave == "square":
                s = 1.0 if phase < 0.5 else -1.0
            else:
                s = 2.0 * phase - 1.0
        if trem:
            s *= 1.0 - trem["depth"] * (0.5 - 0.5 * math.cos(2.0 * math.pi * trem["hz"] * i / rate))
        out[i] = s * env[i]
    f = layer.get("filter")
    if f:
        bq = Biquad(f["type"], rate)
        q = f.get("q", 0.707)
        fhz0, fhz1 = f["hz"] * hz_scale, (f["to_hz"] * hz_scale if "to_hz" in f else None)
        lfo_hz, lfo_depth = f.get("lfo_hz", 0.0), f.get("lfo_depth", 0.0)
        for i in range(n):
            if i % FILTER_STEP == 0:
                hz = glide(fhz0, fhz1, i / n)
                if lfo_hz:
                    hz *= 1.0 + lfo_depth * math.sin(2.0 * math.pi * lfo_hz * i / rate)
                bq.set(hz, q)
            out[i] = bq.run(out[i])
    return out


def render(sound_id, recipe):
    rate = int(recipe.get("rate", DEFAULT_RATE))
    length = int(_num(recipe, "length_s", lo=0.01, hi=20.0, where=sound_id) * rate)
    loop = bool(recipe.get("loop", False))
    crossfade = int(recipe.get("crossfade_s", 0.5) * rate) if loop else 0
    total = length + crossfade
    mix = [0.0] * total
    for li, layer in enumerate(recipe["layers"]):
        seed = zlib.crc32(f"{sound_id}/{li}/{layer.get('seed', 0)}".encode())
        rng = random.Random(seed)
        gain = db(layer.get("gain_db", 0.0))
        start = int(layer.get("start_s", 0.0) * rate)
        n = min(event_length(layer, rate, total - start), total - start)
        # Each event: (start sample, hz scale, gain).
        if "hits" in layer:
            events = [(int(h["at_s"] * rate),
                       h["hz"] / layer["hz"] if "hz" in h and layer.get("hz") else 1.0,
                       db(h.get("gain_db", 0.0))) for h in layer["hits"]]
        elif "scatter" in layer:
            sc = layer["scatter"]
            lo = int(sc.get("from_s", 0.0) * rate)
            hi = int(sc.get("to_s", (total - n) / rate) * rate)
            events = []
            for _ in range(int(sc["count"])):
                at = lo + int(rng.random() * max(hi - lo, 1))
                jit = sc.get("hz_jitter", 0.0)
                hz_scale = 1.0 + jit * (rng.random() * 2.0 - 1.0)
                g = db(-sc.get("gain_jitter_db", 0.0) * rng.random())
                events.append((at, hz_scale, g))
        else:
            events = [(start, 1.0, 1.0)]
        for at, hz_scale, g in events:
            m = min(n, total - at)
            if m <= 0:
                continue
            ev = render_event(layer, rate, m, rng, hz_scale)
            k = gain * g
            for i in range(m):
                mix[at + i] += ev[i] * k
    if loop:
        # Fold the tail past the loop's end back over its start (equal power), so the end flows
        # into the start with no click.
        for i in range(crossfade):
            a = i / crossfade
            mix[i] = mix[i] * math.sqrt(a) + mix[length + i] * math.sqrt(1.0 - a)
        mix = mix[:length]
    else:
        # A short fade at the very end so nothing clicks when it's cut.
        fade = min(int(0.005 * rate), length)
        for i in range(fade):
            mix[length - 1 - i] *= i / fade
    peak = max((abs(x) for x in mix), default=0.0)
    if peak <= 0.0:
        raise RecipeError(f"{sound_id}: renders as silence")
    k = db(recipe.get("peak_db", -1.0)) / peak
    pcm = [max(-32767, min(32767, int(round(x * k * 32767.0)))) for x in mix]
    return rate, pcm, loop


def wav_bytes(rate, pcm, loop):
    """A mono 16-bit PCM WAV. A loop gets a 'smpl' chunk over the whole sound, which Godot's
    importer reads as a forward loop."""
    data = struct.pack(f"<{len(pcm)}h", *pcm)
    fmt = struct.pack("<HHIIHH", 1, 1, rate, rate * 2, 2, 16)
    chunks = b"fmt " + struct.pack("<I", len(fmt)) + fmt
    if loop:
        smpl = struct.pack("<9I", 0, 0, int(1e9 / rate), 60, 0, 0, 0, 1, 0)
        smpl += struct.pack("<6I", 0, 0, 0, len(pcm) - 1, 0, 0)
        chunks += b"smpl" + struct.pack("<I", len(smpl)) + smpl
    chunks += b"data" + struct.pack("<I", len(data)) + data
    return b"RIFF" + struct.pack("<I", 4 + len(chunks)) + b"WAVE" + chunks


def build(sound_id):
    recipe = load_recipe(RECIPES / f"{sound_id}.json")
    return wav_bytes(*render(sound_id, recipe))


# ---------------------------------------------------------------------------------------------


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true", help="compare with the committed sounds; write nothing")
    ap.add_argument("ids", nargs="*", help="sound ids to build (default: every recipe)")
    args = ap.parse_args()
    ids = args.ids or sorted(p.stem for p in RECIPES.glob("*.json"))
    problems = []
    for sound_id in ids:
        try:
            data = build(sound_id)
        except (RecipeError, OSError) as e:
            problems.append(str(e))
            continue
        out = OUT / f"{sound_id}.wav"
        if args.check:
            if not out.exists():
                problems.append(f"{sound_id}: no client/assets/audio/{sound_id}.wav")
            elif out.read_bytes() != data:
                problems.append(f"{sound_id}: client/assets/audio/{sound_id}.wav doesn't match its recipe")
        else:
            OUT.mkdir(parents=True, exist_ok=True)
            out.write_bytes(data)
            print(f"{sound_id}: {len(data) // 1024} KB")
    if args.check and not args.ids:
        for wav in sorted(OUT.glob("*.wav")):
            if not (RECIPES / f"{wav.stem}.json").exists():
                problems.append(f"{wav.stem}: client/assets/audio/{wav.name} has no recipe")
    if problems:
        print("\n".join(problems), file=sys.stderr)
        if args.check:
            print("Stale sounds. Run: tools/synth-audio.py, then commit the recipes and "
                  "client/assets/audio/ together.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
