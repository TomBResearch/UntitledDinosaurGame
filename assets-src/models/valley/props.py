"""Helpers for the valley's static models: trees, rocks, gathering spots, stations, landmarks and
scenery (docs/design/art.md, docs/architecture/content-pipeline.md#models).

They sit beside lib/ rather than in it: every model's source hash covers lib/, so a change here
would otherwise make the caveman and the creatures stale. Each valley script lists this file in
its inputs (INPUTS) instead.

A static model is a MeshBuilder (lib/udg_blender.py) with no skin weights, made into an object
with no armature. Its origin is on the ground under its middle; Blender's Z is up and +Y its front
(Godot's -Z). Every face takes one palette colour. Shapes that look hand-made (rocks, canopies)
are jittered by a seeded random.Random, so a rebuild gives the same bytes.
"""

import math
import random
from pathlib import Path

import bpy
import udg_blender as udg
from mathutils import Vector
from udg_blender import MeshBuilder, Section

V = Vector
NO_WEIGHTS: dict = {}
PROPS = Path(__file__).resolve()
INPUT = str(PROPS.relative_to(udg.REPO))


# --- Building ---------------------------------------------------------------------------------

def build_static(mb: MeshBuilder, material, counts: dict | None = None):
    """A flat-shaded mesh object from mb, with no armature, named mb.name."""
    mesh = bpy.data.meshes.new(mb.name)
    mesh.from_pydata([tuple(v) for v in mb.verts], [], [list(f) for f, _ in mb.faces])
    mesh.validate(clean_customdata=False)
    uv = mesh.uv_layers.new(name="UVMap")
    for poly, (_, cell) in zip(mesh.polygons, mb.faces):
        u = mb.palette.uv(cell)
        poly.use_smooth = False
        for li in poly.loop_indices:
            uv.data[li].uv = u
    mesh.materials.append(material)
    obj = bpy.data.objects.new(mb.name, mesh)
    bpy.context.scene.collection.objects.link(obj)
    if counts is not None:
        counts[mb.name] = mb.triangles()
    return obj


def report(counts: dict) -> None:
    for name in sorted(counts):
        print(f"udg: {name}: {counts[name]} triangles")


def by_height(lit: str, shade: str, centre, cut: float = 0.0):
    """A cell function for ellipsoid/blob: faces whose centre is above centre.z + cut take lit,
    the rest shade (a canopy's light top and dark underside)."""
    cz = Vector(centre).z + cut

    def cell(p):
        return lit if p.z >= cz else shade
    return cell


def speckle(cells: list[str], seed: int):
    """A cell function that picks among cells at random (seeded): speckled stone."""
    rnd = random.Random(seed)

    def cell(_p):
        return cells[rnd.randrange(len(cells))]
    return cell


# --- Shapes -----------------------------------------------------------------------------------

def blob(mb: MeshBuilder, c, r, cell, seed: int, segs: int = 7, rings: int = 4,
         jitter: float = 0.14, bottom: float = -1.0, top: float = 1.0) -> None:
    """A lumpy low-poly ellipsoid: rocks, canopies, bushes. Each vertex is pushed in or out by up
    to `jitter` of its radius (seeded)."""
    c = Vector(c)
    rnd = random.Random(seed)

    def deform(p):
        d = p - c
        s = 1.0 + rnd.uniform(-jitter, jitter)
        return c + Vector((d.x * s, d.y * s, d.z * (1.0 + rnd.uniform(-jitter, jitter) * 0.6)))

    udg.ellipsoid(mb, c, r, segs, rings, NO_WEIGHTS, cell, deform=deform, top=top, bottom=bottom,
                  phase=rnd.uniform(0.0, math.pi))


def column(mb: MeshBuilder, c, radius: float, height: float, sides: int, side_cell, top_cell,
           taper: float = 1.0, phase: float = 0.0, bottom_cap: bool = False, lean=(0.0, 0.0),
           top_radius: float | None = None) -> list[list[int]]:
    """An upright prism from c up height: trunks, stumps, posts, basalt columns. taper scales the
    top's radius (or give top_radius); lean shifts the top (x, y) in metres."""
    c = Vector(c)
    tr = top_radius if top_radius is not None else radius * taper
    top = c + Vector((lean[0], lean[1], height))
    sections = [Section(c, radius, radius, NO_WEIGHTS), Section(top, tr, tr, NO_WEIGHTS)]
    cells = side_cell if callable(side_cell) else (lambda i, k: side_cell)
    rings = udg.tube(mb, sections, sides, cells, cap_start=bottom_cap, cap_end=False,
                     ref=(1.0, 0.0, 0.0), phase=phase)
    if top_cell:
        mb.face_out(list(rings[-1]), top_cell, Vector((0.0, 0.0, 1.0)))
    return rings


