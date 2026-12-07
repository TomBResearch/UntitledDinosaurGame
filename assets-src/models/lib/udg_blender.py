"""Helpers for building models in headless Blender (docs/architecture/content-pipeline.md#models).

A model script (assets-src/models/<name>.py) starts from an empty scene and builds everything from
code: meshes whose faces each take one palette colour, skin weights given per ring of vertices, an
armature, actions from posed keyframes, and a glTF export that's the same, byte for byte, every
time. Nothing is clicked by hand, so the script is the source and the .glb is an output.

Conventions (docs/design/art.md):
- 1 Blender unit is 1 m. Z is up and a model faces +Y, which the glTF exporter turns into Godot's
  +Y up and -Z forward. A character's right hand is on +X.
- Every face takes its colour from one square of the shared palette (palette.json): all its UVs
  sit in the middle of that square. Faces are flat shaded (no smoothing), so facets show.
- Every mesh uses the one material, "palette". The .glb carries no image: Godot gives each model
  the palette (or, for characters, a shader that also draws the tint row from the look).
"""

import hashlib
import json
import math
import os
import sys
from pathlib import Path

import bpy
from mathutils import Euler, Matrix, Quaternion, Vector

REPO = Path(__file__).resolve().parents[3]
PALETTE_JSON = REPO / "assets-src" / "models" / "palette.json"
LIB_DIR = Path(__file__).resolve().parent
FPS = 30


# --- Arguments -------------------------------------------------------------------------------

def script_args() -> list[str]:
    """The arguments after Blender's "--"."""
    return sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []


def arg_value(name: str, default: str = "") -> str:
    args = script_args()
    if name in args:
        return args[args.index(name) + 1]
    return default


# --- Source hash -----------------------------------------------------------------------------

def source_files(script: Path, extra_inputs: list[str]) -> list[str]:
    """Every file a model is built from, as repo-relative paths, sorted: the script, this library,
    the palette, and any data files it reads."""
    files = {script.resolve(), PALETTE_JSON.resolve()}
    files.update(p.resolve() for p in LIB_DIR.glob("*.py"))
    files.update((REPO / p).resolve() for p in extra_inputs)
    return sorted(str(p.relative_to(REPO)) for p in files)


def source_hash(paths: list[str]) -> str:
    """SHA-256 over each input's path and bytes, in order. tools/build-models.py works out the
    same sum without Blender to spot a stale model."""
    h = hashlib.sha256()
    for p in paths:
        h.update(p.encode() + b"\0")
        h.update((REPO / p).read_bytes())
        h.update(b"\0")
    return h.hexdigest()


# --- Scene -----------------------------------------------------------------------------------

def reset_scene() -> None:
    """An empty scene: no objects, meshes, materials, actions or armatures."""
    bpy.ops.wm.read_factory_settings(use_empty=True)
    scene = bpy.context.scene
    scene.render.fps = FPS
    scene.frame_start = 0
    scene.frame_end = 0


# --- Palette ---------------------------------------------------------------------------------

class Palette:
    """The squares of the shared palette by id, from palette.json."""

    def __init__(self) -> None:
        data = json.loads(PALETTE_JSON.read_text())
        self.cells_per_side: int = data["cells"]
        self.at: dict[str, tuple[int, int]] = {}
        self.preview: dict[str, str] = {}
        for c in data["colours"]:
            self.at[c["id"]] = (c["at"][0], c["at"][1])
            self.preview[c["id"]] = c["colour"]
        for t in data["tints"]:
            self.at[t["id"]] = (t["at"][0], t["at"][1])

    def uv(self, cell: str) -> tuple[float, float]:
        """The middle of a square, in Blender's UVs (V up; the exporter flips it for glTF)."""
        x, y = self.at[cell]
        n = self.cells_per_side
        return ((x + 0.5) / n, 1.0 - (y + 0.5) / n)


