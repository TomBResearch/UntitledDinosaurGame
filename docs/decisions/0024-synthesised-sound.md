# 0024: Sound synthesised from text recipes by a Python script, committed as WAV

**Status:** Proposed (2026-12-06)

## Context

M7 needs sound effects and an ambient loop ([milestones.md](../roadmap/milestones.md)). The owner chose to make every sound ourselves from recipes in the repo, with no downloaded or licensed audio and no music yet ([open-questions.md](../open-questions.md), 2026-12-06). The sounds must be rebuildable by anyone with the repo, the fast check must catch a sound that has drifted from its recipe, and the web build must stay small and play sound on the single-threaded export ([ADR 0013](0013-region-streaming-web-threads.md)).

## Decision

- **One JSON recipe per sound** in `assets-src/audio/<id>.json`: layers of simple waves or noise, each with an envelope, an optional filter (with a glide or a slow wobble), tremolo, vibrato, and repeats at set times (`hits`) or seeded random ones (`scatter`). The format is in [content-pipeline.md](../architecture/content-pipeline.md#sound).
- **`tools/synth-audio.py`**, Python 3 standard library only, renders every recipe to `client/assets/audio/<id>.wav`: mono, 16-bit PCM, 22,050 Hz (16,000 for the ambient loop), peak-normalised to the recipe's `peak_db`. Random numbers come from `random.Random` seeded from the sound id and layer, so the bytes are the same on every machine. A loop gets a WAV `smpl` chunk, which Godot's importer reads as a forward loop.
- **The WAVs are committed** and **`tools/check.sh` rebuilds them in memory and compares bytes** (`synth-audio.py --check`, in the Go lane with the other staleness checks). It takes about 0.3 s.
- **Godot imports them compressed (QOA)**, its default for WAV: the 552 KB of WAVs become about 113 KB in the web download.
- **The client plays them with plain Godot players**: `AudioStreamPlayer3D` for sounds in the world, `AudioStreamPlayer` for flat ones. On the single-threaded web build Godot plays them as Web Audio samples; the client registers every sound at start so the first play of each isn't late.

## Consequences

- A sound change is a recipe edit plus `tools/synth-audio.py`; the diff shows both. Nothing needs installing.
- WAV binaries live in git. At about 0.5 MB in all that's fine; if sound grows a lot, they could be generated at build time instead and left out of git.
- Synthesised sounds are simple. A recipe can't do sampled textures (real water, voices). That's the owner's choice for now; recorded or licensed sound would need a licence record and a new decision.
- Python is the only new tool in the fast check; it's on macOS and every CI runner already.

## Rejected

- **Ogg Vorbis output:** smaller in git, but encoding it needs a library or tool from outside the repo. Godot's QOA import gets the web download small anyway.
- **Synthesising at run time in the client** (`AudioStreamGenerator`): costs CPU on the main thread of the single-threaded web build, and Godot's web sample playback doesn't support it.
- **A Go synthesiser:** would work too, but Go fuses multiply-adds on arm64 and not on amd64, so the bytes could differ between the Mac and CI. Python never fuses them. Its `sin` and `exp` come from the system maths library, which may differ in the last bit between macOS and Linux: far too small to change a 16-bit sample in practice, and CI rebuilds the Mac's files on Linux on every push, so a difference would show at once.
- **Writing the files only at export time:** the deploy and the Godot import would both need the script run first, and a broken recipe would only show at deploy.
