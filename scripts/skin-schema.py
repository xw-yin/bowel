# Writes skins/schema.json, the JSON Schema of skin.json (docs/skin-format.md).
# Edit this and run: python3 scripts/skin-schema.py > skins/schema.json
# internal/skingallery/schema_test.go then checks every pack against it.
import json, sys

R = lambda n: {"$ref": "#/$defs/" + n}
def obj(props, required=None, desc=None, extra=None):
    o = {"type": "object", "properties": props, "additionalProperties": False}
    if required: o["required"] = required
    if desc: o["description"] = desc
    if extra: o.update(extra)
    return o

LANGS = ["zh", "en", "ja", "zh-Hant"]

defs = {}

defs["text"] = {
    "description": "Words shown to people: a map of language to text. Languages are zh (Simplified Chinese), en, ja and zh-Hant. A missing language falls back to English.",
    "type": "object",
    "propertyNames": {"enum": LANGS},
    "additionalProperties": {"type": "string", "minLength": 1},
    "minProperties": 1,
}

defs["ref"] = {
    "description": "A reference: \"$name\" is a palette token (\"$ink\", \"$route.media\") or a skin color from colors; \"$param.name\" is a symbol's parameter; \"$radius\", \"$w\" and \"$h\" are, in adorn, the control's corner radius and size. An optional \"@alpha\" (0-1) multiplies the alpha.",
    "type": "string",
    "pattern": "^\\$[a-zA-Z][a-zA-Z0-9_-]*(\\.[a-zA-Z][a-zA-Z0-9_-]*)?(@(0(\\.[0-9]+)?|1(\\.0+)?|\\.[0-9]+))?$",
}

defs["colorString"] = {
    "description": "A color: \"#rrggbb\" or \"#rrggbbaa\", optionally \"@0.4\" to multiply the alpha; or a reference (\"$ink\", \"$snow@0.9\", \"$param.color\").",
    "anyOf": [
        {"type": "string", "pattern": "^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})(@(0(\\.[0-9]+)?|1(\\.0+)?|\\.[0-9]+))?$"},
        R("ref"),
    ],
}

def themed(inner, what):
    return {
        "description": "One " + what + " for each palette: light is used with the light palette, dark with the dark one.",
        "type": "object",
        "properties": {"light": inner, "dark": inner},
        "required": ["light", "dark"],
        "additionalProperties": False,
    }