def limb(mb: MeshBuilder, points, radii, sides: int, cell, cap_end: bool = True) -> None:
    """A bent tube through points (trunks that twist, branches, bones, stems)."""
    sections = [Section(p, r, r, NO_WEIGHTS) for p, r in zip(points, radii)]
    udg.tube(mb, sections, sides, cell, cap_start=False, cap_end=cap_end, ref=(0.0, 1.0, 0.3))


def cone(mb: MeshBuilder, c, radius: float, height: float, sides: int, cell, base_cell=None,
         phase: float = 0.0, droop: float = 0.0, rnd: random.Random | None = None) -> None:
    """A cone from a ring at c up to a point: pine tiers, flames, shards. droop lowers the rim's
    outer edge into a skirt; base_cell closes its underside."""
    c = Vector(c)
    ring = []
    for k in range(sides):
        t = phase + 2.0 * math.pi * k / sides
        rr = radius * (1.0 + (rnd.uniform(-0.12, 0.12) if rnd else 0.0))
        ring.append(mb.vert(c + Vector((rr * math.cos(t), rr * math.sin(t), -droop)), NO_WEIGHTS))
    tip = mb.vert(c + Vector((0.0, 0.0, height)), NO_WEIGHTS)
    cells = cell if callable(cell) else (lambda k: cell)
    for k in range(sides):
        mb.face([ring[k], ring[(k + 1) % sides], tip], cells(k), c)
    if base_cell:
        mb.face_out(ring, base_cell, Vector((0.0, 0.0, -1.0)))


def disc(mb: MeshBuilder, c, radius: float, sides: int, cell, rnd: random.Random | None = None,
         wobble: float = 0.0, ry: float | None = None, rim_drop: float = 0.0, rim_cell=None) -> list[int]:
    """A flat, upward-facing polygon at c (puddles, pools, ground patches). wobble roughens its
    edge; rim_drop adds a sloping skirt down to the ground so it doesn't float."""
    c = Vector(c)
    ry = radius if ry is None else ry
    ring = []
    pts = []
    for k in range(sides):
        t = 2.0 * math.pi * k / sides
        f = 1.0 + (rnd.uniform(-wobble, wobble) if rnd else 0.0)
        p = c + Vector((radius * f * math.cos(t), ry * f * math.sin(t), 0.0))
        pts.append(p)
        ring.append(mb.vert(p, NO_WEIGHTS))
    mb.face_out(ring, cell, Vector((0.0, 0.0, 1.0)))
    if rim_drop > 0.0:
        low = [mb.vert(p + (p - c).normalized() * rim_drop * 1.5 - Vector((0.0, 0.0, rim_drop)), NO_WEIGHTS)
               for p in pts]
        for k in range(sides):
            k2 = (k + 1) % sides
            mid = (pts[k] + pts[k2]) / 2.0
            mb.face_out([ring[k], ring[k2], low[k2], low[k]], rim_cell or cell, mid - c + Vector((0, 0, 0.5)))
    return ring