def palette_material(preview_png: Path | None = None) -> bpy.types.Material:
    """The one material every mesh uses. With a preview image it shows the palette in Blender
    renders; the export leaves the image out either way."""
    mat = bpy.data.materials.new("palette")
    mat.use_nodes = True
    nodes = mat.node_tree.nodes
    bsdf = next(n for n in nodes if n.type == "BSDF_PRINCIPLED")
    bsdf.inputs["Roughness"].default_value = 1.0
    if preview_png is not None and preview_png.exists():
        tex = nodes.new("ShaderNodeTexImage")
        tex.image = bpy.data.images.load(str(preview_png))
        tex.interpolation = "Closest"
        mat.node_tree.links.new(tex.outputs["Color"], bsdf.inputs["Base Color"])
    return mat


# --- Meshes ----------------------------------------------------------------------------------

Weights = dict[str, float]


class MeshBuilder:
    """Collects vertices (each with skin weights) and faces (each with a palette square), then
    makes a flat-shaded mesh object skinned to an armature."""

    def __init__(self, name: str, palette: Palette) -> None:
        self.name = name
        self.palette = palette
        self.verts: list[Vector] = []
        self.weights: list[Weights] = []
        self.faces: list[tuple[tuple[int, ...], str]] = []

    def vert(self, co: Vector, w: Weights) -> int:
        self.verts.append(Vector(co))
        self.weights.append(dict(w))
        return len(self.verts) - 1

    def face(self, idx: list[int], cell: str, inside: Vector | None = None) -> None:
        """A face of the given palette square. With inside, it's wound so its normal points away
        from that point."""
        idx = list(idx)
        if inside is not None and len(idx) >= 3:
            n = self._normal(idx)
            centre = sum((self.verts[i] for i in idx), Vector()) / len(idx)
            if n.dot(centre - inside) < 0.0:
                idx.reverse()
        self.faces.append((tuple(idx), cell))

    def face_out(self, idx: list[int], cell: str, outward: Vector) -> None:
        """A face wound so its normal points along outward."""
        idx = list(idx)
        if self._normal(idx).dot(outward) < 0.0:
            idx.reverse()
        self.faces.append((tuple(idx), cell))

    def _normal(self, idx: list[int]) -> Vector:
        n = Vector()
        for k in range(len(idx)):
            a = self.verts[idx[k]]
            b = self.verts[idx[(k + 1) % len(idx)]]
            n += Vector(((a.y - b.y) * (a.z + b.z), (a.z - b.z) * (a.x + b.x), (a.x - b.x) * (a.y + b.y)))
        return n

    def triangles(self) -> int:
        return sum(len(f) - 2 for f, _ in self.faces)

    def build_static(self, material: bpy.types.Material) -> bpy.types.Object:
        """The mesh as an unskinned object (props, held items, items on the ground)."""
        mesh = self._mesh(material)
        obj = bpy.data.objects.new(self.name, mesh)
        bpy.context.scene.collection.objects.link(obj)
        return obj

    def _mesh(self, material: bpy.types.Material) -> bpy.types.Mesh:
        mesh = bpy.data.meshes.new(self.name)
        mesh.from_pydata([tuple(v) for v in self.verts], [], [list(f) for f, _ in self.faces])
        mesh.validate(clean_customdata=False)
        uv = mesh.uv_layers.new(name="UVMap")
        for poly, (_, cell) in zip(mesh.polygons, self.faces):
            u = self.palette.uv(cell)
            poly.use_smooth = False
            for li in poly.loop_indices:
                uv.data[li].uv = u
        mesh.materials.append(material)
        return mesh

    def build(self, armature: bpy.types.Object, material: bpy.types.Material) -> bpy.types.Object:
        mesh = bpy.data.meshes.new(self.name)
        mesh.from_pydata([tuple(v) for v in self.verts], [], [list(f) for f, _ in self.faces])
        mesh.validate(clean_customdata=False)
        uv = mesh.uv_layers.new(name="UVMap")
        for poly, (_, cell) in zip(mesh.polygons, self.faces):
            u = self.palette.uv(cell)
            poly.use_smooth = False
            for li in poly.loop_indices:
                uv.data[li].uv = u
        mesh.materials.append(material)
        obj = bpy.data.objects.new(self.name, mesh)
        bpy.context.scene.collection.objects.link(obj)
        groups: dict[str, bpy.types.VertexGroup] = {}
        for vi, w in enumerate(self.weights):
            total = sum(w.values())
            for bone, amount in sorted(w.items()):
                if amount <= 0.0:
                    continue
                if bone not in groups:
                    groups[bone] = obj.vertex_groups.new(name=bone)
                groups[bone].add([vi], amount / total, "REPLACE")
        obj.parent = armature
        mod = obj.modifiers.new("Armature", "ARMATURE")
        mod.object = armature
        return obj