defs["randNumber"] = obj({"rand": {"description": "[a, b]: a + (b - a)·hash(seed + i·m + slot), a different value for each copy i of a scatter or along, the same in every frame.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2}}, ["rand"],
    "A random number per copy, inside scatter or along. Fixed per copy: it does not move.")
defs["pickAny"] = obj({
    "pick": {"description": "The values in turn: copy i takes v[i % n]. Two fields of one copy that use pick get the same choice.", "type": "array", "minItems": 1},
    "rand": {"description": "true: choose by hash instead of in turn.", "const": True},
}, ["pick"], "One of a list of values per copy, inside scatter or along.")
defs["twinkle"] = obj({"twinkle": {"description": "[lo, hi]: lo + (hi - lo)·hash(i·17 + phase); phase steps every motion.twinkle ms. Only for alpha and a color's alpha. Its layer must have motion \"twinkle\" (or \"frames\"), and it holds at phase 0 when motion is off.", "type": "array", "items": {"type": "number", "minimum": 0, "maximum": 1}, "minItems": 2, "maxItems": 2}}, ["twinkle"],
    "An alpha that twinkles.")
defs["swing"] = obj({"swing": obj({**{}, 
    "deg": {"description": "Amplitude in degrees.", "type": "number"},
    "period": {"description": "Seconds per full swing.", "type": "number", "exclusiveMinimum": 0},
    "phase": {"description": "Radians; may be {\"rand\": [a, b]}.", "anyOf": [{"type": "number"}, R("randNumber")]},
}, ["deg", "period"], "The swing's amplitude, period and phase.")}, ["swing"], "rotate only, in a frames layer: deg·sin(2πt/period + phase).")

defs["blink"] = obj({"blink": {"description": "[a, b]: a on even twinkle phases, b on odd ones (a cursor). Only for alpha, in a twinkle layer.", "type": "array", "items": {"type": "number", "minimum": 0, "maximum": 1}, "minItems": 2, "maxItems": 2}}, ["blink"],
    "An alpha that blinks.")
defs["varying"] = {
    "description": "A value that varies per copy (rand, pick) or over time (twinkle).",
    "anyOf": [R("randNumber"), R("pickAny"), R("twinkle"), R("blink")],
}

defs["number"] = {
    "description": "A number: fixed, a reference (\"$param.w\", \"$radius\"), varying per copy (rand, pick, twinkle), or one for each palette ({light, dark}).",
    "anyOf": [{"type": "number"}, R("ref"), R("varying"), themed({"anyOf": [{"type": "number"}, R("ref"), R("varying")]}, "number")],
}

defs["bool"] = {
    "description": "true or false, or one for each palette ({light, dark}).",
    "anyOf": [{"type": "boolean"}, themed({"type": "boolean"}, "boolean")],
}

defs["color"] = {
    "description": "A color: \"#rrggbb\", \"#rrggbbaa\", \"#rrggbb@0.4\", \"$token\", \"$skinColor@0.9\", \"$param.name\"; one per palette ({light, dark}); or varying per copy ({\"pick\": [...]}).",
    "anyOf": [R("colorString"), R("varying"), themed({"anyOf": [R("colorString"), R("varying")]}, "color")],
}

stops = {"description": "[[color, offset 0-1], …] in order.", "type": "array", "minItems": 2,
         "items": {"type": "array", "prefixItems": [R("color"), {"type": "number", "minimum": 0, "maximum": 1}], "minItems": 2, "maxItems": 2}}
defs["gradient"] = {
    "description": "A gradient fill.",
    "oneOf": [
        obj({"linear": obj({**{}, "angle": {"description": "Degrees; 0 runs left to right, 90 top to bottom.", "type": "number"}, "stops": stops}, ["stops"], "A linear gradient.")}, ["linear"]),
        obj({"radial": obj({
            "center": {"description": "[fx, fy]: the center as a fraction of the shape's bounding box.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2},
            "r": {"description": "The radius as a multiple of half the bounding box's smaller side.", "type": "number", "exclusiveMinimum": 0},
            "stops": stops}, ["stops"], "A radial gradient.")}, ["radial"]),
    ],
}
defs["paint"] = {"description": "A color or a gradient.", "anyOf": [R("color"), R("gradient")]}

pos_pat = "^(-?[0-9]+(\\.[0-9]+)?%(\\s*[+-]\\s*[0-9]+(\\.[0-9]+)?)?|%(max|min)\\s+[0-9]+(\\.[0-9]+)?)$"
defs["posString"] = {"description": "\"37%\" (of the width for x, height for y), \"100% - 38\" (a percentage plus or minus DIPs·k), \"%max 50\" (50% of the rectangle's larger side) or \"%min 40\" (40% of its smaller side). Nothing else is allowed in the string.", "type": "string", "pattern": pos_pat}
defs["position"] = {
    "description": "A position or size: a number of DIPs (× the drawing's scale k), a percentage string (\"37%\", \"100% - 38\", \"%max 50\", \"%min 40\"), a reference, or a varying value.",
    "anyOf": [{"type": "number"}, R("posString"), R("ref"), R("varying"), themed({"anyOf": [{"type": "number"}, R("posString"), R("ref"), R("varying")]}, "position")],
}
defs["point"] = {"description": "[x, y]: each a position.", "type": "array", "prefixItems": [R("position"), R("position")], "minItems": 2, "maxItems": 2}
defs["size"] = {"description": "[w, h]: each a length or a percentage string (\"100%\" is the full width or height).", "type": "array", "prefixItems": [R("position"), R("position")], "minItems": 2, "maxItems": 2}

defs["layerScale"] = obj({
    "by": {"description": "Which side of the area k follows.", "enum": ["width", "height", "min", "max"]},
    "ref": {"description": "The size, in DIPs, at which k is 1.", "type": "number", "exclusiveMinimum": 0},
    "min": {"description": "The smallest k.", "type": "number", "minimum": 0},
    "max": {"description": "The largest k.", "type": "number", "exclusiveMinimum": 0},
}, ["by", "ref"], "Sets the drawing's scale k = clamp(side / ref, min, max). Leave it out and k is 1. Inside a group or symbol it multiplies k further.")

defs["when"] = obj({
    "dark": {"description": "true: only with the dark palette; false: only with the light one.", "type": "boolean"},
    "minWidth": {"description": "Only when the area is at least this many DIPs wide.", "type": "number", "minimum": 0},
    "maxWidth": {"description": "Only when the area is narrower than this many DIPs.", "type": "number", "minimum": 0},
    "minHeight": {"description": "Only when the area is at least this many DIPs tall.", "type": "number", "minimum": 0},
    "maxHeight": {"description": "Only when the area is shorter than this many DIPs. Needs minApp 0.5.7.", "type": "number", "minimum": 0},
    "platform": {"description": "Only on the desktop app or only on the phones.", "enum": ["desktop", "mobile"]},
    "on": {"description": "In adorn: true only where the control is on or chosen (picked, switch-track, switch-knob) or is the primary one (button); false only where it is not.", "type": "boolean"},
    "cell": {"description": "In adorn's cell: only in this cell of the board.", "enum": ["hero", "map", "mode", "takeover", "groups", "traffic", "apps", "events"]},
    "tabBar": {"description": "true: only where the area has a tab bar under it; false: only where it has none.", "type": "boolean"},
    "motion": {"description": "true: only while skins may move (app in front, no reduced motion, 皮肤动效 on); false: only while they may not.", "type": "boolean"},
}, desc="A condition: every key given must hold, or the item or layer is skipped.")

common = {
    "kind": {"description": "What the item draws.", "type": "string"},
    "at": {**R("point"), "description": "[x, y]: where the item's local origin goes, in the enclosing rectangle."},
    "scale": {"description": "A number, [sx, sy] (each a number, or a percentage of the area, which is absolute: [\"100%\", \"100%\"] stretches a path drawn in a 0-1 box over the area), \"%max N\" or \"%min N\" (N% of the area's larger or smaller side divided by the symbol's unit), or a layer-style {by, ref, min, max} on a group.",
              "anyOf": [R("number"), {"type": "array", "prefixItems": [{"anyOf": [R("number"), R("posString")]}, {"anyOf": [R("number"), R("posString")]}], "minItems": 2, "maxItems": 2}, {"type": "string", "pattern": "^%(max|min)\\s+[0-9]+(\\.[0-9]+)?$"}, R("layerScale")]},
    "rotate": {"description": "Degrees, clockwise, about the item's origin. May be {\"swing\": …} in a frames layer.", "anyOf": [R("number"), R("swing")]},
    "when": R("when"),
    "id": {"description": "A name for the checker's messages and for `bowel skin render --only <id>`.", "type": "string", "pattern": "^[a-zA-Z0-9_-]{1,40}$"},
}
defs["itemCommon"] = {"type": "object", "properties": common, "required": ["kind"],
                      "description": "Fields every item may have, whatever its kind."}

cap = {"description": "How stroke ends are drawn.", "enum": ["butt", "round", "square"]}
width = {**R("number"), "description": "Stroke width in local units (× scale)."}
stroke = {**R("paint"), "description": "The outline's color or gradient."}
fill = {**R("paint"), "description": "The inside's color or gradient."}

seed = {"description": "Offsets the hash so that two scatters with the same count don't land on the same spots.", "type": "integer"}

kinds = {
    "rect": ({"size": R("size"), "radius": {**R("number"), "description": "Corner radius; \"$radius\" in adorn is the control's own."},
              "cut": {"description": "Cuts the corners off at 45 degrees: one length for all, or [top left, top right, bottom right, bottom left]. Used instead of radius.", "anyOf": [R("number"), {"type": "array", "items": R("number"), "minItems": 4, "maxItems": 4}]}, "fill": fill, "stroke": stroke, "width": width,
              "origin": {"description": "\"center\": at is the rectangle's center instead of its top left.", "enum": ["topleft", "center"]}}, ["size"], "A rectangle, its top left at `at`."),
    "circle": ({"r": {**R("position"), "description": "Radius."}, "fill": fill, "stroke": stroke, "width": width}, ["r"], "A circle centered at `at`."),
    "path": ({"d": {"description": "SVG path data (M L H V C S Q T A Z, absolute or relative), in local units × scale.", "type": "string", "minLength": 1},
              "fill": fill, "stroke": stroke, "width": width, "cap": cap, "join": {"description": "How stroke corners are drawn.", "enum": ["miter", "round", "bevel"]},
              "dash": {"description": "[on, off] lengths of a dashed stroke; [0, gap] with a round cap draws dots.", "type": "array", "items": R("number"), "minItems": 2, "maxItems": 2}}, ["d"], "An SVG path."),
    "line": ({"to": {**R("point"), "description": "[x, y]: where the stroke ends."}, "width": width, "color": R("color"), "cap": cap}, ["to"], "A straight stroke from `at` to `to`."),
    "glow": ({"r": {**R("position"), "description": "Where the light reaches 0."}, "color": {**R("color"), "description": "The light at its center; it is 0.45× at 40% of r."}}, ["r", "color"], "A soft radial light."),
    "fill": ({"fill": fill}, ["fill"], "Fills the whole rectangle."),
    "vignette": ({"color": R("color"), "from": {"description": "Where the darkening starts, as a fraction from the center (default 0.55).", "type": "number", "minimum": 0, "maximum": 1}}, ["color"], "Darkens the edges."),
    "grid": ({"step": {**R("number"), "description": "DIPs between lines."}, "width": width, "color": R("color"),
              "major": obj({"every": {"description": "Every n-th line is major.", "type": "integer", "minimum": 2}, "color": R("color")}, ["every", "color"], "Heavier lines every n steps.")}, ["step", "color"], "A blueprint grid."),
    "lines": ({"step": {**R("number"), "description": "DIPs between lines."}, "width": width, "color": R("color"), "angle": {"description": "Degrees; 0 is horizontal scan lines.", "type": "number"}}, ["step", "color"], "Parallel lines."),
    "dots": ({"step": {**R("number"), "description": "DIPs between dots."}, "r": {**R("number"), "description": "Dot radius."}, "color": R("color"), "angle": {"description": "Degrees the screen is turned.", "type": "number"},
              "center": {**R("point"), "description": "With reach: dots shrink away from here, as r·(1 - d)² at distance d·reach, and are gone beyond reach."},
              "reach": {**R("position"), "description": "With center: how far the dots go."}}, ["step", "r", "color"], "A halftone screen; rows are staggered by half a step."),
    "grain": ({"amount": {"description": "DIP² of the area per speck: larger is sparser.", "type": "number", "exclusiveMinimum": 0}, "color": R("color"), "seed": seed}, ["amount", "color"], "Fixed speckle, as newsprint."),
    "image": ({"src": {"description": "A PNG, WebP or SVG in the pack's folder, by relative path. No \"..\", no absolute paths, no URLs.", "type": "string", "pattern": "^([A-Za-z0-9_-]+(\\.[A-Za-z0-9_-]+)*/)*[A-Za-z0-9_-]+(\\.[A-Za-z0-9_-]+)*\\.(png|webp|svg)$"},
               "size": R("size"), "fit": {"description": "How the image fills size.", "enum": ["fill", "contain", "cover", "tile"]},
               "anchor": {"description": "[fx, fy]: which point of the image sits at `at`, as fractions (0.5, 0.5 is its center).", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2}}, ["src"], "An image from the pack."),
    "text": ({"text": R("text"), "face": {**R("face"), "description": "The face; default look.font."}, "size": {**R("number"), "description": "Font size in DIPs."},
              "italic": {"type": "boolean", "description": "Italic."}, "weight": {"description": "100-900.", "type": "integer", "minimum": 100, "maximum": 900},
              "color": R("color"), "maxWidth": {**R("number"), "description": "Longer text is cut with an ellipsis."}}, ["text"], "A line of type."),
    "group": ({"items": R("items"), "clip": {"description": "\"self\" (adorn only): clip to the control's own shape.", "const": "self"}}, ["items"], "A transformed list of items."),
    "use": ({"symbol": {"description": "A name from symbols.", "type": "string", "pattern": "^[a-zA-Z][a-zA-Z0-9_-]*$"},
             "params": {"description": "Values for the symbol's params, by name; each a color, number or string, and may vary per copy.", "type": "object", "additionalProperties": {"anyOf": [R("color"), R("number"), {"type": "string"}]}}}, ["symbol"], "A symbol, drawn here."),
    "scatter": ({"count": {"description": "How many copies; with density, the fewest (0 for none beyond density's).", "type": "integer", "minimum": 0, "maximum": 4000}, "seed": seed,
                 "density": {"description": "DIP² of the region per copy, so a bigger area gets more copies (at most 4000). Give density or count, or both.", "type": "number", "exclusiveMinimum": 0},
                 "region": {"description": "Where copies go (default the whole area): {\"rect\": [x0, y0, x1, y1]} (positions) or {\"polygon\": [[x, y], …]} (local units; a point outside is tried again with the next hash).",
                            "oneOf": [obj({"rect": {"description": "[x0, y0, x1, y1]: the corners, as positions.", "type": "array", "items": R("position"), "minItems": 4, "maxItems": 4}}, ["rect"]),
                                      obj({"polygon": {"description": "[[x, y], …] in local units: copies land uniformly inside.", "type": "array", "items": {"type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2}, "minItems": 3}}, ["polygon"])]},
                 "item": R("item")}, ["item"], "count copies of item (or one per density DIP²), placed by hash, in region or the whole area."),
    "along": ({"curve": {"description": "{\"catenary\": {from, to, sag}} or {\"catenary\": {through: [p0, p1, …], sag}} (a swag per pair of neighbors), or {\"d\": svg path}.",
                         "oneOf": [obj({"catenary": {"description": "A swag: y = y0 + sag·4t(1 - t) between two points, or between each pair of neighbors in through.", "oneOf": [
                                        obj({"from": R("point"), "to": R("point"), "sag": {"type": "number", "description": "DIPs the middle hangs below the ends."}}, ["from", "to", "sag"]),
                                        obj({"through": {"description": "[p0, p1, …]: a swag between each pair of neighbors; copy indexes run on across the spans.", "type": "array", "items": R("point"), "minItems": 2}, "sag": {"type": "number", "description": "DIPs each span's middle hangs below its ends."}}, ["through", "sag"])]}}, ["catenary"]),
                                   obj({"d": {"type": "string", "minLength": 1, "description": "SVG path data in local units."}}, ["d"])]},
               "every": {"description": "A copy every n·k DIPs along the curve (or each span). Give every or count.", "type": "number", "exclusiveMinimum": 0},
               "count": {"description": "This many copies spread along the curve (or each span).", "type": "integer", "minimum": 1},
               "from": {"description": "Where on the curve copies start, 0-1.", "type": "number", "minimum": 0, "maximum": 1},
               "to": {"description": "Where on the curve copies end, 0-1.", "type": "number", "minimum": 0, "maximum": 1},
               "orient": {"description": "true: turn each copy to the curve's direction.", "type": "boolean"},
               "item": R("item")}, ["curve", "item"], "Copies of item along a curve."),
    "ridge": ({"edge": {"description": "Which edge it grows from.", "enum": ["bottom", "top", "left", "right"]}, "seed": seed,
               "depth": {"description": "[start, end] DIPs from the edge, grown along it.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2},
               "ease": {"description": "How depth grows along the edge.", "enum": ["linear", "quad"]},
               "bumps": {"description": "How many humps, with depth.", "type": "integer", "minimum": 1},
               "rough": {"description": "[end jitter, control jitter] in DIPs.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2},
               "points": {"description": "Instead of depth: [[fraction across, height], …], hills through each point; a height may be a percentage string of the area.", "type": "array", "items": {"type": "array", "prefixItems": [{"type": "number"}, {"anyOf": [{"type": "number"}, R("posString")]}], "minItems": 2, "maxItems": 2}, "minItems": 1},
               "lift": {"description": "DIPs the whole silhouette is raised (so a shade can sit under a lighter copy).", "type": "number"},
               "fill": fill}, ["edge", "fill"], "A soft, lumpy silhouette along an edge (snowbanks, hills). Give depth or points."),
    "drift": ({"depth": {"description": "Thickness in DIPs along the straight part.", "type": "number", "minimum": 0, "maximum": 8},
               "lumps": {"description": "DIPs between lumps.", "type": "number", "exclusiveMinimum": 0},
               "icicles": {"description": "[min, max] drips under the straight part.", "type": "array", "items": {"type": "number", "minimum": 0}, "minItems": 2, "maxItems": 2},
               "fill": fill, "shade": R("color")}, ["depth", "fill"], "Snow lying on the top edge of a rounded box (adorn only)."),
    "particles": ({"density": {"description": "One particle per this many DIP² of the area. At least 1500 (≈860 particles at 1440×900).", "type": "number", "minimum": 1500},
                   "shapes": {"description": "The engine's fixed shapes; a pack can't add one.", "type": "array", "items": {"enum": ["dot", "star6", "petal", "square"]}, "minItems": 1, "uniqueItems": True},
                   "starAbove": {"description": "Particles with depth above this are drawn as the second shape.", "type": "number", "minimum": 0, "maximum": 1},
                   "size": {"description": "[far, near] size in DIPs; eases with depth².", "type": "array", "items": {"type": "number", "minimum": 0}, "minItems": 2, "maxItems": 2},
                   "speed": {"description": "[far, near] DIPs per second.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2},
                   "sway": {"description": "[far, near] DIPs of side-to-side sway.", "type": "array", "items": {"type": "number"}, "minItems": 2, "maxItems": 2},
                   "fall": {"description": "Which way they travel.", "enum": ["down", "up", "left", "right"]},
                   "spin": {"description": "Radians per second a star6 or petal turns.", "type": "number"},
                   "color": R("color"),
                   "alpha": {"description": "[far, near] alpha, or {light: [..], dark: [..]}.", "anyOf": [{"type": "array", "items": {"type": "number", "minimum": 0, "maximum": 1}, "minItems": 2, "maxItems": 2},
                             themed({"type": "array", "items": {"type": "number", "minimum": 0, "maximum": 1}, "minItems": 2, "maxItems": 2}, "alpha range")]},
                   "fps": {"description": "Frames per second, at most 30.", "type": "number", "exclusiveMinimum": 0, "maximum": 30}}, ["density", "shapes"], "A field of falling things, drawn on the GPU. Only in a frames layer."),
}

kind_names = list(kinds)
common_alpha = {"description": "0-1, multiplied into everything the item draws. May twinkle.", "anyOf": [R("number")]}
for k, (props, req, desc) in kinds.items():
    props.setdefault("alpha", common_alpha)
    defs["item_" + k] = {
        "description": desc,
        "allOf": [R("itemCommon"), {"properties": {"kind": {"const": k}, **props}, "required": req}],
        "unevaluatedProperties": False,
    }
defs["item"] = {
    "description": "One thing drawn. Every item has a kind (" + ", ".join(kind_names) + ") and may have at, scale, rotate, alpha, when and id.",
    "type": "object",
    "required": ["kind"],
    "properties": {"kind": {"enum": kind_names, "description": "What the item draws."}},
    "allOf": [{"if": {"properties": {"kind": {"const": k}}, "required": ["kind"]}, "then": R("item_" + k)} for k in kind_names],
}
defs["items"] = {"description": "A list of items, drawn in order (later on top).", "type": "array", "items": R("item")}

presets = ["sans", "mono", "plex", "jost", "serif", "din", "futura", "rounded", "didot"]
defs["face"] = {
    "description": "A face preset (" + ", ".join(presets) + ") or a CSS family list ending in a generic family (serif, sans-serif, monospace, system-ui). Only faces on the system or bundled with Bowel can be used.",
    "anyOf": [{"enum": presets}, {"type": "string", "pattern": ",\\s*(serif|sans-serif|monospace|system-ui)\\s*$|^(serif|sans-serif|monospace|system-ui)$"}],
}

palette_tokens = {
    "paper": "The window's ground.", "paper2": "A second ground, a shade off paper.", "card": "Cards on the ground.", "sheet": "Sheets and popovers.",
    "ink": "Main text. At least 7:1 on paper.", "ink2": "Secondary text. At least 4.5:1 on paper.", "mute": "Quiet text. At least 3:1 on paper.", "faint": "Disabled and placeholder marks.",
    "hair": "Hairlines.", "hair2": "Fainter hairlines.", "hover": "The tint under a hovered row.",
    "signal": "Errors and alerts.", "good": "Success.", "warn": "Warnings.",
}
pal_props = {k: {**R("colorString"), "description": v} for k, v in palette_tokens.items()}
pal_props["route"] = obj({r: {**R("colorString"), "description": d + " At least 3:1 on paper."} for r, d in
                          [("default", "The default route."), ("ai", "AI services."), ("media", "Streaming media."), ("dev", "Developer services."), ("direct", "Direct connections.")]},
                         ["default", "ai", "media", "dev", "direct"], "The route colors on the map and in lists.")
pal_props["glow"] = {"description": "A halo on big type and accent fills; null for none.", "anyOf": [{"type": "null"}, R("colorString")]}
defs["palette"] = obj(pal_props, list(palette_tokens) + ["route"],
    "Every palette token. The apps compute onAccent and accentLine from the user's accent, so don't set them.")

defs["layer"] = obj({
    "id": {"description": "The layer's name, for messages and `render --only`.", "type": "string", "pattern": "^[a-zA-Z0-9_-]{1,40}$"},
    "motion": {"description": "static: baked to a bitmap per size and appearance. twinkle: repainted each motion.twinkle step. frames: repainted at fps (≤30), only in the window in use; at most 2 per surface.", "enum": ["static", "twinkle", "frames"]},
    "scale": R("layerScale"),
    "when": R("when"),
    "items": R("items"),
}, ["items"], "A layer of a surface.")
defs["surface"] = obj({
    "layers": {"description": "Layers, drawn in order (later on top).", "type": "array", "items": R("layer")},
    "minSize": {"description": "[w, h]: not drawn in a smaller area (map only).", "type": "array", "items": {"type": "number", "minimum": 0}, "minItems": 2, "maxItems": 2},
}, ["layers"], "What is drawn over a whole area.")

defs["symbol"] = obj({
    "unit": {"description": "The symbol's natural size, used only by a \"%max N\" scale. Default 1.", "type": "number", "exclusiveMinimum": 0},
    "params": {"description": "Parameters with their defaults: colors, numbers or strings. Inside the symbol, \"$param.name\" refers to one.",
               "type": "object", "propertyNames": {"pattern": "^[a-zA-Z][a-zA-Z0-9_-]*$"}, "additionalProperties": {"anyOf": [R("color"), R("number"), {"type": "string"}]}},
    "items": R("items"),
}, ["items"], "A reusable drawing, used by name with a `use` item. Symbols may use other symbols, up to 4 deep, never themselves.")

schema = {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "$id": "https://bowel.dev/skins/schema.json",
    "title": "Bowel skin pack (skin.json)",
    "description": "A skin is data, not code: a folder skins/<id>/ holding this file and the images it names. The app draws it, on the desktop and on phones, with one engine. The full contract is docs/skin-format.md; skins/AGENTS.md walks through writing one. Check with `bowel skin check <dir>`, look with `bowel skin render <dir> -o out.png`.",
    "type": "object",
    "additionalProperties": False,
    "required": ["format", "id", "version", "minApp", "names", "accent"],
    "properties": {
        "$schema": {"description": "Optional: a pointer to this schema, for editors.", "type": "string"},
        "format": {"description": "The spec's version. Engines refuse a higher one. Always 1 today.", "const": 1},
        "id": {"description": "The pack's id: [a-z0-9-], 2-32 characters, equal to its folder's name. It never changes once published.", "type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]$"},
        "version": {"description": "The pack's own semantic version (1.2.0). The gallery offers an update when it rises.", "type": "string", "pattern": "^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$"},
        "minApp": {"description": "The oldest Bowel version that draws this pack right. An older app shows it in the gallery but won't install it.", "type": "string", "pattern": "^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)$"},
        "author": {"description": "Who made it: a name or a GitHub handle.", "type": "string", "maxLength": 80},
        "license": {"description": "An SPDX license id for the pack and its images (MIT, CC-BY-4.0, …).", "type": "string", "maxLength": 40},
        "names": {**R("text"), "description": "The pack's name in each language. zh and en are required.", "required": ["zh", "en"]},
        "notes": {**R("text"), "description": "One line saying what the pack looks like, in each language."},
        "tags": {"description": "Short lowercase words for the gallery's filters: seasonal, warm, cool, dark, animated, quiet, retro, …", "type": "array", "items": {"type": "string", "pattern": "^[a-z0-9-]{1,24}$"}, "uniqueItems": True, "maxItems": 8},
        "accent": {"description": "The theme color picking the skin sets, \"#RRGGBB\".", "type": "string", "pattern": "^#[0-9a-fA-F]{6}$"},
        "motion": obj({"twinkle": {"description": "Milliseconds per twinkle step.", "type": "integer", "minimum": 100, "maximum": 10000}}, desc="How fast things move."),
        "look": obj({
            "font": {**R("face"), "description": "The text face: a preset or a family list."},
            "display": {**R("face"), "description": "Big type's face."},
            "label": {"description": "The face of short Latin labels; null is font.", "anyOf": [{"type": "null"}, R("face")]},
            "round": {"description": "Multiplies every corner radius; 0 is square.", "type": "number", "minimum": 0, "maximum": 2},
            "caps": {"description": "Short Latin labels in capitals.", "type": "boolean"},
            "pick": {"description": "How a chosen item shows: \"\" filled, \"bracket\", \"block\".", "enum": ["", "bracket", "block"]},
            "tags": {"description": "Small tags: \"\" tinted, \"solid\", \"outline\".", "enum": ["", "solid", "outline"]},
            "marker": {"description": "The map's exit marker: \"\" ring, \"box\", \"cross\".", "enum": ["", "box", "cross"]},
            "console": {"description": "A terminal's manners (square switch, gray icons, …).", "type": "boolean"},
        }, desc="Faces, corners and manners: the same in light and dark."),
        "colors": {"description": "The skin's own named colors, used as \"$name\". Names must not clash with palette tokens.",
                   "type": "object",
                   "propertyNames": {"pattern": "^[a-zA-Z][a-zA-Z0-9_-]*$", "not": {"enum": list(palette_tokens) + ["route", "glow", "accent", "onAccent", "accentLine", "param", "radius", "w", "h"]}},
                   "additionalProperties": {"anyOf": [R("colorString"), themed(R("colorString"), "color")]}},
        "light": {**R("palette"), "description": "The light palette. Leave out for a dark-only skin."},
        "dark": {**R("palette"), "description": "The dark palette. Leave out for a light-only skin."},
        "symbols": {"description": "Reusable drawings, by name.", "type": "object", "propertyNames": {"pattern": "^[a-zA-Z][a-zA-Z0-9_-]*$"}, "additionalProperties": R("symbol")},
        "surfaces": obj({
            "window": {**R("surface"), "description": "The whole window, under the content."},
            "card": {**R("surface"), "description": "Settings' skin card and other small previews of the texture. Default: window's."},
            "map": {**R("surface"), "description": "The map's ground: over land, under routes. Not drawn in a map smaller than minSize."},
        }, desc="What is drawn over whole areas."),
        "adorn": obj({
            "room": {"description": "DIPs adornments may rise above their control (at most 8).", "type": "number", "minimum": 0, "maximum": 8},
            "tab-track": {**R("items"), "description": "The title bar's track of page tabs. $radius is p.r(10)."},
            "status-pill": {**R("items"), "description": "The title bar's status pill (a capsule)."},
            "round-button": {**R("items"), "description": "Every round button (a capsule)."},
            "primary-button": {**R("items"), "description": "The primary round button, drawn after round-button's items."},
            "tab-bar": {**R("items"), "description": "The Flutter app's bottom tab bar, which the Go app does not have. $radius is 0. A pack that uses it sets minApp to the release that ships it."},
            "cell": {**R("items"), "description": "Under the content of each cell of the board; when.cell tells them apart."},
            "button": {**R("items"), "description": "A button's whole face, in place of the app's fill and border; when.on is the primary one."},
            "picked": {**R("items"), "description": "The mark of a chosen tab, segment or mode, in place of the brackets; needs look.pick \"bracket\"."},
            "exit": {**R("items"), "description": "The box round the exit's name, in place of the brackets; needs look.pick \"bracket\"."},
            "pill": {**R("items"), "description": "The status pill's whole face, in place of the app's; when.on is something needing attention."},
            "switch-track": {**R("items"), "description": "A switch's track, in place of the app's; when.on is on."},
            "switch-knob": {**R("items"), "description": "A switch's knob, in a square as tall as the track, at the end it is on; when.on is on."},
        }, desc="What is drawn on certain controls. Items draw in the control's box; $radius, $w and $h are its corner radius and size."),
    },
    "anyOf": [{"required": ["light"]}, {"required": ["dark"]}],
    "$defs": defs,
}

def fill(v):
    if isinstance(v, dict):
        props = v.get("properties")
        if isinstance(props, dict):
            for k, p in props.items():
                if isinstance(p, dict) and "description" not in p:
                    if k == "light":
                        p["description"] = "The value used with the light palette."
                    elif k == "dark":
                        p["description"] = "The value used with the dark palette."
                    elif "$ref" in p:
                        p["description"] = defs[p["$ref"].split("/")[-1]]["description"]
                    elif "type" in p and p.get("type") == "object" and "properties" in p:
                        pass
        for c in v.values(): fill(c)
    elif isinstance(v, list):
        for c in v: fill(c)
fill(schema)
json.dump(schema, sys.stdout, ensure_ascii=False, indent=2)
print()