def mound(mb: MeshBuilder, c, radius: float, height: float, sides: int, cell, rnd: random.Random,
          wobble: float = 0.12, top_cell=None, top_frac: float = 0.55, hollow: float = 0.0,
          hollow_cell=None) -> None:
    """A low earth mound: a skirt from the ground up to a flat top (top_frac of the radius) at
    height. With hollow, the top dips into a dark pit of that depth (a dug-out dig site)."""
    c = Vector(c)
    base, top = [], []
    for k in range(sides):
        t = 2.0 * math.pi * k / sides
        f = 1.0 + rnd.uniform(-wobble, wobble)
        d = Vector((math.cos(t), math.sin(t), 0.0))
        base.append(mb.vert(c + d * radius * f - Vector((0.0, 0.0, 0.05)), NO_WEIGHTS))
        top.append(mb.vert(c + d * radius * f * top_frac + Vector((0.0, 0.0, height * (1.0 + rnd.uniform(-0.2, 0.2)))),
                           NO_WEIGHTS))
    for k in range(sides):
        k2 = (k + 1) % sides
        mb.face([base[k], base[k2], top[k2], top[k]], cell, c)
    if hollow > 0.0:
        inner = [mb.vert(c + (mb.verts[top[k]] - c) * 0.55 + Vector((0.0, 0.0, 0.0)), NO_WEIGHTS) for k in range(sides)]
        for k in range(sides):
            k2 = (k + 1) % sides
            mb.face_out([top[k], top[k2], inner[k2], inner[k]], top_cell or cell, Vector((0.0, 0.0, 1.0)))
        pit = mb.vert(c + Vector((0.0, 0.0, height - hollow)), NO_WEIGHTS)
        for k in range(sides):
            mb.face([inner[k], inner[(k + 1) % sides], pit], hollow_cell or cell, c + Vector((0.0, 0.0, height + 2.0)))
    else:
        mb.face_out(top, top_cell or cell, Vector((0.0, 0.0, 1.0)))


def frond(mb: MeshBuilder, base, yaw: float, length: float, width: float, rise: float, droop: float,
          cell: str, under: str, segs: int = 4, tilt: float = 0.0) -> None:
    """A long leaf (a fern or palm frond): a strip arching out from base along yaw (radians),
    rising then drooping, widest a third of the way, with its two sides angled up into a shallow V.
    Both faces are drawn (cell on top, under below), so it reads from any side."""
    base = Vector(base)
    d = Vector((math.cos(yaw), math.sin(yaw), 0.0))
    side = Vector((-d.y, d.x, 0.0))
    mid_l, left, right = [], [], []
    for i in range(segs + 1):
        t = i / segs
        along = d * length * t
        z = rise * math.sin(t * math.pi * 0.6) - droop * t * t + tilt * t
        w = width * math.sin(math.pi * min(1.0, t * 1.4 + 0.12)) * (1.0 - 0.75 * t)
        centre = base + along + Vector((0.0, 0.0, z))
        mid_l.append(mb.vert(centre, NO_WEIGHTS))
        left.append(mb.vert(centre + side * w + Vector((0.0, 0.0, w * 0.35)), NO_WEIGHTS))
        right.append(mb.vert(centre - side * w + Vector((0.0, 0.0, w * 0.35)), NO_WEIGHTS))
    up = Vector((0.0, 0.0, 1.0))
    for i in range(segs):
        for a, b in ((left, mid_l), (mid_l, right)):
            quad = [a[i], a[i + 1], b[i + 1], b[i]]
            mb.face_out(quad, cell, up)
            mb.face_out(list(reversed(quad)), under, -up)


def double_sided(mb: MeshBuilder, idx: list[int], cell: str, back: str, up) -> None:
    """A thin face drawn both ways (petals, hides, leaves)."""
    mb.face_out(list(idx), cell, Vector(up))
    mb.face_out(list(reversed(idx)), back, -Vector(up))


def shard(mb: MeshBuilder, c, r: float, height: float, sides: int, lean, cells, rnd: random.Random) -> None:
    """A sharp, leaning crystal or spike of rock: a jittered pyramid, cells(k) per side."""
    c = Vector(c)
    ring = []
    for k in range(sides):
        t = 2.0 * math.pi * k / sides + rnd.uniform(-0.25, 0.25)
        rr = r * rnd.uniform(0.7, 1.15)
        ring.append(mb.vert(c + Vector((rr * math.cos(t), rr * math.sin(t) * 0.75, 0.0)), NO_WEIGHTS))
    tip = mb.vert(c + Vector((lean[0], lean[1], height)), NO_WEIGHTS)
    inside = c + Vector((lean[0] * 0.3, lean[1] * 0.3, height * 0.3))
    for k in range(sides):
        mb.face([ring[k], ring[(k + 1) % sides], tip], cells(k), inside)


def pebbles(mb: MeshBuilder, c, count: int, spread: float, size: float, cell, rnd: random.Random,
            min_r: float = 0.0) -> None:
    """A few small stones or chips scattered around c (on the ground)."""
    c = Vector(c)
    for i in range(count):
        a = rnd.uniform(0.0, 2.0 * math.pi)
        d = rnd.uniform(min_r, spread)
        s = size * rnd.uniform(0.6, 1.3)
        p = c + Vector((math.cos(a) * d, math.sin(a) * d, s * 0.25))
        blob(mb, p, (s, s * 0.8, s * 0.55), cell, rnd.randrange(1 << 30), segs=5, rings=2, jitter=0.2)