def mix(a: Weights, b: Weights, t: float) -> Weights:
    """Weights t of the way from a to b."""
    out: Weights = {}
    for k, v in a.items():
        out[k] = out.get(k, 0.0) + v * (1.0 - t)
    for k, v in b.items():
        out[k] = out.get(k, 0.0) + v * t
    return {k: v for k, v in out.items() if v > 1e-6}


def _frame(axis: Vector, ref: Vector) -> tuple[Vector, Vector]:
    """Two unit vectors across axis: u along ref (made square to axis), v = axis × u."""
    d = axis.normalized()
    r = Vector(ref)
    if abs(d.dot(r.normalized())) > 0.95:
        r = Vector((0.0, 1.0, 0.0)) if abs(d.y) < 0.95 else Vector((0.0, 0.0, 1.0))
    u = (r - d * d.dot(r)).normalized()
    return u, d.cross(u)


class Section:
    """One ring of a tube: its centre, its radius along the ring's side direction (rx) and front
    direction (ry), and the skin weights of its vertices."""

    def __init__(self, c, rx: float, ry: float, w: Weights, shift=(0.0, 0.0)) -> None:
        self.c = Vector(c)
        self.rx = rx
        self.ry = ry
        self.w = w
        self.shift = shift


def tube(mb: MeshBuilder, sections: list[Section], sides: int, cell, cap_start: bool = True,
         cap_end: bool = True, ref=(1.0, 0.0, 0.0), phase: float = 0.0,
         radius_fn=None) -> list[list[int]]:
    """A loft through the sections: rings of `sides` vertices, joined by quads, with flat caps.
    cell is a square id, or a function (ring index, side index) -> id. radius_fn(ring, angle)
    scales a vertex's radius, for bumps. Returns the rings' vertex indices."""
    rings: list[list[int]] = []
    n = len(sections)
    for i, s in enumerate(sections):
        a = sections[max(i - 1, 0)].c
        b = sections[min(i + 1, n - 1)].c
        u, v = _frame(b - a, Vector(ref))
        ring = []
        for k in range(sides):
            t = phase + 2.0 * math.pi * k / sides
            f = radius_fn(i, t) if radius_fn else 1.0
            p = s.c + u * (s.rx * math.cos(t) * f + s.shift[0]) + v * (s.ry * math.sin(t) * f + s.shift[1])
            ring.append(mb.vert(p, s.w))
        rings.append(ring)
    cell_of = cell if callable(cell) else (lambda i, k: cell)
    for i in range(n - 1):
        mid = (sections[i].c + sections[i + 1].c) / 2.0
        for k in range(sides):
            k2 = (k + 1) % sides
            mb.face([rings[i][k], rings[i][k2], rings[i + 1][k2], rings[i + 1][k]], cell_of(i, k), mid)
    if cap_start:
        out = sections[0].c - sections[1].c
        mb.face_out(list(rings[0]), cell_of(0, 0), out)
    if cap_end:
        out = sections[-1].c - sections[-2].c
        mb.face_out(list(rings[-1]), cell_of(n - 2, 0), out)
    return rings


