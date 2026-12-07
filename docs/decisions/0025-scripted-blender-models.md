# 0025: Models built by Python scripts in headless Blender, committed as .glb and checked for staleness

**Status:** Proposed (2026-12-07)

## Context

M7 replaces the placeholder shapes with real models, starting with the caveman ([milestones.md](../roadmap/milestones.md)). The owner chose that we make every model ourselves in Blender, with no downloaded packs ([open-questions.md](../open-questions.md), 2026-12-06). Several agent sessions make art at once in wave 2, but there's one live Blender for the Blender MCP. Models must be rebuildable by anyone with the repo, reviewable in a diff, and kept in step with `data/` (rule 3: the appearance options and colours are data). CI has no Blender, and the web download must stay small.

## Decision

- **Each model is a Python script**, `assets-src/models/<id>.py`, run by headless Blender 5.3 from a factory-fresh start (`Blender --factory-startup -b --python`). It builds the meshes, skeleton and animations from code and exports `client/assets/models/<id>.glb`. Shared helpers (mesh building, flat-shaded faces on palette squares, skinning, keyframing and the export settings) are in `assets-src/models/lib/udg_blender.py`. The Blender MCP is only for looking at the work.
- **One shared palette texture**, drawn from `assets-src/models/palette.json` by `tools/build-models.py` with the Python standard library. Every face is one square's colour. The last row is tinted at run time from `data/appearance.json`, so skin and hair colours stay data ([art.md](../design/art.md#colour)).
- **`tools/build-models.py` rebuilds everything**, and the output is deterministic: the same script gives the same bytes. Each `.glb` records a SHA-256 of the files it was built from (the script, the helpers, the palette and any `data/` file it reads) in its scene extras.
- **The `.glb` files are committed**, and `tools/check.sh` runs `build-models.py --check` in the Go lane. It always checks the recorded hashes, which needs no Blender, so CI catches a script changed without a rebuild. Where Blender 5.3 is installed (the owner's Mac) it also rebuilds every model into a scratch folder and compares bytes. That takes about 2.5 s for the caveman. In CI it says it only checked the hashes.
- **Every option of a character is a separate skinned mesh in one `.glb`**, under one skeleton. The client merges the parts showing into one mesh per set of parts, shared by every character with that set, so each character is one draw call and one shadow draw ([client.md](../architecture/client.md#the-caveman)).
- **Git LFS is for `.blend` files only.** The concept art (27 MB), the models, the palette and the sounds are plain git.

## Consequences

- A model change is a script edit plus `tools/build-models.py`; the diff shows the script. Agents in parallel sessions can each build their own models without the live Blender.
- Modelling in code suits low-poly, flat-shaded shapes made from tubes, ellipsoids, spikes and strips. Organic detail is harder than in hand modelling. If a model ever needs hand work, its `.blend` goes in `assets-src/models/` with LFS, and a script still exports it, so the check works the same.
- A change to a `data/` file a model reads (the caveman reads `appearance.json` for body widths) makes the model stale until it's rebuilt, even when only a colour changed. The check says which.
- The exact bytes depend on Blender 5.3's exporter, so the version is pinned. A Blender upgrade is a rebuild of every model in one change.
- The `.glb` files are in git history. The caveman is about 1.1 MB. Godot imports it to about 240 KB, which is what the web download carries.
- Merged meshes have no automatic LODs. A full caveman is under 3k triangles, so 100 on screen is under 300k, inside the 400k budget. The performance pass can add simpler distant models if it needs to.

## Rejected

- **Hand-modelled `.blend` files as the source:** need the live Blender (one at a time), show as opaque binary diffs, need LFS in CI, and can't read `data/`.
- **Godot-only models** (CSG or meshes built in GDScript at run time): no skinning or animation tools, and the client would carry the building code.
- **Separate meshes per option, drawn as they are:** simple, but 4–8 draw calls and as many shadow draws per character. 100 characters would go over the 400 draw-call budget.
- **A texture atlas per model, or vertex colours:** the shared palette gives every model the same colours, one texture for the whole game, and no painted detail to keep consistent.
- **Building the `.glb` files at export time and not committing them:** the deploy and CI would need Blender.