def ring_of(mb: MeshBuilder, c, count: int, radius: float, size: float, cell, rnd: random.Random,
            height: float = 0.6, phase: float = 0.0) -> None:
    """Stones in a ring (a fire pit, a pool's edge)."""
    c = Vector(c)
    for i in range(count):
        a = phase + 2.0 * math.pi * i / count + rnd.uniform(-0.1, 0.1)
        s = size * rnd.uniform(0.85, 1.15)
        p = c + Vector((math.cos(a) * radius, math.sin(a) * radius, s * height * 0.45))
        blob(mb, p, (s, s * 0.9, s * height), cell, rnd.randrange(1 << 30), segs=6, rings=3, jitter=0.15)


def torus(mb: MeshBuilder, c, radius: float, thickness: float, segs: int, sides: int, cell,
          ry: float | None = None, z_scale: float = 1.0) -> None:
    """A flat ring lying on the ground (a rope coil, lashings, a ripple)."""
    c = Vector(c)
    ry = radius if ry is None else ry
    grid = []
    for i in range(segs):
        a = 2.0 * math.pi * i / segs
        centre = c + Vector((radius * math.cos(a), ry * math.sin(a), 0.0))
        out = Vector((math.cos(a), math.sin(a), 0.0))
        row = []
        for k in range(sides):
            b = 2.0 * math.pi * k / sides
            row.append(mb.vert(centre + out * thickness * math.cos(b) + Vector((0.0, 0.0, thickness * z_scale * math.sin(b))), NO_WEIGHTS))
        grid.append(row)
    for i in range(segs):
        i2 = (i + 1) % segs
        a = 2.0 * math.pi * (i + 0.5) / segs
        mid = c + Vector((radius * math.cos(a), ry * math.sin(a), 0.0))
        for k in range(sides):
            k2 = (k + 1) % sides
            mb.face([grid[i][k], grid[i2][k], grid[i2][k2], grid[i][k2]], cell, mid)


def hash3(p, seed: int) -> Vector:
    """A repeatable pseudo-random offset (each axis -1 to 1) for a position, so two faces that share
    a corner move it the same way and stay joined."""
    key = (round(p[0] * 100), round(p[1] * 100), round(p[2] * 100), seed)
    rnd = random.Random(_stable(key))
    return Vector((rnd.uniform(-1, 1), rnd.uniform(-1, 1), rnd.uniform(-1, 1)))


def _stable(key) -> int:
    h = 2166136261
    for v in key:
        for b in int(v).to_bytes(8, "little", signed=True):
            h = ((h ^ b) * 16777619) & 0xFFFFFFFF
    return h


def rock_box(mb: MeshBuilder, lo, hi, step: float, amp: float, seed: int, side_cells, top_cell,
             skip=(), top_amp: float | None = None, bottom: bool = False) -> None:
    """A craggy block filling the box lo..hi: each face is a grid about `step` apart, every corner
    pushed up to amp (seeded, the same for faces that share it), so it reads as rock rather than a
    box. side_cells(normal, centre) picks a side face's colour; top_cell the top's. skip names
    faces to leave out ("+x", "-x", "+y", "-y", "-z"). The top moves by top_amp (default amp/4) so
    it stays walkable where the box's top is."""
    lo, hi = Vector(lo), Vector(hi)
    tamp = amp * 0.25 if top_amp is None else top_amp

    def moved(p: Vector, top_face: bool) -> Vector:
        o = hash3(p, seed)
        on_top = abs(p.z - hi.z) < 1e-6
        on_bottom = abs(p.z - lo.z) < 1e-6
        z = o.z * (tamp if on_top else amp * 0.6)
        if on_bottom:
            z = 0.0
        return p + Vector((o.x * amp, o.y * amp, z))

    def grid_face(origin: Vector, ua: Vector, va: Vector, name: str, normal: Vector, is_top: bool):
        nu = max(1, round(ua.length / step))
        nv = max(1, round(va.length / step))
        ids = [[mb.vert(moved(origin + ua * (i / nu) + va * (j / nv), is_top), NO_WEIGHTS)
                for j in range(nv + 1)] for i in range(nu + 1)]
        for i in range(nu):
            for j in range(nv):
                quad = [ids[i][j], ids[i + 1][j], ids[i + 1][j + 1], ids[i][j + 1]]
                centre = origin + ua * ((i + 0.5) / nu) + va * ((j + 0.5) / nv)
                cell = top_cell if is_top else side_cells(normal, centre)
                # Two triangles, each its own facet, so the jitter reads as crags.
                mb.face_out([quad[0], quad[1], quad[2]], cell, normal)
                mb.face_out([quad[0], quad[2], quad[3]], cell, normal)

    sx, sy, sz = hi.x - lo.x, hi.y - lo.y, hi.z - lo.z
    X, Y, Z = Vector((sx, 0, 0)), Vector((0, sy, 0)), Vector((0, 0, sz))
    faces = {
        "-x": (lo, Y, Z, Vector((-1, 0, 0)), False),
        "+x": (lo + X, Y, Z, Vector((1, 0, 0)), False),
        "-y": (lo, X, Z, Vector((0, -1, 0)), False),
        "+y": (lo + Y, X, Z, Vector((0, 1, 0)), False),
        "+z": (lo + Z, X, Y, Vector((0, 0, 1)), True),
    }
    if bottom:
        faces["-z"] = (lo, X, Y, Vector((0, 0, -1)), False)
    for name, (o, u, v, n, is_top) in faces.items():
        if name in skip:
            continue
        grid_face(o, u, v, name, n, is_top)