def ellipsoid(mb: MeshBuilder, c, r, segs: int, rings: int, w, cell, deform=None,
              top: float = 1.0, bottom: float = -1.0, cap: bool = True,
              phase: float = 0.0) -> None:
    """A low-poly ellipsoid around c with radii r (x, y, z): `segs` around and `rings` bands from
    the top pole to the bottom. top and bottom cut it (1 and -1 are the poles; 0 is the middle):
    a cut end gets a flat cap if cap. w is weights, or a function (point) -> weights; cell is an
    id or a function (face centre) -> id. deform(point) -> point moves each vertex."""
    c = Vector(c)
    lats = []
    for j in range(rings + 1):
        z = top + (bottom - top) * j / rings
        lats.append(z)
    weight_of = w if callable(w) else (lambda p: w)
    cell_of = cell if callable(cell) else (lambda p: cell)
    grid: list[list[int]] = []
    for z in lats:
        rr = math.sqrt(max(0.0, 1.0 - z * z))
        if rr < 1e-6:
            p = c + Vector((0.0, 0.0, r[2] * z))
            if deform:
                p = deform(p)
            grid.append([mb.vert(p, weight_of(p))])
            continue
        row = []
        for k in range(segs):
            t = phase + 2.0 * math.pi * k / segs
            p = c + Vector((r[0] * rr * math.cos(t), r[1] * rr * math.sin(t), r[2] * z))
            if deform:
                p = deform(p)
            row.append(mb.vert(p, weight_of(p)))
        grid.append(row)
    for j in range(len(grid) - 1):
        a, b = grid[j], grid[j + 1]
        for k in range(segs):
            k2 = (k + 1) % segs
            if len(a) == 1:
                idx = [a[0], b[k2], b[k]]
            elif len(b) == 1:
                idx = [a[k], a[k2], b[0]]
            else:
                idx = [a[k], a[k2], b[k2], b[k]]
            centre = sum((mb.verts[i] for i in idx), Vector()) / len(idx)
            mb.face(idx, cell_of(centre), c)
    if cap:
        for row, sign in ((grid[0], 1.0), (grid[-1], -1.0)):
            if len(row) > 2:
                centre = sum((mb.verts[i] for i in row), Vector()) / len(row)
                mb.face_out(list(row), cell_of(centre), Vector((0.0, 0.0, sign)))


def spike(mb: MeshBuilder, base, tip, radius: float, sides: int, w, cell, ref=(1.0, 0.0, 0.0),
          flat: float = 1.0, phase: float = 0.0, tip_cell=None) -> None:
    """A pointed tuft: a cone from a base ring (radius, squashed across by flat) to a tip. Its base
    is left open: it's meant to grow out of something."""
    base = Vector(base)
    tip = Vector(tip)
    u, v = _frame(tip - base, Vector(ref))
    ring = []
    for k in range(sides):
        t = phase + 2.0 * math.pi * k / sides
        ring.append(mb.vert(base + u * radius * math.cos(t) + v * radius * flat * math.sin(t), w))
    ti = mb.vert(tip, w)
    for k in range(sides):
        cell_k = tip_cell if (tip_cell and k % 2 == 1) else cell
        mb.face([ring[k], ring[(k + 1) % sides], ti], cell_k, base)


def slab(mb: MeshBuilder, outline: list[Vector], thickness: float, normal: Vector, w_of, cell,
         back_cell=None) -> None:
    """A thin plate: the outline (a convex-ish polygon, in order) on one side, the same moved by
    thickness against normal on the other, and the edges between. w_of(point) -> weights."""
    n = Vector(normal).normalized()
    front = [mb.vert(p, w_of(p)) for p in outline]
    back = [mb.vert(Vector(p) - n * thickness, w_of(p)) for p in outline]
    mb.face_out(front, cell, n)
    mb.face_out(list(reversed(back)), back_cell or cell, -n)
    centre = sum((Vector(p) for p in outline), Vector()) / len(outline) - n * thickness / 2.0
    m = len(outline)
    for k in range(m):
        k2 = (k + 1) % m
        mb.face([front[k], front[k2], back[k2], back[k]], back_cell or cell, centre)


def strip(mb: MeshBuilder, top: list[Vector], bottom: list[Vector], thickness: float, w_of,
          cell, inside: Vector, closed: bool = False, inner_cell=None) -> None:
    """A thick band between two polylines (each point of top over the same point of bottom):
    capes, skirts and long hair. The outer skin faces away from inside, the inner skin is
    thickness further in, and the edges are closed."""
    m = len(top)
    inside = Vector(inside)

    def inward(p: Vector) -> Vector:
        d = inside - Vector(p)
        d.z = 0.0
        return d.normalized() * thickness if d.length > 1e-6 else Vector()

    ot = [mb.vert(p, w_of(p)) for p in top]
    ob = [mb.vert(p, w_of(p)) for p in bottom]
    it = [mb.vert(Vector(p) + inward(p), w_of(p)) for p in top]
    ib = [mb.vert(Vector(p) + inward(p), w_of(p)) for p in bottom]
    count = m if closed else m - 1
    for k in range(count):
        k2 = (k + 1) % m
        mid = (Vector(top[k]) + Vector(bottom[k2])) / 2.0
        out_dir = mid - inside
        out_dir.z = 0.0
        mb.face_out([ot[k], ot[k2], ob[k2], ob[k]], cell, out_dir)
        mb.face_out([it[k], it[k2], ib[k2], ib[k]], inner_cell or cell, -out_dir)
        down = Vector((0.0, 0.0, -1.0))
        mb.face_out([ob[k], ob[k2], ib[k2], ib[k]], inner_cell or cell, down)
        mb.face_out([ot[k], ot[k2], it[k2], it[k]], inner_cell or cell, -down)
    if not closed:
        for a, b, c2, d in ((ot[0], ob[0], ib[0], it[0]), (ot[-1], ob[-1], ib[-1], it[-1])):
            p = mb.verts[a]
            side = Vector(p) - inside
            side.z = 0.0
            # The end faces point along the band, away from its middle.
            along = Vector(mb.verts[a]) - Vector(mb.verts[ot[m // 2]])
            mb.face_out([a, b, c2, d], inner_cell or cell, along if along.length > 1e-6 else side)


# --- Armature --------------------------------------------------------------------------------

class Bone:
    def __init__(self, name: str, head, tail, parent: str | None, deform: bool = True) -> None:
        self.name = name
        self.head = Vector(head)
        self.tail = Vector(tail)
        self.parent = parent
        self.deform = deform


def armature(name: str, bones: list[Bone]) -> bpy.types.Object:
    data = bpy.data.armatures.new(name)
    obj = bpy.data.objects.new(name, data)
    bpy.context.scene.collection.objects.link(obj)
    bpy.context.view_layer.objects.active = obj
    obj.select_set(True)
    bpy.ops.object.mode_set(mode="EDIT")
    made = {}
    for b in bones:
        eb = data.edit_bones.new(b.name)
        eb.head = b.head
        eb.tail = b.tail
        eb.roll = 0.0
        eb.use_deform = b.deform
        if b.parent:
            eb.parent = made[b.parent]
            eb.use_connect = False
        made[b.name] = eb
    bpy.ops.object.mode_set(mode="OBJECT")
    for pb in obj.pose.bones:
        pb.rotation_mode = "QUATERNION"
    return obj


# --- Animation -------------------------------------------------------------------------------

Pose = dict[str, tuple]
"""A pose: bone -> (x, y, z) degrees, turning the bone about the armature's own axes as they lie
at rest (carried along by its parent's turn), and "<bone>@" -> (x, y, z) metres, moving it."""


def _catmull(p0: float, p1: float, p2: float, p3: float, t: float) -> float:
    return 0.5 * ((2.0 * p1) + (-p0 + p2) * t + (2.0 * p0 - 5.0 * p1 + 4.0 * p2 - p3) * t * t
                  + (-p0 + 3.0 * p1 - 3.0 * p2 + p3) * t * t * t)


def _value(pose: Pose, key: str) -> tuple[float, float, float]:
    v = pose.get(key, (0.0, 0.0, 0.0))
    return (float(v[0]), float(v[1]), float(v[2]))


def sample(keys: list[tuple[float, Pose]], length: float, loop: bool, at: float, key: str):
    """A pose value at a time (seconds), through the keyframes with a Catmull-Rom curve: smooth,
    passing through every key, and wrapping round for a loop."""
    times = [k[0] for k in keys]
    vals = [_value(k[1], key) for k in keys]
    n = len(keys)
    if loop:
        # The last key is the first again at `length`.
        times = times + [length]
        vals = vals + [vals[0]]
        n += 1
    if at <= times[0]:
        return vals[0]
    if at >= times[-1]:
        return vals[-1]
    i = max(j for j in range(n - 1) if times[j] <= at)
    t = (at - times[i]) / (times[i + 1] - times[i])

    def pick(j: int):
        if loop:
            m = n - 1  # distinct keys
            return vals[j % m]
        return vals[min(max(j, 0), n - 1)]

    out = []
    for c in range(3):
        out.append(_catmull(pick(i - 1)[c], pick(i)[c], pick(i + 1)[c], pick(i + 2)[c], t))
    return tuple(out)


def action(arm: bpy.types.Object, name: str, length: float, keys: list[tuple[float, Pose]],
           loop: bool, moving: tuple[str, ...] = ("root", "hips"), feet: tuple[str, ...] = (),
           lift: str = "hips") -> bpy.types.Action:
    """An action keyed on every frame of `length` seconds (30 a second) from posed keyframes at
    times in seconds. Every deforming bone (and each of `moving`, which also key a location) is
    keyed in every action, so any blend between two is whole.

    With `feet`, every frame is planted: `lift` (one of `moving`) is raised or lowered so that no
    heel or toe is below the ground (Z 0) and the lowest one is on it, so the feet neither float
    nor sink whatever the legs do. Leave it out for a jump, a run's flight or a fall."""
    act = bpy.data.actions.new(name)
    act.use_fake_user = True
    if arm.animation_data is None:
        arm.animation_data_create()
    arm.animation_data.action = act
    frames = round(length * FPS)
    # A loop's last frame is its first again, so it's exactly `length` long and wraps smoothly.
    last = frames
    rest = {pb.name: pb.bone.matrix_local.to_quaternion() for pb in arm.pose.bones}
    # Sockets only follow their bones, so they aren't keyed; only bones that move key a location.
    animated = [pb for pb in arm.pose.bones if pb.bone.use_deform or pb.name in moving]
    # Each foot's sole as two points on the ground at rest (armature space, Z up): the heel, under
    # and a little behind the ankle (the bone's head), and the toe, under the bone's tail.
    soles = []
    for n in feet:
        bone = arm.data.bones[n]
        heel = Vector((bone.head_local.x, bone.head_local.y - 0.03, 0.0))
        toe = Vector((bone.tail_local.x, bone.tail_local.y, 0.0))
        soles.append((arm.pose.bones[n], bone.matrix_local.inverted(), (heel, toe)))
    for f in range(last + 1):
        at = f / FPS
        lifted = Vector()
        for pb in animated:
            deg = sample(keys, length, loop, at, pb.name)
            q = Euler([math.radians(d) for d in deg], "XYZ").to_quaternion()
            r = rest[pb.name]
            pb.rotation_quaternion = r.inverted() @ q @ r
            if pb.name in moving:
                loc = Vector(sample(keys, length, loop, at, pb.name + "@"))
                pb.location = r.inverted() @ loc
                if pb.name == lift:
                    lifted = loc
        if soles:
            bpy.context.view_layer.update()
            low = min((pb.matrix @ to_bone @ p).z for pb, to_bone, points in soles for p in points)
            pb = arm.pose.bones[lift]
            pb.location = rest[lift].inverted() @ (lifted - Vector((0.0, 0.0, low)))
        for pb in animated:
            pb.keyframe_insert("rotation_quaternion", frame=f, group=pb.name)
            if pb.name in moving:
                pb.keyframe_insert("location", frame=f, group=pb.name)
    act.frame_range = (0, last)
    arm.animation_data.action = None
    for pb in arm.pose.bones:
        pb.rotation_quaternion = Quaternion()
        pb.location = Vector()
    return act


# --- Export ----------------------------------------------------------------------------------

def export_glb(path: Path, script: Path, extra_inputs: list[str]) -> None:
    """Writes the scene to a .glb with the source hash in the scene's extras."""
    files = source_files(script, extra_inputs)
    scene = bpy.context.scene
    scene["udg_source_hash"] = source_hash(files)
    scene["udg_source_files"] = files
    scene.frame_set(0)
    path.parent.mkdir(parents=True, exist_ok=True)
    wanted = dict(
        filepath=str(path),
        export_format="GLB",
        use_selection=False,
        export_yup=True,
        export_apply=False,
        export_texcoords=True,
        export_normals=True,
        export_tangents=False,
        export_materials="EXPORT",
        export_image_format="NONE",
        export_vertex_color="NONE",
        export_skins=True,
        export_all_influences=False,
        export_morph=False,
        export_animations=True,
        export_animation_mode="ACTIONS",
        export_force_sampling=True,
        export_frame_step=1,
        export_optimize_animation_size=True,
        export_optimize_animation_keep_anim_armature=False,
        export_def_bones=False,
        export_extras=True,
        export_cameras=False,
        export_lights=False,
        export_reset_pose_bones=True,
        export_current_frame=False,
    )
    known = {p.identifier for p in bpy.ops.export_scene.gltf.get_rna_type().properties}
    missing = sorted(k for k in wanted if k not in known)
    if missing:
        print("glTF exporter has no option(s): %s" % ", ".join(missing))
    bpy.ops.export_scene.gltf(**{k: v for k, v in wanted.items() if k in known})


# --- Previews (for looking at the work; nothing committed) ----------------------------------

def render_previews(out_dir: Path, arm: bpy.types.Object, shots: list,
                    show, size: int = 360) -> None:
    """Renders PNGs to out_dir: shots are (file name, action name or "", seconds, camera yaw
    degrees[, look-at height, view size]). show(name) is called first to choose which meshes are
    visible."""
    out_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    engines = [e.identifier for e in bpy.types.RenderSettings.bl_rna.properties["engine"].enum_items]
    for e in ("BLENDER_EEVEE", "BLENDER_EEVEE_NEXT", "BLENDER_WORKBENCH"):
        if e in engines:
            scene.render.engine = e
            break
    try:
        scene.view_settings.view_transform = "Standard"
    except TypeError:
        pass
    scene.render.resolution_x = size
    scene.render.resolution_y = size
    scene.render.film_transparent = False
    world = bpy.data.worlds.new("preview")
    world.use_nodes = True
    bg = next(n for n in world.node_tree.nodes if n.type == "BACKGROUND")
    bg.inputs["Color"].default_value = (0.55, 0.6, 0.68, 1.0)
    bg.inputs["Strength"].default_value = 0.9
    scene.world = world
    sun = bpy.data.objects.new("preview_sun", bpy.data.lights.new("preview_sun", "SUN"))
    sun.data.energy = 3.5
    sun.rotation_euler = (math.radians(50), 0.0, math.radians(150))
    scene.collection.objects.link(sun)
    cam_data = bpy.data.cameras.new("preview")
    cam_data.type = "ORTHO"
    cam_data.ortho_scale = 2.3
    cam = bpy.data.objects.new("preview_camera", cam_data)
    scene.collection.objects.link(cam)
    scene.camera = cam
    for shot in shots:
        fname, act_name, seconds, yaw = shot[:4]
        height = shot[4] if len(shot) > 4 else 0.95
        cam_data.ortho_scale = shot[5] if len(shot) > 5 else 2.3
        show(fname)
        arm.animation_data.action = bpy.data.actions.get(act_name) if act_name else None
        scene.frame_set(round(seconds * FPS))
        r = math.radians(yaw)
        dist = 6.0
        target = Vector((0.0, 0.0, height))
        cam.location = target + Vector((math.sin(r) * dist, math.cos(r) * dist, 0.6 if height < 1.2 else 0.25))
        direction = target - cam.location
        cam.rotation_euler = direction.to_track_quat("-Z", "Y").to_euler()
        scene.render.filepath = str(out_dir / fname)
        bpy.ops.render.render(write_still=True)
    arm.animation_data.action = None
    bpy.data.objects.remove(cam)
    bpy.data.objects.remove(sun)