# --- Previews ---------------------------------------------------------------------------------

def render_row(out_dir: Path, name: str, spacing: float, view_size: float, height: float = 1.0,
               yaw: float = 12.0, pitch: float = 25.0, size=(1200, 420), only=None,
               positions: dict | None = None) -> None:
    """Lays every mesh out in a row along X (in creation order), renders them from a three-quarter
    view into out_dir/name, then puts them back. For reviewing; nothing is committed."""
    out_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    objs = [o for o in scene.collection.objects if o.type == "MESH" and (only is None or o.name in only)]
    others = [o for o in scene.collection.objects if o.type == "MESH" and o not in objs]
    saved = {o.name: Vector(o.location) for o in objs}
    for o in others:
        o.hide_render = True
    for i, o in enumerate(objs):
        o.location = Vector(((i - (len(objs) - 1) / 2.0) * spacing, 0.0, 0.0))
        if positions and o.name in positions:
            o.location = Vector(positions[o.name])
    engines = [e.identifier for e in bpy.types.RenderSettings.bl_rna.properties["engine"].enum_items]
    for e in ("BLENDER_EEVEE", "BLENDER_EEVEE_NEXT", "BLENDER_WORKBENCH"):
        if e in engines:
            scene.render.engine = e
            break
    try:
        scene.view_settings.view_transform = "Standard"
    except TypeError:
        pass
    scene.render.resolution_x, scene.render.resolution_y = size
    world = bpy.data.worlds.new("preview")
    world.use_nodes = True
    bg = next(n for n in world.node_tree.nodes if n.type == "BACKGROUND")
    bg.inputs["Color"].default_value = (0.62, 0.66, 0.72, 1.0)
    bg.inputs["Strength"].default_value = 0.9
    scene.world = world
    sun = bpy.data.objects.new("preview_sun", bpy.data.lights.new("preview_sun", "SUN"))
    sun.data.energy = 3.5
    sun.rotation_euler = (math.radians(50), 0.0, math.radians(150))
    scene.collection.objects.link(sun)
    cam_data = bpy.data.cameras.new("preview")
    cam_data.type = "ORTHO"
    cam_data.ortho_scale = view_size
    cam = bpy.data.objects.new("preview_camera", cam_data)
    scene.collection.objects.link(cam)
    scene.camera = cam
    r, p = math.radians(yaw), math.radians(pitch)
    target = Vector((0.0, 0.0, height))
    cam.location = target + Vector((math.sin(r) * math.cos(p), -math.cos(r) * math.cos(p), math.sin(p))) * 200.0
    cam.rotation_euler = (target - cam.location).to_track_quat("-Z", "Y").to_euler()
    cam_data.clip_end = 1000.0
    scene.render.filepath = str(out_dir / name)
    bpy.ops.render.render(write_still=True)
    for o in objs:
        o.location = saved[o.name]
    for o in others:
        o.hide_render = False
    bpy.data.objects.remove(cam)
    bpy.data.objects.remove(sun)
