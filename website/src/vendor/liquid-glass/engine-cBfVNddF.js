// src/liquid/atlas.ts
var apple = /Mac|iPhone|iPad/.test(navigator.platform);
var fallback = "\"Segoe UI\", system-ui, sans-serif";
var eased = (floor, lift) => (size) => floor + lift * Math.exp(-.1745 * size);
var typefaces = [
	apple ? {
		id: "system",
		name: "SF Pro",
		text: "-apple-system, system-ui, sans-serif",
		display: "-apple-system, system-ui, sans-serif",
		tracking: () => 0
	} : {
		id: "system",
		name: "Inter",
		text: `"Inter Text", ${fallback}`,
		display: `"Inter Display", ${fallback}`,
		tracking: (size) => size >= DISPLAY ? -.014 : eased(-.0223, .185)(size)
	},
	{
		id: "geist",
		name: "Geist",
		text: `"Geist", ${fallback}`,
		display: `"Geist", ${fallback}`,
		tracking: eased(-.03, .26)
	},
	{
		id: "soft",
		name: "SN Pro",
		text: `"SN Pro", ${fallback}`,
		display: `"SN Pro", ${fallback}`,
		tracking: eased(-.014, .16)
	}
];
var DISPLAY = 22;
var customIcons = {
	flashlight: { path: "M7.4 2h9.2a1 1 0 0 1 1 1v1.5H6.4V3a1 1 0 0 1 1-1ZM6.4 6h11.2c0 3.1-2.5 3.9-2.5 6.3v8.1A1.6 1.6 0 0 1 13.5 22h-3a1.6 1.6 0 0 1-1.6-1.6v-8.1C8.900 9.900 6.400 9.100 6.400 6ZM12 11.600a1.200 1.200 0 0 0-1.200 1.200v1.700a1.200 1.200 0 0 0 2.400 0v-1.700A1.200 1.200 0 0 0 12 11.600Z" },
	bluetooth: {
		path: "M6.800 7.600 17 16.300 12 20.800V3.200L17 7.700 6.800 16.400",
		stroke: 1.9
	}
};
var Atlas = class {
	renderer;
	texture;
	version = 0;
	size = 2048;
	scale = 1;
	x = 0;
	y = 0;
	row = 0;
	glyphs = /* @__PURE__ */ new Map();
	faces = /* @__PURE__ */ new Map();
	canvas = document.createElement("canvas");
	ctx;
	dirty = null;
	caps = /* @__PURE__ */ new Map();
	face = typefaces[0];
	constructor(renderer) {
		this.renderer = renderer;
		this.ctx = this.canvas.getContext("2d", { willReadFrequently: true });
		this.reset(1);
	}
	reset(scale) {
		this.scale = scale;
		this.size = scale > 1.6 ? 4096 : 2048;
		this.glyphs.clear();
		this.x = this.y = this.row = 0;
		if (this.texture) this.renderer.atlasDrop(this.texture);
		this.texture = void 0;
		this.dirty = null;
		this.version++;
	}
	shelf(key) {
		let m = this.glyphs.get(key);
		if (!m) this.glyphs.set(key, m = /* @__PURE__ */ new Map());
		return m;
	}
	store(key, name, w, h, g) {
		this.texture ??= this.renderer.atlasTexture(this.size);
		this.renderer.atlasWrite(this.texture, this.x, this.y, this.canvas);
		const x1 = this.x + w;
		const y1 = this.y + h;
		const d = this.dirty;
		this.dirty = d ? [
			Math.min(d[0], this.x),
			Math.min(d[1], this.y),
			Math.max(d[2], x1),
			Math.max(d[3], y1)
		] : [
			this.x,
			this.y,
			x1,
			y1
		];
		const glyph = {
			uv: [
				this.x / this.size,
				this.y / this.size,
				x1 / this.size,
				y1 / this.size
			],
			...g
		};
		this.x += w;
		this.row = Math.max(this.row, h);
		this.shelf(key).set(name, glyph);
		return glyph;
	}
	get cap() {
		let v = this.caps.get(this.face);
		if (!v) {
			this.ctx.font = `500 200px ${this.face.text}`;
			this.ctx.letterSpacing = "0px";
			v = this.ctx.measureText("H").actualBoundingBoxAscent / 200;
			this.caps.set(this.face, v);
		}
		return v;
	}
	font(size, weight, italic = false, px = size) {
		return `${italic ? "italic " : ""}${weight} ${px}px ${size >= DISPLAY ? this.face.display : this.face.text}`;
	}
	raster(key, font, tracking, str, bolder = 0) {
		const s = this.scale;
		const c = this.ctx;
		c.font = font;
		c.letterSpacing = `${tracking}px`;
		const m = c.measureText(str);
		const pad = 10;
		const left = Math.ceil(m.actualBoundingBoxLeft) + pad;
		const right = Math.ceil(m.actualBoundingBoxRight) + pad;
		const up = Math.ceil(m.actualBoundingBoxAscent) + pad;
		const down = Math.ceil(m.actualBoundingBoxDescent) + pad;
		const w = Math.max(left + right, 2);
		const h = Math.max(up + down, 2);
		if (this.x + w > this.size) {
			this.x = 0;
			this.y += this.row;
			this.row = 0;
		}
		if (this.y + h > this.size) {
			this.reset(s);
			return this.raster(key, font, tracking, str, bolder);
		}
		this.canvas.width = w;
		this.canvas.height = h;
		c.font = font;
		c.letterSpacing = `${tracking}px`;
		c.fillStyle = "#fff";
		c.textBaseline = "alphabetic";
		c.fillText(str, left, up);
		if (bolder) {
			c.strokeStyle = "#fff";
			c.lineJoin = "round";
			c.lineWidth = bolder;
			c.strokeText(str, left, up);
		}
		return this.store(key, str, w, h, {
			w: w / s,
			h: h / s,
			cx: (w / 2 - left) / s,
			cy: (h / 2 - up) / s,
			advance: (m.width - tracking) / s
		});
	}
	text(str, size, weight, italic = false) {
		let face = this.faces.get(this.face);
		if (face === void 0) this.faces.set(this.face, face = this.faces.size);
		const key = ((Math.round(size * 64) * 1024 + weight) * 2 + (italic ? 1 : 0)) * 16 + face;
		const hit = this.glyphs.get(key)?.get(str);
		if (hit) return hit;
		const px = size * this.scale;
		return this.raster(key, this.font(size, weight, italic, px), px * this.face.tracking(size), str);
	}
	place(key, name, w, h, draw) {
		if (this.x + w > this.size) {
			this.x = 0;
			this.y += this.row;
			this.row = 0;
		}
		if (this.y + h > this.size) this.reset(this.scale);
		this.canvas.width = w;
		this.canvas.height = h;
		draw(this.ctx);
		return this.store(key, name, w, h, {
			w: w / this.scale,
			h: h / this.scale,
			cx: 0,
			cy: 0,
			advance: w / this.scale
		});
	}
	icon(name, size, weight = -1) {
		const key = -1 - (Math.round(size * 64) * 1024 + Math.round((weight + 1) * 100));
		const hit = this.glyphs.get(key)?.get(name);
		if (hit) return hit;
		const custom = customIcons[name];
		if (custom) {
			const px = Math.ceil(size * this.scale) + 20;
			return this.place(key, name, px, px, (c) => {
				const k = size * this.scale / 24;
				c.setTransform(k, 0, 0, k, 10, 10);
				const path = new Path2D(custom.path);
				if (custom.stroke) {
					c.lineWidth = custom.stroke;
					c.lineCap = c.lineJoin = "round";
					c.strokeStyle = "#fff";
					c.stroke(path);
				} else {
					c.fillStyle = "#fff";
					c.fill(path, "evenodd");
				}
				c.setTransform(1, 0, 0, 1, 0, 0);
			});
		}
		const bold = weight >= 0 ? weight : name.endsWith("_fill") ? 0 : .55;
		return this.raster(key, `400 ${size * this.scale}px "Framework7 Icons"`, 0, name, bold * size * this.scale / 24);
	}
	commit() {
		if (!this.dirty) return;
		this.renderer.atlasMips(this.texture, this.size, ...this.dirty);
		this.dirty = null;
	}
};
// src/liquid/gl/shaders.ts
var QUAD_VS = `#version 300 es
layout(location = 0) in vec2 a;
uniform vec4 uBox;
uniform vec2 uView;
out vec2 vP;
void main() {
  vP = mix(uBox.xy, uBox.zw, a);
  gl_Position = vec4(vP / uView * 2.0 - 1.0, 0.0, 1.0);
}`;
var PRIM_VS = `#version 300 es
layout(location = 0) in vec2 a;
layout(location = 1) in vec4 i0;
layout(location = 2) in vec4 i1;
layout(location = 3) in vec4 i2;
layout(location = 4) in vec4 i3;
layout(location = 5) in vec4 i4;
layout(location = 6) in vec4 i5;
layout(location = 7) in vec4 i6;
layout(location = 8) in vec4 i7;
layout(location = 9) in vec4 i8;
uniform vec2 uView;
uniform float uS;
out vec2 vP;
flat out vec4 v0;
flat out vec4 v1;
flat out vec4 v2;
flat out vec4 v3;
flat out vec4 v4;
flat out vec4 v5;
flat out vec4 v6;
flat out vec4 v7;
flat out vec4 v8;
void main() {
  v0 = i0;
  v1 = i1;
  v2 = i2;
  v3 = i3;
  v4 = i4;
  v5 = i5;
  v6 = i6;
  v7 = i7;
  v8 = i8;
  vP = (i0.xy + (a * 2.0 - 1.0) * (i0.zw + i8.w)) * uS;
  gl_Position = vec4(vP / uView * 2.0 - 1.0, 0.0, 1.0);
}`;
var GLASS_VS = `#version 300 es
layout(location = 0) in vec2 a;
layout(location = 1) in vec4 i0;
layout(location = 2) in vec4 i1;
layout(location = 3) in vec4 i2;
layout(location = 4) in vec4 i3;
layout(location = 5) in vec4 i4;
layout(location = 6) in vec4 i5;
layout(location = 7) in vec4 i6;
layout(location = 8) in vec4 i7;
layout(location = 9) in vec4 i8;
layout(location = 10) in vec4 i9;
layout(location = 11) in vec4 i10;
layout(location = 12) in vec4 i11;
uniform vec2 uView;
uniform float uS;
out vec2 vP;
flat out vec4 v0;
flat out vec4 v1;
flat out vec4 v2;
flat out vec4 v3;
flat out vec4 v4;
flat out vec4 v5;
flat out vec4 v6;
flat out vec4 v7;
flat out vec4 v8;
flat out vec4 v9;
flat out vec4 v10;
flat out vec4 v11;
void main() {
  v0 = i0;
  v1 = i1;
  v2 = i2;
  v3 = i3;
  v4 = i4;
  v5 = i5;
  v6 = i6;
  v7 = i7;
  v8 = i8;
  v9 = i9;
  v10 = i10;
  v11 = i11;
  float pad = (i8.x > 0.001 ? i8.y + abs(i8.z) : 0.0) + i1.z * 0.3 + 2.0;
  vP = (i0.xy + (a * 2.0 - 1.0) * (i0.zw + pad)) * uS;
  gl_Position = vec4(vP / uView * 2.0 - 1.0, 0.0, 1.0);
}`;
var RRECT = `
vec3 rrect(vec2 q, vec2 h, vec2 c) {
  vec2 s = vec2(q.x < 0.0 ? -1.0 : 1.0, q.y < 0.0 ? -1.0 : 1.0);
  q = abs(q) - h;
  vec2 r = vec2(c.x);
  if (c.x >= min(h.x, h.y) - 1e-3) r = min(h, vec2(1.08 * c.x));
  vec2 k = q / r + 1.0;
  if (k.x > 0.0 && k.y > 0.0) {
    float n = c.y;
    float l = pow(pow(k.x, n) + pow(k.y, n), 1.0 / n);
    vec2 g = pow(k / l, vec2(n - 1.0)) / r;
    float m = max(length(g), 1e-5);
    return vec3((l - 1.0) / m, s * g / m);
  }
  if (q.x > q.y) return vec3(q.x, s.x, 0.0);
  return vec3(q.y, 0.0, s.y);
}`;
var PYRAMID = `
const vec3 LW = vec3(0.2126, 0.7152, 0.0722);
vec3 bicubic(vec2 uv, float lod) {
  vec2 size = vec2(textureSize(uBack, int(lod)));
  vec2 t = uv * size - 0.5;
  vec2 f = fract(t);
  t -= f;
  vec2 f2 = f * f;
  vec2 f3 = f2 * f;
  vec2 w0 = (1.0 - f) * (1.0 - f) * (1.0 - f) / 6.0;
  vec2 w1 = (4.0 - 6.0 * f2 + 3.0 * f3) / 6.0;
  vec2 w3 = f3 / 6.0;
  vec2 w2 = 1.0 - w0 - w1 - w3;
  vec2 s0 = w0 + w1;
  vec2 s1 = w2 + w3;
  vec2 p0 = (t - 0.5 + w1 / s0) / size;
  vec2 p1 = (t + 1.5 + w3 / s1) / size;
  return (textureLod(uBack, vec2(p0.x, p0.y), lod).rgb * s0.x + textureLod(uBack, vec2(p1.x, p0.y), lod).rgb * s1.x) * s0.y
       + (textureLod(uBack, vec2(p0.x, p1.y), lod).rgb * s0.x + textureLod(uBack, vec2(p1.x, p1.y), lod).rgb * s1.x) * s1.y;
}
vec3 backdrop(vec2 px, float sigma) {
  vec2 uv = px / uBackSize;
  if (sigma < 0.3) return textureLod(uBack, uv, 0.0).rgb;
  float lod = clamp(log2(sigma / 0.764), 0.0, uMaxLod);
  float lo = floor(lod);
  vec3 c = bicubic(uv, lo);
  if (lod - lo > 0.01) c = mix(c, bicubic(uv, lo + 1.0), lod - lo);
  if (sigma < 0.8) c = mix(textureLod(uBack, uv, 0.0).rgb, c, (sigma - 0.3) / 0.5);
  return c;
}
vec3 vibrant(vec3 c) {
  float l = dot(c, LW);
  return clamp(1.45 * l + 3.0 * (c - l) + 0.05, 0.0, 1.0);
}`;
var GLASS_FS = (shape, fancy) => `#version 300 es
#define SHAPE ${shape}
#define FANCY ${fancy ? 1 : 0}
precision highp float;
precision highp int;
in vec2 vP;
flat in vec4 v0;
flat in vec4 v1;
flat in vec4 v2;
flat in vec4 v3;
flat in vec4 v4;
flat in vec4 v5;
flat in vec4 v6;
flat in vec4 v7;
flat in vec4 v8;
flat in vec4 v9;
flat in vec4 v10;
flat in vec4 v11;
out vec4 o;
uniform sampler2D uBack;
uniform vec2 uBackSize;
uniform float uMaxLod;
uniform float uS;
uniform vec2 uLight;
#define uBounds v0
#define uSmooth v1.z
#define uInnerOuter v2
#define uBlur v3.x
#define uDispersion v3.y
#define uZoom v3.z
#define uOval v3.w
#define uFace v4.xyz
#define uBleed v4.w
#define uTint v5
#define uFill v6
#define uRim v7
#define uShade v7.z
#define uShadow v8
#define uGlow v9
#define uEnergy v10.x
#define uInnerShadow v10.y
#define uOpacity v10.z
#define uGloss v11.xyz
#if SHAPE == 1
uniform highp sampler2D uShapes;
vec4 shape(int i) {
  return texelFetch(uShapes, ivec2(i & 255, i >> 8), 0);
}
#endif
#if SHAPE == 2
uniform sampler2D uSdf;
#endif
${RRECT}
${PYRAMID}
float heat = 1.0;
vec3 field(vec2 p) {
#if SHAPE == 2
  vec2 size = uBounds.zw * 2.0;
  vec2 uv = (p - uBounds.xy) / size + 0.5;
  vec2 cl = clamp(uv, 0.0, 1.0);
  float extra = length((uv - cl) * size);
  vec2 e = 1.2 / size;
  float d = textureLod(uSdf, cl, 0.0).r + extra;
  vec2 g = vec2(textureLod(uSdf, cl + vec2(e.x, 0.0), 0.0).r - textureLod(uSdf, cl - vec2(e.x, 0.0), 0.0).r,
                textureLod(uSdf, cl + vec2(0.0, e.y), 0.0).r - textureLod(uSdf, cl - vec2(0.0, e.y), 0.0).r);
  return vec3(d, g / 2.4);
#elif SHAPE == 1
  int base = int(v10.w + 0.5) * 2;
  int count = int(v1.w + 0.5);
  vec4 r = shape(base);
  vec4 s = shape(base + 1);
  vec3 a = rrect(p - r.xy, r.zw, s.xy);
  heat = s.z;
  for (int i = 1; i < count; i++) {
    r = shape(base + i * 2);
    s = shape(base + i * 2 + 1);
    vec3 b = rrect(p - r.xy, r.zw, s.xy);
    float h = max(uSmooth - abs(a.x - b.x), 0.0) / max(uSmooth, 1e-3);
    float m = h * h * uSmooth * 0.25;
    float w = 0.5 * h;
    heat = a.x < b.x ? mix(heat, s.z, w) : mix(s.z, heat, w);
    a = a.x < b.x ? vec3(a.x - m, mix(a.yz, b.yz, w)) : vec3(b.x - m, mix(b.yz, a.yz, w));
  }
  return a;
#else
  return rrect(p - uBounds.xy, uBounds.zw, v1.xy);
#endif
}
float hash(vec2 p) {
  vec3 q = fract(vec3(p.xyx) * 0.1031);
  q += dot(q, q.yzx + 33.33);
  return fract((q.x + q.y) * q.z);
}
float circleMap(float e) {
  return 1.0 - sqrt(max(1.0 - e * e, 0.0));
}
void main() {
  vec2 p = vP / uS;
  vec3 f = field(p);
  float power = uEnergy * heat;
  float d = f.x;
  float cov = clamp(0.5 - d * uS, 0.0, 1.0);
  vec4 res = vec4(0.0);
  if (cov < 1.0 && uShadow.x > 0.001) {
    float hue = min(uTint.a * 1.12, 1.0);
    float ds = field(p - vec2(0.0, uShadow.z)).x;
    float m = (1.0 - smoothstep(-uShadow.y, uShadow.y, ds)) * (1.0 - uShadow.w * (1.0 - hue) * exp(-max(d, 0.0) / 5.7) * pow(max(f.z, 0.0) + 1e-4, 1.2));
    if (m > 0.001) {
      vec3 sc = bicubic(vP / uBackSize, clamp(ceil(log2(14.0 * uS / 0.764)), 0.0, uMaxLod));
      sc = mix(max(sc - 0.5, 0.0), uTint.rgb, hue);
      res = vec4(sc, 1.0) * m * uShadow.x * (1.0 + 0.85 * hue) * uOpacity;
    }
  }
  if (cov > 0.0) {
    float gl = length(f.yz);
    vec2 n = gl > 1e-3 ? f.yz / gl : vec2(0.0);
    vec2 rel = p - uBounds.xy;
    float depth = max(-d, 0.0);
    vec2 base = p;
#if FANCY
    base = uBounds.xy + rel * uZoom;
#endif
    vec2 seen = p;
    vec3 c = vec3(0.0);
    float reach = max(uInnerOuter.y, uInnerOuter.w);
    if (uFill.a >= 1.0) {
    } else if (depth >= reach) {
      c = backdrop(base * uS, uBlur * uS * mix(1.0, 0.5, smoothstep(-25.0, -1.0, d)));
    } else {
      vec2 g = n;
      if (uOval > 0.0) {
        vec2 ov = rel / (uBounds.zw * uBounds.zw);
        float ol = length(ov);
        if (ol > 1e-6) {
          g = mix(n, ov / ol, uOval);
          g /= max(length(g), 1e-3);
        }
      }
      g *= min(gl * 1.4, 1.0);
      float e = 1.0 - clamp(depth / max(uInnerOuter.y, 0.01), 0.0, 1.0);
      float e2 = 1.0 - clamp(depth / max(uInnerOuter.w, 0.01), 0.0, 1.0);
      float disp = mix(uInnerOuter.x * circleMap(e), uInnerOuter.z * circleMap(e2), step(0.001, uInnerOuter.w) * smoothstep(-1.0, -0.5, d));
      seen = p + g * disp;
      float stretch = abs(1.0 + uInnerOuter.x / max(uInnerOuter.y, 0.01) * e / sqrt(max(1.0 - e * e, 0.02)));
      float sigma = max(uBlur * uS * mix(1.0, 0.5, smoothstep(-25.0, -1.0, d)), min(0.28 * (stretch - 1.0), 3.0));
#if FANCY
      if (uDispersion > 0.001 && abs(disp) * uDispersion * uS > 0.4) {
        vec3 sum = vec3(0.0);
        vec3 wsum = vec3(0.0);
        for (int i = 0; i < 8; i++) {
          float t = (float(i) + 0.5) / 8.0;
          float k = 1.0 + uDispersion * (t * 2.0 - 1.0);
          vec3 w = vec3(max(0.0, 1.0 - 2.0 * t), 1.0 - abs(2.0 * t - 1.0), max(0.0, 2.0 * t - 1.0));
          sum += backdrop((base + g * disp * k) * uS, max(sigma, 0.0)) * w;
          wsum += w;
        }
        c = sum / wsum;
      } else
#endif
      c = backdrop((base + g * disp) * uS, sigma);
    }
    if (uBleed > 0.001 && uFill.a < 1.0) {
      float b = 1.0 - clamp(depth / 17.5, 0.0, 1.0);
      if (uBleed * b * b > 0.001) c = mix(c, backdrop((p + n * 17.5 * b) * uS, 24.0 * uS), uBleed * b * b);
    }
    float l = dot(c, LW);
    float tone = dot(c, vec3(0.266, 0.751, -0.017));
    vec3 face = mix(uFace.x, uFace.y, tone) + uFace.z * (c - tone);
    if (uTint.a > 0.001) {
      float mean = dot(backdrop(uBounds.xy * uS, 24.0 * uS), LW);
      face = mix(face, uTint.rgb + 0.42 * (l - mean), min(uTint.a * 1.12, 1.0));
    }
    if (uShade > 0.001 && depth < 20.0) face *= 1.0 - uShade * smoothstep(-15.0, -0.3, field(seen - vec2(0.0, 4.6)).x);
    face = mix(face, uFill.rgb, uFill.a);
#if FANCY
    if (uInnerShadow > 0.001 && depth < 10.0) {
      float dn = field(p - vec2(0.0, 2.5)).x;
      float dw = field(p + vec2(0.0, 1.5)).x;
      face *= 1.0 - uInnerShadow * (0.75 * smoothstep(-7.0, 1.5, dn) + 0.35 * smoothstep(-5.0, 1.0, dw));
    }
#endif
    float glow = power * (0.62 + 0.75 * rel.y * rel.y / (uBounds.w * uBounds.w));
    if (uGlow.z > 0.0) {
      vec2 gd = p - uGlow.xy;
      glow += uGlow.z * heat * exp(-dot(gd, gd) / (uGlow.w * uGlow.w));
    }
    face = 1.0 - (1.0 - clamp(face, 0.0, 1.0)) * (1.0 - clamp(glow, 0.0, 1.0));
    float ca = dot(n, uLight);
    float line = max(1.0 - depth, 0.0);
    if (depth < 5.0) face += 0.05 * exp(-depth * depth / 2.4) * smoothstep(0.86, 0.95, min(face.r, min(face.g, face.b)));
    float wrap = mix(0.42, 1.0, smoothstep(0.12, 0.95, abs(dot(rel / max(uBounds.zw, vec2(1.0)), uLight))));
    if (line > 0.0) face += line * uRim.x * wrap * (0.2 + 0.95 * pow(abs(ca) + 1e-4, 1.3));
    if (uRim.w > 0.001 && depth < 9.0) face += uRim.w * wrap * exp(-depth / 1.8) * abs(ca);
    if (uRim.y > 0.001 && depth < max(uGloss.y * 6.0 * step(0.0001, uGloss.x), 22.0)) {
      float tight = pow(max(ca, 0.0), 7.0) + 0.62 * pow(max(-ca, 0.0), 7.0);
      float sheen = (0.72 * line + 0.10 * exp(-depth / 3.2)) * tight;
#if FANCY
      float lobe = pow(max(ca, 0.0), 4.0) + 0.4 * pow(max(-ca, 0.0), 4.0);
      sheen += uGloss.x * smoothstep(0.0, 0.8, gl) * lobe * exp(-depth / uGloss.y);
#endif
      face = 1.0 - (1.0 - face) * (1.0 - clamp(sheen * uRim.y, 0.0, 1.0));
#if FANCY
      if (uGloss.z > 0.001) {
        float run = (p.x * 0.8 + p.y * 0.5) * 0.05;
        vec3 hue = 0.5 + 0.5 * cos(run + vec3(0.0, 2.1, 4.2));
        float gate = smoothstep(0.6, 1.0, n.y) * pow(0.5 + 0.5 * sin(p.x * 0.013 + n.y * 1.6), 3.0);
        face += (hue - 0.45) * exp(-depth / 1.6) * gate * uGloss.z;
      }
#endif
    }
    face += (hash(vP) - 0.5) / 255.0;
    float a = cov * uOpacity;
    res = vec4(clamp(face, 0.0, 1.0) * a, a) + res * (1.0 - a);
  }
  o = res;
}`;
var LENS_FS = `#version 300 es
precision highp float;
precision highp int;
in vec2 vP;
flat in vec4 v0;
flat in vec4 v1;
flat in vec4 v2;
flat in vec4 v3;
flat in vec4 v4;
flat in vec4 v5;
flat in vec4 v6;
flat in vec4 v8;
flat in vec4 v10;
flat in vec4 v11;
out vec4 o;
uniform sampler2D uBack;
uniform vec2 uBackSize;
uniform float uMaxLod;
uniform float uS;
#define uBounds v0
#define uEdge v2.xy
#define uBulge v2.zw
#define uDispersion v3.y
#define uZoom v3.z
#define uFace v4.xyz
#define uTint v5
#define uFill v6
#define uShadow v8
#define uInnerShadow v10.y
#define uOpacity v10.z
#define uStretch v10.w
#define uBezel v11.w
${RRECT}
${PYRAMID}
const vec2 SHADE = vec2(-0.5, -0.866);
vec3 field(vec2 q) {
  vec2 k = vec2(1.0 + uStretch, 1.0 - uStretch);
  vec3 f = rrect(q / k, uBounds.zw / k, v1.xy);
  vec2 g = f.yz / k;
  float l = max(length(g), 1e-4);
  return vec3(f.x / l, g / l);
}
void main() {
  vec2 p = vP / uS;
  vec2 rel = p - uBounds.xy;
  vec3 f = field(rel);
  float d = f.x;
  vec2 n = f.yz;
  float rim = 0.8 * uBezel;
  float cov = clamp(0.5 - d * uS, 0.0, 1.0);
  float body = clamp(0.5 - (d + rim) * uS, 0.0, 1.0);
  float dir = dot(n, SHADE);
  vec4 res = vec4(0.0);
  if (body < 1.0) {
    float m = 1.0 - smoothstep(-uShadow.y, uShadow.y, field(rel - vec2(0.0, uShadow.z)).x);
    float a = m * uShadow.x * uOpacity;
    res = vec4(uTint.rgb * a, a);
    float ring = cov * uBezel * uOpacity * max(0.08 + 0.09 * dir, 0.0);
    res = vec4(vec3(0.0, 0.25, 0.05) * ring, ring) + res * (1.0 - ring);
  }
  if (body > 0.0) {
    float depth = max(-d - rim, 0.0);
    float e = 1.0 - clamp(depth / max(uEdge.y, 0.01), 0.0, 1.0);
    float x = clamp(depth / max(uBulge.y * (min(uBounds.z, uBounds.w) - rim), 0.01), 0.0, 1.0);
    float disp = uBulge.x * (1.0 - x * x * x) + uEdge.x * (1.0 - sqrt(max(1.0 - e * e, 0.0)));
    float bend = abs(uEdge.x) / max(uEdge.y, 0.01) * e / sqrt(max(1.0 - e * e, 0.02));
    float sigma = min(0.28 * bend, 3.0);
    vec2 base = uBounds.xy + rel * uZoom;
    vec2 g = n;
    vec2 ov = rel / (uBounds.zw * uBounds.zw);
    float ol = length(ov);
    if (ol > 1e-6) g = normalize(mix(n, ov / ol, v3.w));
    vec3 c;
    float split = uDispersion * uEdge.x * (1.0 - sqrt(max(1.0 - e * e, 0.0)));
    if (abs(split) * uS > 0.4) {
      c.r = backdrop((base + g * (disp + split)) * uS, sigma).r;
      c.g = backdrop((base + g * disp) * uS, sigma).g;
      c.b = backdrop((base + g * (disp - split)) * uS, sigma).b;
    } else c = backdrop((base + g * disp) * uS, sigma);
    float l = dot(c, LW);
    vec3 face = clamp(mix(uFace.x, uFace.y, l) + uFace.z * (c - l), 0.0, 1.0);
    face += 0.11 * (1.0 - dot(face, LW)) * uBezel;
    float fall = 1.0 - smoothstep(-1.5, 9.0, depth);
    face = mix(face, vec3(0.93), (0.2 + 0.3 * exp(-depth * 0.6)) * max(dot(n, vec2(-0.5, 0.866)), 0.0) * fall * uBezel);
    face *= 1.0 - uInnerShadow * max(-n.y, 0.0) * fall;
    float tone = dot(face, LW);
    float dark = smoothstep(0.05, 0.7, dir);
    float lit = smoothstep(0.05, 0.6, -dir);
    float thin = (depth - 0.27) / 0.36;
    float wide = (depth - 0.36) / 0.6;
    face *= 1.0 - vec3(0.64, 0.56, 0.61) * dark * exp(-thin * thin) * uBezel * mix(0.6, 1.0, smoothstep(0.6, 0.95, tone));
    face = mix(face, vec3(1.0), lit * exp(-wide * wide) * uBezel * mix(0.6, 1.0, smoothstep(0.4, 0.9, tone)));
    face = mix(face, uFill.rgb, uFill.a);
    float a = body * uOpacity;
    res = vec4(clamp(face, 0.0, 1.0) * a, a) + res * (1.0 - a);
  }
  o = res;
}`;
var PRIM_FS = `#version 300 es
precision highp float;
precision highp int;
in vec2 vP;
flat in vec4 v0;
flat in vec4 v1;
flat in vec4 v2;
flat in vec4 v3;
flat in vec4 v4;
flat in vec4 v5;
flat in vec4 v6;
flat in vec4 v7;
flat in vec4 v8;
out vec4 o;
uniform sampler2D uAtlas;
uniform sampler2D uImage;
uniform sampler2D uBack;
uniform vec2 uBackSize;
uniform float uMaxLod;
uniform float uS;
#define uRect v0
#define uCorner v1.xy
#define uBlur v1.w
#define uUv v2
#define uColor v3
#define uColor2 v4
#define uClip v5
#define uClipCorner v6.xy
#define uRevealCorner v6.zw
#define uReveal v7
#define uRot v8.x
#define uVib v8.y
${RRECT}
${PYRAMID}
void main() {
  int mode = int(v1.z + 0.5);
  vec2 p = vP / uS;
  vec2 q = p - uRect.xy;
  float a = 1.0;
  vec4 col = uColor;
  if (mode == 1) {
    vec2 t = q;
    if (uRot != 0.0) {
      float cs = cos(uRot);
      float sn = sin(uRot);
      t = vec2(cs * q.x + sn * q.y, cs * q.y - sn * q.x);
    }
    t = t / uRect.zw * 0.5 + 0.5;
    if (uBlur > 0.02) {
      vec2 k = uBlur / (uRect.zw * 2.0);
      float lod = clamp(log2(max(uBlur * uS, 1.0)), 0.0, 4.3);
      vec4 w = vec4(0.134, 0.366, 0.366, 0.134);
      a = 0.0;
      for (int j = 0; j < 4; j++)
        for (int i = 0; i < 4; i++) {
          vec2 g = t + (vec2(i, j) - 1.5) * k;
          vec2 inb = step(vec2(0.0), g) * step(g, vec2(1.0));
          a += textureLod(uAtlas, mix(uUv.xy, uUv.zw, g), lod).r * inb.x * inb.y * w[i] * w[j];
        }
    } else {
      vec2 inb = step(vec2(0.0), t) * step(t, vec2(1.0));
      a = texture(uAtlas, mix(uUv.xy, uUv.zw, t)).r * inb.x * inb.y;
    }
  } else if (mode == 0 || mode == 5) {
    float d = rrect(q, uRect.zw, uCorner).x;
    a = uBlur > 0.02 ? 1.0 - smoothstep(-2.0 * uBlur, 2.0 * uBlur, d) : clamp(0.5 - d * uS, 0.0, 1.0);
    if (mode == 5) col = mix(uColor, uColor2, clamp(q.y / uRect.w * 0.5 + 0.5, 0.0, 1.0));
  } else if (mode == 2) {
    vec2 t = q / uRect.zw * 0.5 + 0.5;
    vec4 s = texture(uImage, mix(uUv.xy, uUv.zw, t));
    float d = rrect(q, uRect.zw, uCorner).x;
    a = clamp(0.5 - d * uS, 0.0, 1.0) * s.a;
    col = vec4(s.rgb / max(s.a, 1e-3) * uColor.rgb, uColor.a);
  } else if (mode == 3) {
    float d = rrect(q, uRect.zw, uCorner).x;
    float m = 1.0 - smoothstep(-uBlur, uBlur, d);
    a = m * m;
  } else {
    float radius = uUv.x;
    float half_ = uUv.y * 0.5;
    float sweep = uUv.z * 6.2831853;
    float ang = atan(q.x, -q.y);
    if (ang < 0.0) ang += 6.2831853;
    float d = abs(length(q) - radius) - half_;
    if (ang > sweep) {
      vec2 c0 = vec2(0.0, -radius);
      vec2 c1 = vec2(sin(sweep), -cos(sweep)) * radius;
      d = min(length(q - c0), length(q - c1)) - half_;
    }
    a = clamp(0.5 - d * uS, 0.0, 1.0);
  }
  if (uRevealCorner.y > 0.0) {
    float d = rrect(p - uReveal.xy, uReveal.zw, uRevealCorner).x;
    col = mix(col, uColor2, clamp(0.5 - d * uS * 0.5, 0.0, 1.0));
  }
  if (uVib > 0.001 && a > 0.0) {
    vec3 b = backdrop(vP, 6.0 * uS);
    col.rgb = mix(col.rgb, clamp(vibrant(b) * 1.1 + 0.25, 0.0, 1.0), uVib);
  }
  if (uClipCorner.y > 0.0) {
    float d = rrect(p - uClip.xy, uClip.zw, uClipCorner).x;
    a *= clamp(0.5 - d * uS, 0.0, 1.0);
  }
  a *= col.a;
  o = vec4(col.rgb * a, a);
}`;
var DOWN_FS = `#version 300 es
precision highp float;
uniform sampler2D uTex;
uniform vec2 uSrc;
uniform vec2 uDst;
in vec2 vP;
out vec4 o;
void main() {
  vec2 uv = vP / uDst;
  vec2 t = 1.0 / uSrc;
  vec3 c = textureLod(uTex, uv, 0.0).rgb * 0.5;
  c += textureLod(uTex, uv + t, 0.0).rgb * 0.125;
  c += textureLod(uTex, uv - t, 0.0).rgb * 0.125;
  c += textureLod(uTex, uv + vec2(t.x, -t.y), 0.0).rgb * 0.125;
  c += textureLod(uTex, uv + vec2(-t.x, t.y), 0.0).rgb * 0.125;
  o = vec4(c, 1.0);
}`;
var BOX_FS = `#version 300 es
precision highp float;
uniform sampler2D uTex;
uniform vec2 uDst;
in vec2 vP;
out vec4 o;
void main() {
  o = textureLod(uTex, vP / uDst, 0.0);
}`;
var VEIL_FS = `#version 300 es
precision highp float;
in vec2 vP;
out vec4 o;
uniform sampler2D uBack;
uniform vec2 uBackSize;
uniform float uMaxLod;
uniform float uS;
uniform vec4 uRamp;
uniform vec4 uColor;
uniform float uSat;
${PYRAMID}
void main() {
  float y = vP.y / uS;
  float t = clamp((y - uRamp.x) / (uRamp.y - uRamp.x), 0.0, 1.0);
  t = t * t * (3.0 - 2.0 * t);
  vec3 c = backdrop(vP, uRamp.z * uS * t);
  float l = dot(c, LW);
  c = mix(c, vec3(l) + (c - l) * uSat, t);
  c = mix(c, uColor.rgb, uColor.a * t);
  o = vec4(c, 1.0);
}`;
var PRESENT_FS = `#version 300 es
precision highp float;
uniform sampler2D uTex;
uniform vec2 uTexSize;
uniform vec2 uView;
in vec2 vP;
out vec4 o;
void main() {
  o = vec4(texture(uTex, vec2(vP.x, uView.y - vP.y) / uTexSize).rgb, 1.0);
}`;
var PROBE_FS = `#version 300 es
precision highp float;
uniform sampler2D uTex;
uniform vec2 uTexSize;
uniform vec2 uCell;
in vec2 vP;
out vec4 o;
void main() {
  vec2 b = floor(vP) * uCell;
  vec3 c = vec3(0.0);
  for (int i = 0; i < 4; i++)
    for (int j = 0; j < 4; j++)
      c += textureLod(uTex, (b + (vec2(i, j) + 0.5) * uCell * 0.25) / uTexSize, 0.0).rgb;
  o = vec4(c / 16.0, 1.0);
}`;
// src/liquid/gl/renderer.ts
var LODS = 5;
var LENS = 6;
var PRIM = 36;
var GLASS = 48;
var PROBE_W = 48;
var PROBE_H = 30;
var ROW = 128;
var MAX_SHAPES = 8;
var corner = [0, 0];
function cornerParams(r, w, h, out = [0, 0]) {
	const half = Math.max(Math.min(w, h) / 2, .01);
	const base = Math.max(Math.min(r, half), .01);
	if (base >= half) {
		out[0] = half;
		out[1] = 2 + 2.1 * Math.min(Math.max(w, h) / 2 / half - 1, .08);
		return out;
	}
	const extended = Math.min(base * 1.5, half);
	out[0] = extended;
	out[1] = -Math.LN2 / Math.log(1 - base / extended * .292893);
	return out;
}
var Track = class {
	stride;
	now;
	was;
	box = /* @__PURE__ */ new Float32Array(64);
	boxWas = /* @__PURE__ */ new Float32Array(64);
	count = 0;
	before = 0;
	constructor(stride) {
		this.stride = stride;
		this.now = new Float32Array(stride * 16);
		this.was = new Float32Array(stride * 16);
	}
	reserve(n) {
		const need = (this.count + n) * this.stride;
		if (need > this.now.length) {
			const next = new Float32Array(Math.max(need, this.now.length * 2));
			next.set(this.now);
			this.now = next;
		}
		if ((this.count + n) * 4 > this.box.length) {
			const next = new Float32Array(Math.max((this.count + n) * 4, this.box.length * 2));
			next.set(this.box);
			this.box = next;
		}
	}
	same(i) {
		if (i >= this.count || i >= this.before) return false;
		const a = i * this.stride;
		for (let k = a, e = a + this.stride; k < e; k++) if (this.now[k] !== this.was[k]) return false;
		return true;
	}
	swap() {
		let t = this.now;
		this.now = this.was;
		this.was = t;
		t = this.box;
		this.box = this.boxWas;
		this.boxWas = t;
		this.before = this.count;
		this.count = 0;
	}
};
var Level = class {
	z;
	prim = new Track(PRIM);
	glass = new Track(GLASS);
	images = [];
	sdfs = [];
	veils = [];
	veilKey = "";
	veilWas = "";
	vibrant = false;
	under = [];
	back = null;
	base = false;
	constructor(z) {
		this.z = z;
	}
};
var overlaps = (a, x0, y0, x1, y1) => a[0] < x1 && a[2] > x0 && a[1] < y1 && a[3] > y0;
var touches = (list, x0, y0, x1, y1) => {
	for (const r of list) if (overlaps(r, x0, y0, x1, y1)) return true;
	return false;
};
var area = (r) => (r[2] - r[0]) * (r[3] - r[1]);
var union = (a, b) => [
	Math.min(a[0], b[0]),
	Math.min(a[1], b[1]),
	Math.max(a[2], b[2]),
	Math.max(a[3], b[3])
];
function include(list, r, cap) {
	for (const q of list) if (q[0] <= r[0] && q[1] <= r[1] && q[2] >= r[2] && q[3] >= r[3]) return;
	list.push(r);
	while (list.length > cap) {
		let best = 1e400;
		let bi = 0;
		let bj = 1;
		for (let i = 0; i < list.length; i++) for (let j = i + 1; j < list.length; j++) {
			const a = list[i];
			const b = list[j];
			const cost = (Math.max(a[2], b[2]) - Math.min(a[0], b[0])) * (Math.max(a[3], b[3]) - Math.min(a[1], b[1])) - area(a) - area(b);
			if (cost < best) {
				best = cost;
				bi = i;
				bj = j;
			}
		}
		list[bi] = union(list[bi], list[bj]);
		list.splice(bj, 1);
	}
}
function compact(list, slack) {
	for (let again = true; again;) {
		again = false;
		for (let i = 0; i < list.length && !again; i++) for (let j = i + 1; j < list.length; j++) {
			const u = union(list[i], list[j]);
			if (area(u) <= (area(list[i]) + area(list[j])) * slack) {
				list[i] = u;
				list.splice(j, 1);
				again = true;
				break;
			}
		}
	}
}
function disjoint(list) {
	const out = [];
	for (const r of list) {
		let parts = [r];
		for (const q of out) {
			const next = [];
			for (const p of parts) {
				if (!overlaps(p, q[0], q[1], q[2], q[3])) {
					next.push(p);
					continue;
				}
				const y0 = Math.max(p[1], q[1]);
				const y1 = Math.min(p[3], q[3]);
				if (p[1] < y0) next.push([
					p[0],
					p[1],
					p[2],
					y0
				]);
				if (p[3] > y1) next.push([
					p[0],
					y1,
					p[2],
					p[3]
				]);
				if (p[0] < q[0]) next.push([
					p[0],
					y0,
					q[0],
					y1
				]);
				if (p[2] > q[2]) next.push([
					q[2],
					y0,
					p[2],
					y1
				]);
			}
			parts = next;
		}
		out.push(...parts);
	}
	return out;
}
var Renderer = class {
	gl;
	width = 1;
	height = 1;
	scale = 1;
	lightX = -.906;
	lightY = -.423;
	touch = {
		x: 0,
		y: 0,
		strength: 0,
		radius: 90
	};
	probe = /* @__PURE__ */ new Uint8Array(5760);
	probeReady = false;
	probeVersion = 0;
	drawCalls = 0;
	captures = 0;
	redrawn = 0;
	retain = true;
	texW = 0;
	texH = 0;
	scene;
	sceneFbo;
	backs = /* @__PURE__ */ new Map();
	pool = [];
	probeTex;
	probeFbo;
	probePbo;
	probeNext = /* @__PURE__ */ new Uint8Array(5760);
	probeSync = null;
	probeClock = -1e9;
	probeWanted = true;
	levels = /* @__PURE__ */ new Map();
	order = [];
	glassPrograms = [];
	prim;
	down;
	atlasDown;
	veil;
	present;
	probeProgram;
	quadVao;
	primVao;
	glassVao;
	primBuffer;
	glassBuffer;
	shapeTex;
	shapeRows = 0;
	primData = /* @__PURE__ */ new Float32Array(2304);
	glassData = /* @__PURE__ */ new Float32Array(1536);
	shapes = /* @__PURE__ */ new Float32Array(1024);
	shapesWas = /* @__PURE__ */ new Float32Array(1024);
	shapeCount = 0;
	frame = 0;
	stale = true;
	light = [0, 0];
	versions = /* @__PURE__ */ new WeakMap();
	atlas = null;
	blank;
	constructor(canvas) {
		const gl = canvas.getContext("webgl2", {
			alpha: false,
			antialias: false,
			depth: false,
			stencil: false,
			powerPreference: "high-performance"
		});
		if (!gl) throw new Error("WebGL2 is not available in this browser");
		this.gl = gl;
		this.prim = this.compile(PRIM_VS, PRIM_FS);
		this.down = this.compile(QUAD_VS, DOWN_FS);
		this.atlasDown = this.compile(QUAD_VS, BOX_FS);
		this.veil = this.compile(QUAD_VS, VEIL_FS);
		this.present = this.compile(QUAD_VS, PRESENT_FS);
		this.probeProgram = this.compile(QUAD_VS, PROBE_FS);
		const quad = gl.createBuffer();
		gl.bindBuffer(gl.ARRAY_BUFFER, quad);
		gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([
			0,
			0,
			1,
			0,
			0,
			1,
			1,
			1
		]), gl.STATIC_DRAW);
		const vao = (attributes) => {
			const v = gl.createVertexArray();
			gl.bindVertexArray(v);
			gl.bindBuffer(gl.ARRAY_BUFFER, quad);
			gl.enableVertexAttribArray(0);
			gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
			for (let i = 1; i <= attributes; i++) {
				gl.enableVertexAttribArray(i);
				gl.vertexAttribDivisor(i, 1);
			}
			return v;
		};
		this.quadVao = vao(0);
		this.primVao = vao(PRIM / 4);
		this.glassVao = vao(GLASS / 4);
		gl.bindVertexArray(null);
		this.primBuffer = gl.createBuffer();
		this.glassBuffer = gl.createBuffer();
		this.shapeTex = gl.createTexture();
		this.blank = gl.createTexture();
		gl.bindTexture(gl.TEXTURE_2D, this.blank);
		gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, 1, 1);
		this.probeTex = gl.createTexture();
		gl.bindTexture(gl.TEXTURE_2D, this.probeTex);
		gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, PROBE_W, PROBE_H);
		this.probeFbo = gl.createFramebuffer();
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.probeFbo);
		gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, this.probeTex, 0);
		this.probePbo = gl.createBuffer();
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, this.probePbo);
		gl.bufferData(gl.PIXEL_PACK_BUFFER, this.probe.length, gl.STREAM_READ);
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, null);
	}
	compile(vs, fs) {
		const gl = this.gl;
		const make = (type, src) => {
			const s = gl.createShader(type);
			gl.shaderSource(s, src);
			gl.compileShader(s);
			if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s) ?? "shader error");
			return s;
		};
		const handle = gl.createProgram();
		gl.attachShader(handle, make(gl.VERTEX_SHADER, vs));
		gl.attachShader(handle, make(gl.FRAGMENT_SHADER, fs));
		gl.linkProgram(handle);
		if (!gl.getProgramParameter(handle, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(handle) ?? "link error");
		const u = {};
		const count = gl.getProgramParameter(handle, gl.ACTIVE_UNIFORMS);
		for (let i = 0; i < count; i++) {
			const name = gl.getActiveUniform(handle, i).name;
			u[name] = gl.getUniformLocation(handle, name);
		}
		gl.useProgram(handle);
		for (const [name, unit] of Object.entries({
			uBack: 0,
			uTex: 0,
			uAtlas: 1,
			uImage: 2,
			uSdf: 2,
			uShapes: 3
		})) if (u[name]) gl.uniform1i(u[name], unit);
		return {
			handle,
			u
		};
	}
	glassProgram(variant) {
		let p = this.glassPrograms[variant];
		if (!p) {
			p = this.compile(GLASS_VS, variant === LENS ? LENS_FS : GLASS_FS(variant >> 1, (variant & 1) === 1));
			this.glassPrograms[variant] = p;
			this.frameUniforms(p);
		}
		return p;
	}
	warm() {
		for (let i = 0; i < 6; i++) this.glassProgram(i);
	}
	frameUniforms(p) {
		const gl = this.gl;
		gl.useProgram(p.handle);
		if (p.u.uView) gl.uniform2f(p.u.uView, this.texW, this.texH);
		if (p.u.uBackSize) gl.uniform2f(p.u.uBackSize, this.texW, this.texH);
		if (p.u.uMaxLod) gl.uniform1f(p.u.uMaxLod, LODS);
		if (p.u.uS) gl.uniform1f(p.u.uS, this.scale);
		if (p.u.uLight) gl.uniform2f(p.u.uLight, this.lightX, this.lightY);
	}
	resize(width, height, scale) {
		const rescaled = scale !== this.scale;
		this.scale = scale;
		if (width === this.width && height === this.height && !rescaled && this.scene) return;
		this.width = width;
		this.height = height;
		this.stale = true;
		this.probeWanted = true;
		const gl = this.gl;
		const tw = Math.max(width, 32);
		const th = Math.max(height, 32);
		if (tw !== this.texW || th !== this.texH || !this.scene) {
			this.texW = tw;
			this.texH = th;
			if (this.scene) {
				gl.deleteTexture(this.scene);
				gl.deleteFramebuffer(this.sceneFbo);
				for (const b of [...this.backs.values(), ...this.pool]) this.drop(b);
				this.backs.clear();
				this.pool = [];
			}
			this.scene = gl.createTexture();
			gl.bindTexture(gl.TEXTURE_2D, this.scene);
			gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, tw, th);
			this.params(gl.LINEAR, gl.LINEAR);
			this.sceneFbo = gl.createFramebuffer();
			gl.bindFramebuffer(gl.FRAMEBUFFER, this.sceneFbo);
			gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, this.scene, 0);
		}
		for (const p of [
			this.prim,
			this.veil,
			...this.glassPrograms
		]) if (p) this.frameUniforms(p);
	}
	drop(b) {
		this.gl.deleteTexture(b.texture);
		b.fbos.forEach((f) => this.gl.deleteFramebuffer(f));
	}
	createBack() {
		const gl = this.gl;
		const texture = gl.createTexture();
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, texture);
		gl.texStorage2D(gl.TEXTURE_2D, 6, gl.RGBA8, this.texW, this.texH);
		this.params(gl.LINEAR_MIPMAP_NEAREST, gl.LINEAR);
		const fbos = [];
		for (let i = 1; i <= LODS; i++) {
			const f = gl.createFramebuffer();
			gl.bindFramebuffer(gl.FRAMEBUFFER, f);
			gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, texture, i);
			fbos.push(f);
		}
		return {
			texture,
			fbos,
			valid: [],
			frame: this.frame
		};
	}
	params(min, mag) {
		const gl = this.gl;
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, min);
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, mag);
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
	}
	imageTexture(source, previous) {
		const gl = this.gl;
		const t = previous ?? gl.createTexture();
		gl.activeTexture(gl.TEXTURE2);
		gl.bindTexture(gl.TEXTURE_2D, t);
		gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
		gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, source);
		gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
		gl.generateMipmap(gl.TEXTURE_2D);
		this.params(gl.LINEAR_MIPMAP_LINEAR, gl.LINEAR);
		this.invalidate();
		return t;
	}
	floatTexture(data, w, h, previous) {
		const gl = this.gl;
		const t = previous ?? gl.createTexture();
		gl.activeTexture(gl.TEXTURE2);
		gl.bindTexture(gl.TEXTURE_2D, t);
		gl.pixelStorei(gl.UNPACK_ALIGNMENT, 4);
		gl.texImage2D(gl.TEXTURE_2D, 0, gl.R16F, w, h, 0, gl.RED, gl.FLOAT, data);
		this.params(gl.LINEAR, gl.LINEAR);
		this.versions.set(t, ((this.versions.get(t) ?? 0) + 1) % 65536);
		return t;
	}
	atlasDrop(texture) {
		this.gl.deleteTexture(texture);
		if (this.atlas === texture) this.atlas = null;
	}
	release() {
		this.gl.getExtension("WEBGL_lose_context")?.loseContext();
	}
	atlasTexture(size) {
		const gl = this.gl;
		const t = gl.createTexture();
		gl.activeTexture(gl.TEXTURE1);
		gl.bindTexture(gl.TEXTURE_2D, t);
		gl.texStorage2D(gl.TEXTURE_2D, 5, gl.R8, size, size);
		this.params(gl.LINEAR_MIPMAP_LINEAR, gl.LINEAR);
		this.atlas = t;
		this.invalidate();
		return t;
	}
	atlasWrite(texture, x, y, source) {
		const gl = this.gl;
		gl.activeTexture(gl.TEXTURE1);
		gl.bindTexture(gl.TEXTURE_2D, texture);
		gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
		gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
		gl.texSubImage2D(gl.TEXTURE_2D, 0, x, y, gl.RED, gl.UNSIGNED_BYTE, source);
		gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
	}
	atlasMips(texture, size, x0, y0, x1, y1) {
		const gl = this.gl;
		const fbo = gl.createFramebuffer();
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, texture);
		gl.bindFramebuffer(gl.FRAMEBUFFER, fbo);
		gl.disable(gl.BLEND);
		gl.disable(gl.SCISSOR_TEST);
		gl.useProgram(this.atlasDown.handle);
		gl.bindVertexArray(this.quadVao);
		for (let i = 1; i < 5; i++) {
			const s = 1 << i;
			const w = size >> i;
			gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, texture, i);
			gl.viewport(0, 0, w, w);
			gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_BASE_LEVEL, i - 1);
			gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, i - 1);
			gl.uniform2f(this.atlasDown.u.uDst, w, w);
			this.quad(this.atlasDown, Math.max(0, Math.floor(x0 / s) - 1), Math.max(0, Math.floor(y0 / s) - 1), Math.min(w, Math.ceil(x1 / s) + 1), Math.min(w, Math.ceil(y1 / s) + 1), w, w);
		}
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_BASE_LEVEL, 0);
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, 4);
		gl.deleteFramebuffer(fbo);
	}
	invalidate() {
		this.stale = true;
		this.probeWanted = true;
	}
	level(z) {
		let l = this.levels.get(z);
		if (!l) {
			l = new Level(z);
			this.levels.set(z, l);
			this.order = [...this.levels.values()].sort((a, b) => a.z - b.z);
		}
		return l;
	}
	addPrim(z, p) {
		const b = p.box;
		if (b.w <= 0 || b.h <= 0) return;
		if (p.color[3] <= .002 && !p.color2) return;
		const l = this.level(z);
		const t = l.prim;
		t.reserve(1);
		const n = t.count++;
		const d = t.now;
		const o = n * PRIM;
		d[o] = b.x;
		d[o + 1] = b.y;
		d[o + 2] = b.w / 2;
		d[o + 3] = b.h / 2;
		cornerParams(b.r, b.w, b.h, corner);
		d[o + 4] = corner[0];
		d[o + 5] = corner[1];
		d[o + 6] = p.gradient ? 5 : p.mode;
		d[o + 7] = p.blur ?? 0;
		const uv = p.uv;
		d[o + 8] = uv ? uv[0] : 0;
		d[o + 9] = uv ? uv[1] : 0;
		d[o + 10] = uv ? uv[2] : 1;
		d[o + 11] = uv ? uv[3] : 1;
		const c = p.color;
		const e = p.color2 ?? c;
		for (let i = 0; i < 4; i++) {
			d[o + 12 + i] = c[i];
			d[o + 16 + i] = e[i];
		}
		const pad = p.mode === 3 ? (p.blur ?? 0) + 1 : (p.rotate ? Math.max(b.w, b.h) * .25 : 1) + (p.blur ?? 0) * 2.2;
		let x0 = b.x - b.w / 2 - pad;
		let y0 = b.y - b.h / 2 - pad;
		let x1 = b.x + b.w / 2 + pad;
		let y1 = b.y + b.h / 2 + pad;
		const k = p.clip;
		if (k) {
			d[o + 20] = k.x;
			d[o + 21] = k.y;
			d[o + 22] = k.w / 2;
			d[o + 23] = k.h / 2;
			cornerParams(k.r, k.w, k.h, corner);
			d[o + 24] = corner[0];
			d[o + 25] = corner[1];
			x0 = Math.max(x0, k.x - k.w / 2 - 1);
			y0 = Math.max(y0, k.y - k.h / 2 - 1);
			x1 = Math.min(x1, k.x + k.w / 2 + 1);
			y1 = Math.min(y1, k.y + k.h / 2 + 1);
			if (x1 <= x0 || y1 <= y0) {
				t.count--;
				return;
			}
		} else d[o + 20] = d[o + 21] = d[o + 22] = d[o + 23] = d[o + 24] = d[o + 25] = 0;
		const r = p.reveal;
		if (r) {
			d[o + 28] = r.x;
			d[o + 29] = r.y;
			d[o + 30] = r.w / 2;
			d[o + 31] = r.h / 2;
			cornerParams(r.r, r.w, r.h, corner);
			d[o + 26] = corner[0];
			d[o + 27] = corner[1];
		} else d[o + 26] = d[o + 27] = d[o + 28] = d[o + 29] = d[o + 30] = d[o + 31] = 0;
		d[o + 32] = p.rotate ?? 0;
		d[o + 33] = p.vibrancy ?? 0;
		d[o + 34] = p.mode === 2 && p.texture ? 1 : 0;
		d[o + 35] = pad;
		if (p.vibrancy) l.vibrant = true;
		l.images[n] = p.mode === 2 ? p.texture ?? null : null;
		const s = this.scale;
		const q = n * 4;
		t.box[q] = x0 * s;
		t.box[q + 1] = y0 * s;
		t.box[q + 2] = x1 * s;
		t.box[q + 3] = y1 * s;
	}
	addGlass(z, g) {
		const m = g.material;
		if (m.opacity <= .002 || !g.shapes.length && !g.sdf) return;
		const l = this.level(z);
		const t = l.glass;
		t.reserve(1);
		const n = t.count++;
		const d = t.now;
		const o = n * GLASS;
		const count = g.sdf ? 0 : Math.min(g.shapes.length, MAX_SHAPES);
		let x0 = 1e9;
		let y0 = 1e9;
		let x1 = -1e9;
		let y1 = -1e9;
		let start = 0;
		let largest = 0;
		const stretch = count === 1 ? g.shapes[0].stretch ?? 0 : 0;
		if (g.sdf) {
			x0 = g.sdf.x - g.sdf.w / 2;
			y0 = g.sdf.y - g.sdf.h / 2;
			x1 = g.sdf.x + g.sdf.w / 2;
			y1 = g.sdf.y + g.sdf.h / 2;
			corner[0] = corner[1] = 0;
		} else {
			if (count > 1) {
				start = this.shapeCount;
				this.shapeCount += count;
				while (this.shapeCount * 8 > this.shapes.length) {
					const next = new Float32Array(this.shapes.length * 2);
					next.set(this.shapes);
					this.shapes = next;
				}
			}
			for (let i = 0; i < count; i++) {
				const b = g.shapes[i];
				const hw = Math.max(b.w / 2, .01);
				const hh = Math.max(b.h / 2, .01);
				largest = Math.max(largest, hw * hh);
				x0 = Math.min(x0, b.x - hw);
				y0 = Math.min(y0, b.y - hh);
				x1 = Math.max(x1, b.x + hw);
				y1 = Math.max(y1, b.y + hh);
				if (stretch) cornerParams(b.r, b.w / (1 + stretch), b.h / (1 - stretch), corner);
				else cornerParams(b.r, b.w, b.h, corner);
				if (count > 1) {
					const k = (start + i) * 8;
					this.shapes[k] = b.x;
					this.shapes[k + 1] = b.y;
					this.shapes[k + 2] = hw;
					this.shapes[k + 3] = hh;
					this.shapes[k + 4] = corner[0];
					this.shapes[k + 5] = corner[1];
					this.shapes[k + 6] = b.heat ?? 1;
				}
			}
		}
		const hw = (x1 - x0) / 2;
		const hh = (y1 - y0) / 2;
		const cx = (x0 + x1) / 2;
		const cy = (y0 + y1) / 2;
		d[o] = cx;
		d[o + 1] = cy;
		d[o + 2] = hw;
		d[o + 3] = hh;
		d[o + 4] = corner[0];
		d[o + 5] = corner[1];
		d[o + 6] = count > 1 ? g.smooth : 0;
		d[o + 7] = count;
		d[o + 8] = m.amount;
		d[o + 9] = m.height;
		d[o + 10] = m.outerAmount;
		d[o + 11] = m.outerHeight;
		d[o + 12] = m.blur;
		d[o + 13] = m.dispersion;
		d[o + 14] = 1 / m.zoom;
		d[o + 15] = g.sdf ? 0 : m.oval * Math.min(Math.max(largest / (hw * hh) * 5 - 4, 0), 1);
		d[o + 16] = m.black;
		d[o + 17] = m.white;
		d[o + 18] = m.chroma;
		d[o + 19] = m.bleed;
		for (let i = 0; i < 4; i++) {
			d[o + 20 + i] = m.tint[i];
			d[o + 24 + i] = m.fill[i];
		}
		d[o + 28] = m.rim;
		d[o + 29] = m.spec;
		d[o + 30] = m.shade;
		d[o + 31] = m.fringe;
		d[o + 32] = m.shadow;
		d[o + 33] = m.shadowRadius;
		d[o + 34] = m.shadowY;
		d[o + 35] = m.spill;
		const w = g.glow;
		const lit = w !== void 0 && w.strength > .002;
		d[o + 36] = lit ? w.x : 0;
		d[o + 37] = lit ? w.y : 0;
		d[o + 38] = lit ? w.strength : 0;
		d[o + 39] = lit ? w.radius : 1;
		d[o + 40] = m.energy;
		d[o + 41] = m.innerShadow;
		d[o + 42] = m.opacity;
		d[o + 43] = stretch;
		d[o + 44] = m.gloss;
		d[o + 45] = m.glossRadius;
		d[o + 46] = m.iris;
		d[o + 47] = g.sdf ? this.versions.get(g.sdf.texture) ?? 0 : count === 1 ? m.bezel : start;
		l.sdfs[n] = g.sdf?.texture ?? null;
		const s = this.scale;
		const pad = (m.shadow > .001 ? m.shadowRadius + Math.abs(m.shadowY) : 0) + d[o + 6] * .3 + 2;
		const q = n * 4;
		t.box[q] = (x0 - pad) * s;
		t.box[q + 1] = (y0 - pad) * s;
		t.box[q + 2] = (x1 + pad) * s;
		t.box[q + 3] = (y1 + pad) * s;
	}
	addVeil(z, v) {
		if (v.blur < .05 && v.color[3] < .004) return;
		const l = this.level(z);
		l.veils.push(v);
		l.veilKey += `${v.from},${v.to},${v.blur},${v.color.join()},${v.saturation};`;
	}
	mark() {
		const out = [];
		for (const l of this.order) out.push(l.z, l.prim.count, l.glass.count);
		out.push(this.shapeCount);
		return out;
	}
	tape(mark) {
		const out = [];
		for (const l of this.order) {
			let p0 = 0;
			let g0 = 0;
			for (let i = 0; i + 2 < mark.length; i += 3) if (mark[i] === l.z) {
				p0 = mark[i + 1];
				g0 = mark[i + 2];
			}
			if (l.prim.count === p0 && l.glass.count === g0) continue;
			const glass = l.glass.now.slice(g0 * GLASS, l.glass.count * GLASS);
			let first = 1e400;
			let last = 0;
			for (let i = 0; i < glass.length; i += GLASS) if (glass[i + 7] > 1) {
				first = Math.min(first, glass[i + 47]);
				last = Math.max(last, glass[i + 47] + glass[i + 7]);
			}
			out.push({
				z: l.z,
				prim: l.prim.now.slice(p0 * PRIM, l.prim.count * PRIM),
				primBox: l.prim.box.slice(p0 * 4, l.prim.count * 4),
				images: l.images.slice(p0, l.prim.count),
				glass,
				glassBox: l.glass.box.slice(g0 * 4, l.glass.count * 4),
				sdfs: l.sdfs.slice(g0, l.glass.count),
				shapes: last ? this.shapes.slice(first * 8, last * 8) : /* @__PURE__ */ new Float32Array(0),
				shapeBase: last ? first : 0,
				vibrant: this.tinged(l, p0)
			});
		}
		return out;
	}
	tinged(l, from) {
		for (let i = from; i < l.prim.count; i++) if (l.prim.now[i * PRIM + 33] > 0) return true;
		return false;
	}
	replay(tapes) {
		for (const t of tapes) {
			const l = this.level(t.z);
			const np = t.images.length;
			if (np) {
				l.prim.reserve(np);
				l.prim.now.set(t.prim, l.prim.count * PRIM);
				l.prim.box.set(t.primBox, l.prim.count * 4);
				for (let i = 0; i < np; i++) l.images[l.prim.count + i] = t.images[i];
				l.prim.count += np;
			}
			const ng = t.sdfs.length;
			if (ng) {
				l.glass.reserve(ng);
				const at = l.glass.count * GLASS;
				l.glass.now.set(t.glass, at);
				l.glass.box.set(t.glassBox, l.glass.count * 4);
				for (let i = 0; i < ng; i++) l.sdfs[l.glass.count + i] = t.sdfs[i];
				const shapes = t.shapes.length / 8;
				if (shapes) {
					while ((this.shapeCount + shapes) * 8 > this.shapes.length) {
						const next = new Float32Array(this.shapes.length * 2);
						next.set(this.shapes);
						this.shapes = next;
					}
					this.shapes.set(t.shapes, this.shapeCount * 8);
					for (let i = 0; i < ng; i++) if (t.glass[i * GLASS + 7] > 1) l.glass.now[at + i * GLASS + 47] += this.shapeCount - t.shapeBase;
					this.shapeCount += shapes;
				}
				l.glass.count += ng;
			}
			if (t.vibrant) l.vibrant = true;
		}
	}
	shine(order) {
		const w = this.touch;
		if (w.strength <= .002) return;
		const reach = w.radius * w.radius * 6.5;
		for (const l of order) {
			const d = l.glass.now;
			for (let i = 0, o = 0; i < l.glass.count; i++, o += GLASS) {
				if (d[o + 38] !== 0) continue;
				const gx = Math.max(Math.abs(w.x - d[o]) - d[o + 2], 0);
				const gy = Math.max(Math.abs(w.y - d[o + 1]) - d[o + 3], 0);
				if (gx * gx + gy * gy >= reach) continue;
				d[o + 36] = w.x;
				d[o + 37] = w.y;
				d[o + 38] = w.strength;
				d[o + 39] = w.radius;
			}
		}
	}
	sameGlass(l, i) {
		const t = l.glass;
		if (i >= t.count || i >= t.before) return false;
		const o = i * GLASS;
		for (let k = o, e = o + 47; k < e; k++) if (t.now[k] !== t.was[k]) return false;
		const count = t.now[o + 7];
		if (count > 1) {
			const a = t.now[o + 47] * 8;
			const b = t.was[o + 47] * 8;
			for (let k = 0; k < count * 8; k++) if (this.shapes[a + k] !== this.shapesWas[b + k]) return false;
			return true;
		}
		return t.now[o + 47] === t.was[o + 47];
	}
	sampled(l, i) {
		const d = l.glass.now;
		const o = i * GLASS;
		const s = this.scale;
		const side = 2 * Math.min(d[o + 2], d[o + 3]);
		const reach = Math.max(Math.abs(d[o + 10]), Math.abs(d[o + 8]) * (1 + d[o + 13]) - side, 1.5, d[o + 19] > .001 ? 17.5 : 0);
		const zoom = Math.max(d[o + 14] - 1, 0);
		const lens = d[o + 7] === 1 && d[o + 47] > 0;
		const shadow = d[o + 32] > .001 && !lens;
		const sigma = Math.max(d[o + 12], 1.6, shadow ? 14 : 0, d[o + 19] > .001 ? 24 : 0) * s;
		const lod = Math.min(Math.max(Math.ceil(Math.log2(sigma / .764)), 0), LODS);
		const pad = Math.max(reach, shadow ? d[o + 33] + Math.abs(d[o + 34]) : 0) * s + 4 * (1 << lod);
		const hw = d[o + 2] * s;
		const hh = d[o + 3] * s;
		const x = d[o] * s;
		const y = d[o + 1] * s;
		return [
			x - hw - pad - hw * zoom,
			y - hh - pad - hh * zoom,
			x + hw + pad + hw * zoom,
			y + hh + pad + hh * zoom
		];
	}
	strip(v) {
		const s = this.scale;
		return v.from > v.to ? [
			0,
			0,
			this.texW,
			v.from * s
		] : [
			0,
			v.from * s,
			this.texW,
			this.texH
		];
	}
	clip(r) {
		const x0 = Math.max(0, Math.floor(r[0]));
		const y0 = Math.max(0, Math.floor(r[1]));
		const x1 = Math.min(this.texW, Math.ceil(r[2]));
		const y1 = Math.min(this.texH, Math.ceil(r[3]));
		return x1 > x0 && y1 > y0 ? [
			x0,
			y0,
			x1,
			y1
		] : null;
	}
	quad(p, x0, y0, x1, y1, vw, vh) {
		const gl = this.gl;
		gl.uniform4f(p.u.uBox, x0, y0, x1, y1);
		gl.uniform2f(p.u.uView, vw, vh);
		gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
		this.drawCalls++;
	}
	capture(b, regions) {
		if (!regions.length) return;
		const gl = this.gl;
		this.captures++;
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, b.texture);
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.sceneFbo);
		for (const [x0, y0, x1, y1] of regions) gl.copyTexSubImage2D(gl.TEXTURE_2D, 0, x0, y0, x0, y0, x1 - x0, y1 - y0);
		gl.disable(gl.BLEND);
		gl.disable(gl.SCISSOR_TEST);
		gl.useProgram(this.down.handle);
		gl.bindVertexArray(this.quadVao);
		for (let i = 1; i <= LODS; i++) {
			const s = 1 << i;
			const w = this.texW >> i;
			const h = this.texH >> i;
			gl.bindFramebuffer(gl.FRAMEBUFFER, b.fbos[i - 1]);
			gl.viewport(0, 0, w, h);
			gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_BASE_LEVEL, i - 1);
			gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, i - 1);
			gl.uniform2f(this.down.u.uSrc, this.texW >> i - 1, this.texH >> i - 1);
			gl.uniform2f(this.down.u.uDst, w, h);
			for (const [x0, y0, x1, y1] of regions) this.quad(this.down, Math.max(0, Math.floor(x0 / s) - 2), Math.max(0, Math.floor(y0 / s) - 2), Math.min(w, Math.ceil(x1 / s) + 2), Math.min(h, Math.ceil(y1 / s) + 2), w, h);
		}
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_BASE_LEVEL, 0);
		gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, LODS);
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.sceneFbo);
		gl.viewport(0, 0, this.texW, this.texH);
		gl.enable(gl.BLEND);
		gl.enable(gl.SCISSOR_TEST);
	}
	runProbe(now) {
		const gl = this.gl;
		this.probeClock = now;
		this.probeWanted = false;
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.probeFbo);
		gl.viewport(0, 0, PROBE_W, PROBE_H);
		gl.disable(gl.BLEND);
		gl.disable(gl.SCISSOR_TEST);
		gl.useProgram(this.probeProgram.handle);
		gl.bindVertexArray(this.quadVao);
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, this.scene);
		gl.uniform2f(this.probeProgram.u.uTexSize, this.texW, this.texH);
		gl.uniform2f(this.probeProgram.u.uCell, this.width / PROBE_W, this.height / PROBE_H);
		this.quad(this.probeProgram, 0, 0, PROBE_W, PROBE_H, PROBE_W, PROBE_H);
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, this.probePbo);
		gl.readPixels(0, 0, PROBE_W, PROBE_H, gl.RGBA, gl.UNSIGNED_BYTE, 0);
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, null);
		this.probeSync = gl.fenceSync(gl.SYNC_GPU_COMMANDS_COMPLETE, 0);
		gl.flush();
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, this.blank);
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.sceneFbo);
		gl.viewport(0, 0, this.texW, this.texH);
		gl.enable(gl.BLEND);
		gl.enable(gl.SCISSOR_TEST);
	}
	readProbe() {
		const gl = this.gl;
		if (!this.probeSync) return;
		const status = gl.clientWaitSync(this.probeSync, 0, 0);
		if (status !== gl.ALREADY_SIGNALED && status !== gl.CONDITION_SATISFIED) return;
		gl.deleteSync(this.probeSync);
		this.probeSync = null;
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, this.probePbo);
		gl.getBufferSubData(gl.PIXEL_PACK_BUFFER, 0, this.probeNext);
		gl.bindBuffer(gl.PIXEL_PACK_BUFFER, null);
		let moved = !this.probeReady;
		for (let i = 0; i < this.probe.length && !moved; i++) moved = Math.abs(this.probe[i] - this.probeNext[i]) > 1;
		if (moved) {
			this.probe.set(this.probeNext);
			this.probeVersion++;
		}
		this.probeReady = true;
	}
	luma(x, y, w, h) {
		const cw = this.width / this.scale / PROBE_W;
		const ch = this.height / this.scale / PROBE_H;
		const x0 = Math.max(0, Math.min(47, Math.floor((x - w / 2) / cw)));
		const x1 = Math.max(x0, Math.min(47, Math.floor((x + w / 2) / cw)));
		const y0 = Math.max(0, Math.min(29, Math.floor((y - h / 2) / ch)));
		const y1 = Math.max(y0, Math.min(29, Math.floor((y + h / 2) / ch)));
		let sum = 0;
		let n = 0;
		for (let j = y0; j <= y1; j++) for (let i = x0; i <= x1; i++) {
			const k = (j * PROBE_W + i) * 4;
			sum += this.probe[k] * .2126 + this.probe[k + 1] * .7152 + this.probe[k + 2] * .0722;
			n++;
		}
		return sum / n / 255;
	}
	relief(x, y, w, h) {
		let low = 1;
		let high = 0;
		for (let j = -1; j <= 1; j++) for (let i = -1; i <= 1; i++) {
			const l = this.luma(x + i * w / 3, y + j * h / 3, w / 3, h / 3);
			low = Math.min(low, l);
			high = Math.max(high, l);
		}
		return high - low;
	}
	discard() {
		for (const l of this.order) {
			l.prim.count = l.glass.count = 0;
			l.veils = [];
			l.veilKey = "";
			l.vibrant = false;
		}
		this.shapeCount = 0;
	}
	assess(order, relit) {
		const dirty = [];
		const pending = [];
		const note = (b, i) => {
			const r = this.clip([
				b[i * 4],
				b[i * 4 + 1],
				b[i * 4 + 2],
				b[i * 4 + 3]
			]);
			if (r) pending.push(r);
		};
		const s = this.scale;
		for (const l of order) {
			l.under = dirty.slice();
			pending.length = 0;
			if (l.veilKey !== l.veilWas) pending.push([
				0,
				0,
				this.texW,
				this.texH
			]);
			else for (const v of l.veils) {
				const r = this.strip(v);
				const pad = 128;
				if (touches(dirty, r[0], r[1] - pad, r[2], r[3] + pad)) pending.push(this.clip(r) ?? r);
			}
			const g = l.glass;
			for (let i = 0, n = Math.max(g.count, g.before); i < n; i++) {
				let same = !relit && this.sameGlass(l, i) && (i >= g.count || l.sdfs[i] !== void 0);
				if (same && dirty.length) {
					const f = this.sampled(l, i);
					same = !touches(dirty, f[0], f[1], f[2], f[3]);
				}
				if (same) continue;
				if (i < g.before) note(g.boxWas, i);
				if (i < g.count) note(g.box, i);
			}
			const p = l.prim;
			for (let i = 0, n = Math.max(p.count, p.before); i < n; i++) {
				let same = p.same(i);
				if (same && dirty.length && p.now[i * PRIM + 33] > .001) {
					const q = i * 4;
					const pad = 16 * s + 32;
					same = !touches(dirty, p.box[q] - pad, p.box[q + 1] - pad, p.box[q + 2] + pad, p.box[q + 3] + pad);
				}
				if (same) continue;
				if (i < p.before) note(p.boxWas, i);
				if (i < p.count) note(p.box, i);
			}
			for (const r of pending) include(dirty, r, 6);
		}
		return dirty;
	}
	needs(l) {
		const out = [];
		for (const v of l.veils) {
			const r = this.strip(v);
			out.push([
				r[0],
				r[1] - 128,
				r[2],
				r[3] + 128
			]);
		}
		for (let i = 0; i < l.glass.count; i++) out.push(this.sampled(l, i));
		if (l.vibrant) {
			const pad = 16 * this.scale + 32;
			const b = l.prim.box;
			for (let i = 0; i < l.prim.count; i++) if (l.prim.now[i * PRIM + 33] > .001) out.push([
				b[i * 4] - pad,
				b[i * 4 + 1] - pad,
				b[i * 4 + 2] + pad,
				b[i * 4 + 3] + pad
			]);
		}
		return out;
	}
	covered(order, from, to, needs) {
		for (let j = from; j < to; j++) {
			const l = order[j];
			for (const v of l.veils) {
				const r = this.strip(v);
				if (touches(needs, r[0], r[1], r[2], r[3])) return true;
			}
			for (const t of [l.glass, l.prim]) for (let i = 0; i < t.count; i++) if (touches(needs, t.box[i * 4], t.box[i * 4 + 1], t.box[i * 4 + 2], t.box[i * 4 + 3])) return true;
		}
		return false;
	}
	plan(order) {
		const out = [];
		let from = 0;
		order.forEach((l, i) => {
			l.base = false;
			l.back = null;
			const needs = this.needs(l);
			if (!needs.length) return;
			let current = out[out.length - 1];
			if (!current || this.covered(order, from, i, needs)) {
				let back = this.backs.get(l.z);
				if (!back) {
					back = this.pool.pop() ?? this.createBack();
					back.valid = [];
					this.backs.set(l.z, back);
				}
				current = {
					base: l,
					back,
					needs: []
				};
				out.push(current);
				l.base = true;
				from = i;
			}
			l.back = current.back;
			for (const n of needs) current.needs.push(n);
		});
		return out;
	}
	uploadGlass(order, dirty) {
		let total = 0;
		for (const l of order) total += l.glass.count;
		if (!total) return;
		if (total * GLASS > this.glassData.length) this.glassData = new Float32Array(total * GLASS * 2);
		let at = 0;
		for (const l of order) {
			const n = l.glass.count;
			this.batches.set(l, []);
			if (!n) continue;
			const d = l.glass.now;
			const box = l.glass.box;
			const groups = [];
			for (let i = 0; i < n; i++) {
				if (!touches(dirty, box[i * 4], box[i * 4 + 1], box[i * 4 + 2], box[i * 4 + 3])) continue;
				const o = i * GLASS;
				const fancy = d[o + 13] > .001 || d[o + 41] > .001 || d[o + 44] > .001 || d[o + 46] > .001 || Math.abs(d[o + 14] - 1) > 1e-4;
				const shape = l.sdfs[i] ? 2 : d[o + 7] > 1 ? 1 : 0;
				const variant = shape === 0 && d[o + 47] > 0 ? LENS : shape * 2 + (fancy ? 1 : 0);
				const sdf = l.sdfs[i];
				let target = -1;
				for (let g = groups.length - 1; g >= 0; g--) {
					const q = groups[g];
					if (q.variant === variant && q.sdf === sdf) {
						target = g;
						break;
					}
					let blocked = false;
					for (const k of q.items) if (box[k * 4] < box[i * 4 + 2] && box[k * 4 + 2] > box[i * 4] && box[k * 4 + 1] < box[i * 4 + 3] && box[k * 4 + 3] > box[i * 4 + 1]) {
						blocked = true;
						break;
					}
					if (blocked) break;
				}
				if (target < 0) groups.push({
					variant,
					sdf,
					items: [i]
				});
				else groups[target].items.push(i);
			}
			const list = this.batches.get(l);
			for (const g of groups) {
				list.push({
					variant: g.variant,
					texture: g.sdf,
					first: at,
					count: g.items.length
				});
				for (const i of g.items) {
					const o = i * GLASS;
					for (let k = 0; k < GLASS; k++) this.glassData[at * GLASS + k] = d[o + k];
					if (g.variant >> 1 === 1) this.glassData[at * GLASS + 43] = d[o + 47];
					at++;
				}
			}
		}
		if (!at) return;
		const gl = this.gl;
		gl.bindBuffer(gl.ARRAY_BUFFER, this.glassBuffer);
		gl.bufferData(gl.ARRAY_BUFFER, this.glassData, gl.STREAM_DRAW, 0, at * GLASS);
		if (this.shapeCount) {
			const rows = Math.ceil(this.shapeCount / ROW);
			gl.activeTexture(gl.TEXTURE3);
			gl.bindTexture(gl.TEXTURE_2D, this.shapeTex);
			if (rows > this.shapeRows) {
				this.shapeRows = this.shapes.length / 1024;
				gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA32F, 256, this.shapeRows, 0, gl.RGBA, gl.FLOAT, null);
				this.params(gl.NEAREST, gl.NEAREST);
			}
			gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, rows > 1 ? 256 : this.shapeCount * 2, rows, gl.RGBA, gl.FLOAT, this.shapes);
		}
	}
	batches = /* @__PURE__ */ new Map();
	runs = /* @__PURE__ */ new Map();
	uploadPrims(order, dirty) {
		let total = 0;
		for (const l of order) total += l.prim.count;
		if (!total) return;
		if (total * PRIM > this.primData.length) this.primData = new Float32Array(total * PRIM * 2);
		let at = 0;
		for (const l of order) {
			const n = l.prim.count;
			const list = [];
			this.runs.set(l, list);
			if (!n) continue;
			const d = l.prim.now;
			const box = l.prim.box;
			let run = null;
			for (let i = 0; i < n; i++) {
				if (!touches(dirty, box[i * 4], box[i * 4 + 1], box[i * 4 + 2], box[i * 4 + 3])) continue;
				const image = l.images[i];
				if (!run || image && run.image && image !== run.image) {
					run = {
						image,
						first: at,
						count: 0
					};
					list.push(run);
				}
				run.image ??= image;
				run.count++;
				for (let k = at * PRIM, o = i * PRIM, e = o + PRIM; o < e;) this.primData[k++] = d[o++];
				at++;
			}
		}
		if (!at) return;
		const gl = this.gl;
		gl.bindBuffer(gl.ARRAY_BUFFER, this.primBuffer);
		gl.bufferData(gl.ARRAY_BUFFER, this.primData, gl.STREAM_DRAW, 0, at * PRIM);
	}
	instances(vao, buffer, stride, first) {
		const gl = this.gl;
		gl.bindVertexArray(vao);
		gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
		for (let i = 0; i < stride / 4; i++) gl.vertexAttribPointer(i + 1, 4, gl.FLOAT, false, stride * 4, (first * stride + i * 4) * 4);
	}
	stamp(count, regions) {
		const gl = this.gl;
		for (const r of regions) {
			gl.scissor(r[0], r[1], r[2] - r[0], r[3] - r[1]);
			gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, count);
			this.drawCalls++;
		}
	}
	finish(order) {
		for (const l of order) {
			l.prim.swap();
			l.glass.swap();
			l.veilWas = l.veilKey;
			l.veilKey = "";
			l.veils = [];
			l.vibrant = false;
		}
		const t = this.shapes;
		this.shapes = this.shapesWas.length >= t.length ? this.shapesWas : new Float32Array(t.length);
		this.shapesWas = t;
		this.shapeCount = 0;
	}
	flush(now) {
		const gl = this.gl;
		const order = this.order;
		this.frame++;
		this.drawCalls = 0;
		this.captures = 0;
		this.redrawn = 0;
		this.readProbe();
		this.shine(order);
		const relit = Math.abs(this.light[0] - this.lightX) + Math.abs(this.light[1] - this.lightY) > .0015;
		const screen = [
			0,
			0,
			this.texW,
			this.texH
		];
		const first = order.find((l) => l.prim.count || l.glass.count || l.veils.length);
		let dirty = this.stale || !this.retain ? [screen] : this.assess(order, relit);
		if (this.stale || !this.retain) for (const l of order) l.under = [screen];
		const due = !this.probeSync && now - this.probeClock >= 60;
		if (!dirty.length && !(this.probeWanted && due)) {
			this.finish(order);
			return false;
		}
		const jobs = this.plan(order);
		if (first) {
			const l = first.prim;
			for (let i = 0; i < Math.max(l.count, l.before) && !this.probeWanted; i++) if (!l.same(i)) this.probeWanted = true;
		}
		const probing = this.probeWanted && due;
		let full = this.stale || !this.retain || probing;
		const fresh = /* @__PURE__ */ new Set();
		for (const j of jobs) {
			const within = j.needs.every((n) => {
				const c = this.clip(n);
				return !c || j.back.valid.some((v) => v[0] <= c[0] && v[1] <= c[1] && v[2] >= c[2] && v[3] >= c[3]);
			});
			if (this.stale || !within) {
				fresh.add(j.back);
				full = true;
			}
			j.back.frame = this.frame;
		}
		compact(dirty, 1.2);
		if (dirty.reduce((a, r) => a + area(r), 0) > area(screen) * .7) full = true;
		dirty = full ? [screen] : disjoint(dirty);
		this.redrawn = dirty.reduce((a, r) => a + area(r), 0) / area(screen);
		if (relit || this.stale) {
			this.light = [this.lightX, this.lightY];
			for (const p of this.glassPrograms) {
				if (!p) continue;
				gl.useProgram(p.handle);
				gl.uniform2f(p.u.uLight, this.lightX, this.lightY);
			}
		}
		this.uploadGlass(order, dirty);
		this.uploadPrims(order, dirty);
		gl.bindFramebuffer(gl.FRAMEBUFFER, this.sceneFbo);
		gl.viewport(0, 0, this.texW, this.texH);
		gl.enable(gl.SCISSOR_TEST);
		gl.enable(gl.BLEND);
		gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
		gl.clearColor(0, 0, 0, 1);
		for (const r of dirty) {
			gl.scissor(r[0], r[1], r[2] - r[0], r[3] - r[1]);
			gl.clear(gl.COLOR_BUFFER_BIT);
		}
		gl.activeTexture(gl.TEXTURE2);
		gl.bindTexture(gl.TEXTURE_2D, this.blank);
		gl.activeTexture(gl.TEXTURE1);
		gl.bindTexture(gl.TEXTURE_2D, this.atlas ?? this.blank);
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, this.blank);
		for (const l of order) {
			const job = l.base ? jobs.find((j) => j.base === l) : null;
			if (job) {
				if (fresh.has(job.back)) {
					const margin = 48 * this.scale;
					let regions = [];
					for (const n of job.needs) {
						const c = this.clip([
							n[0] - margin,
							n[1] - margin,
							n[2] + margin,
							n[3] + margin
						]);
						if (c) include(regions, c, 6);
					}
					compact(regions, 1.3);
					if (regions.reduce((a, r) => a + area(r), 0) > area(screen) * .6) regions = [screen];
					this.capture(job.back, regions);
					job.back.valid = regions;
				} else if (l.under.length) {
					const regions = [];
					for (const u of l.under) for (const v of job.back.valid) {
						const c = [
							Math.max(u[0], v[0]),
							Math.max(u[1], v[1]),
							Math.min(u[2], v[2]),
							Math.min(u[3], v[3])
						];
						if (c[2] > c[0] && c[3] > c[1]) include(regions, c, 6);
					}
					compact(regions, 1.3);
					this.capture(job.back, regions);
				}
			}
			if (l.back) {
				gl.activeTexture(gl.TEXTURE0);
				gl.bindTexture(gl.TEXTURE_2D, l.back.texture);
			}
			if (l.veils.length) {
				const u = this.veil.u;
				gl.useProgram(this.veil.handle);
				gl.bindVertexArray(this.quadVao);
				for (const v of l.veils) {
					gl.uniform4f(u.uRamp, v.from, v.to, v.blur, 0);
					gl.uniform4fv(u.uColor, v.color);
					gl.uniform1f(u.uSat, v.saturation);
					const r = this.strip(v);
					for (const d of dirty) {
						gl.scissor(d[0], d[1], d[2] - d[0], d[3] - d[1]);
						this.quad(this.veil, r[0], r[1], r[2], r[3], this.texW, this.texH);
					}
				}
			}
			if (l.glass.count) for (const b of this.batches.get(l)) {
				gl.useProgram(this.glassProgram(b.variant).handle);
				if (b.texture) {
					gl.activeTexture(gl.TEXTURE2);
					gl.bindTexture(gl.TEXTURE_2D, b.texture);
				}
				this.instances(this.glassVao, this.glassBuffer, GLASS, b.first);
				this.stamp(b.count, dirty);
			}
			if (l.prim.count) {
				gl.useProgram(this.prim.handle);
				for (const r of this.runs.get(l)) {
					if (r.image) {
						gl.activeTexture(gl.TEXTURE2);
						gl.bindTexture(gl.TEXTURE_2D, r.image);
					}
					this.instances(this.primVao, this.primBuffer, PRIM, r.first);
					this.stamp(r.count, dirty);
				}
			}
			if (l === first && probing) this.runProbe(now);
		}
		this.stale = false;
		for (const [z, b] of this.backs) if (b.frame !== this.frame) {
			b.valid = [];
			if (this.frame - b.frame > 90) {
				this.backs.delete(z);
				if (this.pool.length < 1) this.pool.push(b);
				else this.drop(b);
			}
		}
		this.finish(order);
		gl.bindFramebuffer(gl.FRAMEBUFFER, null);
		gl.viewport(0, 0, this.width, this.height);
		gl.disable(gl.SCISSOR_TEST);
		gl.disable(gl.BLEND);
		gl.useProgram(this.present.handle);
		gl.bindVertexArray(this.quadVao);
		gl.activeTexture(gl.TEXTURE0);
		gl.bindTexture(gl.TEXTURE_2D, this.scene);
		gl.uniform2f(this.present.u.uTexSize, this.texW, this.texH);
		this.quad(this.present, 0, 0, this.width, this.height, this.width, this.height);
		return true;
	}
	get probePending() {
		return this.probeSync !== null || this.probeWanted;
	}
};
// src/liquid/spring.ts
var motion = {
	reduced: false,
	bounce: 1,
	travel: 1
};
var Spring = class {
	value;
	target;
	velocity = 0;
	response;
	damping;
	constructor(value = 0, response = .4, damping = 1) {
		this.value = value;
		this.target = value;
		this.response = response;
		this.damping = damping;
	}
	tune(response, damping) {
		this.response = response;
		this.damping = damping;
		return this;
	}
	to(target, velocity) {
		this.target = target;
		if (velocity !== void 0) this.velocity = velocity;
		return this;
	}
	snap(value) {
		this.value = value;
		this.target = value;
		this.velocity = 0;
		return this;
	}
	get settled() {
		return this.value === this.target && this.velocity === 0;
	}
	step(dt) {
		if (this.settled) return false;
		const w = Math.PI * 2 / Math.max(this.response, .01);
		const z = motion.reduced ? Math.max(this.damping, 1) : this.damping < 1 ? clamp(1 - (1 - this.damping) * motion.bounce, .2) : this.damping;
		const x0 = this.value - this.target;
		const v0 = this.velocity;
		let x;
		let v;
		if (z < 1) {
			const wd = w * Math.sqrt(1 - z * z);
			const e = Math.exp(-z * w * dt);
			const b = (v0 + z * w * x0) / wd;
			const c = Math.cos(wd * dt);
			const s = Math.sin(wd * dt);
			x = e * (x0 * c + b * s);
			v = e * ((b * wd - z * w * x0) * c - (x0 * wd + z * w * b) * s);
		} else if (z === 1) {
			const e = Math.exp(-w * dt);
			const b = v0 + w * x0;
			x = (x0 + b * dt) * e;
			v = (v0 - w * b * dt) * e;
		} else {
			const q = Math.sqrt(z * z - 1);
			const r1 = -w * (z - q);
			const r2 = -w * (z + q);
			const b = (v0 - r1 * x0) / (r2 - r1);
			const a = x0 - b;
			x = a * Math.exp(r1 * dt) + b * Math.exp(r2 * dt);
			v = a * r1 * Math.exp(r1 * dt) + b * r2 * Math.exp(r2 * dt);
		}
		this.value = this.target + x;
		this.velocity = v;
		const scale = Math.max(Math.abs(this.target), 1) * 4e-4;
		if (Math.abs(x) < scale && Math.abs(v) < scale * 12) {
			this.value = this.target;
			this.velocity = 0;
		}
		return true;
	}
};
var lerp = (a, b, t) => a + (b - a) * t;
var clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));
var smooth = (a, b, v) => {
	const t = clamp((v - a) / (b - a));
	return t * t * (3 - 2 * t);
};
function rubberband(offset, dimension, c = .55) {
	const s = Math.sign(offset);
	const x = Math.abs(offset);
	return s * (x * dimension * c) / (dimension + c * x);
}
function project(velocity, rate = .998) {
	return velocity / 1e3 * rate / (1 - rate);
}
var VelocityTracker = class {
	samples = [];
	reset() {
		this.samples = [];
	}
	add(t, x, y) {
		this.samples.push({
			t,
			x,
			y
		});
		while (this.samples.length > 2 && t - this.samples[0].t > 90) this.samples.shift();
	}
	get(now) {
		const n = this.samples.length;
		if (n < 2) return [0, 0];
		const a = this.samples[0];
		const b = this.samples[n - 1];
		if (now - b.t > 80) return [0, 0];
		const dt = Math.max((b.t - a.t) / 1e3, .004);
		return [(b.x - a.x) / dt, (b.y - a.y) / dt];
	}
};
var Scroll = class {
	value = 0;
	max = 0;
	velocity = 0;
	dragging = false;
	origin = 0;
	bounce = new Spring(0, .5, 1);
	bouncing = false;
	begin() {
		this.dragging = true;
		this.bouncing = false;
		this.velocity = 0;
		this.origin = this.value;
	}
	drag(delta, viewport) {
		const raw = this.origin + delta;
		if (raw < 0) this.value = rubberband(raw, viewport);
		else if (raw > this.max) this.value = this.max + rubberband(raw - this.max, viewport);
		else this.value = raw;
	}
	end(velocity) {
		this.dragging = false;
		this.velocity = velocity;
	}
	wheel(delta) {
		this.velocity = 0;
		this.bouncing = false;
		this.value = clamp(this.value + delta, 0, this.max);
	}
	step(dt) {
		if (this.dragging) return true;
		if ((this.value < 0 || this.value > this.max) && !this.bouncing) {
			this.bouncing = true;
			this.bounce.snap(this.value);
			this.bounce.to(clamp(this.value, 0, this.max), this.velocity);
			this.velocity = 0;
		}
		if (this.bouncing) {
			const active = this.bounce.step(dt);
			this.value = this.bounce.value;
			if (!active) this.bouncing = false;
			return active;
		}
		if (Math.abs(this.velocity) < 6) {
			this.velocity = 0;
			return false;
		}
		const k = Math.pow(.998, dt * 1e3);
		const lambda = -Math.log(.998) * 1e3;
		this.value += this.velocity * (1 - k) / lambda;
		this.velocity *= k;
		return true;
	}
};
// src/liquid/materials.ts
var base = {
	blur: 1.7,
	amount: -23.1,
	height: 11.6,
	outerAmount: 0,
	outerHeight: 0,
	dispersion: 0,
	zoom: 1,
	oval: .04,
	black: .553,
	white: .993,
	chroma: .93,
	tint: [
		0,
		0,
		0,
		0
	],
	fill: [
		1,
		1,
		1,
		0
	],
	rim: .17,
	spec: 0,
	shade: .018,
	fringe: 0,
	shadow: .27,
	shadowRadius: 22,
	shadowY: 11.6,
	spill: 1,
	bleed: 0,
	innerShadow: 0,
	gloss: 0,
	glossRadius: 14,
	iris: 0,
	bezel: 0,
	energy: 0,
	opacity: 1
};
var make = (m) => ({
	...base,
	...m
});
var regularLight = make({});
var regularDark = make({
	black: .086,
	white: .42,
	rim: .095,
	shade: 0
});
var clearLight = make({
	blur: .8,
	black: .055,
	white: 1.055,
	chroma: 1,
	rim: .28,
	fringe: .09,
	shade: 0,
	shadow: .1
});
var clearDark = make({
	blur: .8,
	black: .045,
	white: .8,
	chroma: 1,
	rim: .22,
	fringe: .07,
	shade: 0,
	shadow: .1
});
var tintedLight = make({
	blur: 9,
	black: .84,
	white: .975,
	chroma: .55
});
var tintedDark = make({
	blur: 9,
	black: .125,
	white: .3,
	chroma: .5,
	rim: .095,
	shade: 0
});
var panelBase = {
	blur: 8.4,
	amount: -43,
	height: 21,
	oval: .5,
	shadow: .29,
	shadowRadius: 29,
	shadowY: 5,
	spill: 0
};
var panelLight = make({
	...panelBase,
	black: .75,
	white: .963
});
var panelDark = make({
	...panelBase,
	black: .11,
	white: .2,
	chroma: .55,
	rim: .095,
	shade: 0
});
var lensMaterial = make({
	blur: 0,
	amount: -20,
	height: 7,
	outerAmount: 3.65,
	outerHeight: .82,
	black: 0,
	white: 1,
	chroma: 1.06,
	bezel: 1,
	shadow: .16,
	shadowRadius: 23,
	shadowY: 8,
	innerShadow: .11
});
function mixColor(a, b, t) {
	return [
		lerp(a[0], b[0], t),
		lerp(a[1], b[1], t),
		lerp(a[2], b[2], t),
		lerp(a[3], b[3], t)
	];
}
var numeric = Object.keys(base).filter((k) => k !== "tint" && k !== "fill");
function mixMaterial(a, b, t) {
	if (t <= 0) return { ...a };
	if (t >= 1) return { ...b };
	const o = { ...a };
	for (const key of numeric) o[key] = lerp(a[key], b[key], t);
	o.fill = mixColor(a.fill, b.fill, t);
	o.tint = mixColor(a.tint[3] < .01 ? [
		b.tint[0],
		b.tint[1],
		b.tint[2],
		0
	] : a.tint, b.tint[3] < .01 ? [
		a.tint[0],
		a.tint[1],
		a.tint[2],
		0
	] : b.tint, t);
	return o;
}
function resolveMaterial(kind, dark, style, tuning, tint) {
	let m;
	if (kind === "lens") m = { ...lensMaterial };
	else if (kind === "panel") m = style === "tinted" ? mixMaterial({
		...tintedLight,
		shadow: .29,
		shadowRadius: 29,
		shadowY: 5,
		spill: 0
	}, {
		...tintedDark,
		shadow: .29,
		shadowRadius: 29,
		shadowY: 5,
		spill: 0
	}, dark) : mixMaterial(panelLight, panelDark, dark);
	else if (kind === "clear") m = mixMaterial(clearLight, clearDark, dark);
	else if (style === "tinted") m = mixMaterial(tintedLight, tintedDark, dark);
	else if (style === "clear") m = mixMaterial(mixMaterial(regularLight, clearLight, .55), mixMaterial(regularDark, clearDark, .55), dark);
	else m = mixMaterial(regularLight, regularDark, dark);
	if (kind === "prominent" && tint) m.tint = [
		tint[0],
		tint[1],
		tint[2],
		.9
	];
	else if (tint) m.tint = tint;
	m.amount *= tuning.refraction;
	m.outerAmount *= tuning.refraction;
	m.height *= tuning.depth;
	m.outerHeight *= tuning.depth;
	m.blur *= tuning.frost;
	m.dispersion = Math.min(.9, m.dispersion + tuning.dispersion);
	m.rim *= tuning.light;
	m.spec *= tuning.light;
	return m;
}
var hex = (h) => [
	parseInt(h.slice(1, 3), 16) / 255,
	parseInt(h.slice(3, 5), 16) / 255,
	parseInt(h.slice(5, 7), 16) / 255,
	1
];
var colors = {
	blue: [hex("#0088ff"), hex("#0091ff")],
	green: [hex("#34c759"), hex("#30d158")],
	red: [hex("#ff383c"), hex("#ff4245")],
	orange: [hex("#ff8d28"), hex("#ff9230")],
	yellow: [hex("#ffcc00"), hex("#ffd600")],
	pink: [hex("#ff2d55"), hex("#ff375f")],
	purple: [hex("#cb30e0"), hex("#db34f2")],
	indigo: [hex("#6155f5"), hex("#6d7cff")],
	teal: [hex("#00c3d0"), hex("#00d2e0")]
};
var alpha = (c, a) => [
	c[0],
	c[1],
	c[2],
	c[3] * a
];
// src/liquid/stage.ts
var blank = () => ({
	x: 0,
	y: 0,
	s: 1,
	alpha: 1,
	blur: 0,
	z: 0,
	clip: void 0,
	ink: [
		1,
		1,
		1,
		1
	]
});
var box = () => ({
	x: 0,
	y: 0,
	w: 0,
	h: 0,
	r: 0
});
var Painter = class {
	stage;
	renderer;
	atlas;
	depth = 0;
	stack = [blank()];
	t = this.stack[0];
	rgba = [
		0,
		0,
		0,
		0
	];
	rgba2 = [
		0,
		0,
		0,
		0
	];
	clip = box();
	prim = {
		mode: 0,
		box: box(),
		color: this.rgba,
		color2: void 0,
		gradient: false,
		texture: void 0,
		uv: void 0,
		blur: 0,
		rotate: 0,
		vibrancy: 0,
		reveal: void 0,
		clip: void 0
	};
	boxes = [];
	slab = {
		shapes: [],
		smooth: 0,
		material: {},
		glow: void 0,
		sdf: void 0
	};
	constructor(stage, renderer, atlas) {
		this.stage = stage;
		this.renderer = renderer;
		this.atlas = atlas;
	}
	push(t) {
		const o = this.t;
		const n = this.stack[++this.depth] ??= blank();
		n.x = o.x + (t.x ?? 0) * o.s;
		n.y = o.y + (t.y ?? 0) * o.s;
		n.s = o.s * (t.s ?? 1);
		n.alpha = o.alpha * (t.alpha ?? 1);
		n.blur = o.blur + (t.blur ?? 0);
		n.z = t.z ?? o.z;
		n.clip = t.clip ?? o.clip;
		n.ink = t.ink ?? o.ink;
		this.t = n;
	}
	pop() {
		this.t = this.stack[--this.depth];
	}
	box(b, out = box()) {
		const t = this.t;
		out.x = t.x + b.x * t.s;
		out.y = t.y + b.y * t.s;
		out.w = b.w * t.s;
		out.h = b.h * t.s;
		out.r = b.r * t.s;
		out.heat = b.heat;
		return out;
	}
	color(c, a, out) {
		out[0] = c[0];
		out[1] = c[1];
		out[2] = c[2];
		out[3] = c[3] * a * this.t.alpha;
		return out;
	}
	stamp(mode, color, alpha = 1) {
		const o = this.prim;
		o.mode = mode;
		this.color(color, alpha, this.rgba);
		o.color2 = void 0;
		o.gradient = false;
		o.texture = void 0;
		o.uv = void 0;
		o.blur = 0;
		o.rotate = 0;
		o.vibrancy = 0;
		o.reveal = void 0;
		o.clip = this.t.clip;
		return o;
	}
	rect(b, color, o) {
		const q = this.stamp(0, color, o?.alpha);
		this.box(b, q.box);
		q.blur = this.t.blur;
		if (o?.color2) {
			q.color2 = this.color(o.color2, o.alpha ?? 1, this.rgba2);
			q.gradient = true;
		}
		if (o?.clip) q.clip = this.box(o.clip, this.clip);
		this.renderer.addPrim(this.t.z, q);
	}
	shadow(b, color, radius) {
		const q = this.stamp(3, color);
		this.box(b, q.box);
		q.blur = radius * this.t.s;
		this.renderer.addPrim(this.t.z, q);
	}
	image(texture, b, uv = [
		0,
		0,
		1,
		1
	], tint = [
		1,
		1,
		1,
		1
	]) {
		const q = this.stamp(2, tint);
		this.box(b, q.box);
		q.texture = texture;
		q.uv = uv;
		this.renderer.addPrim(this.t.z, q);
	}
	ring(x, y, radius, thickness, progress, color) {
		const size = (radius + thickness) * 2;
		const s = this.t.s;
		const q = this.stamp(4, color);
		this.box({
			x,
			y,
			w: size,
			h: size,
			r: 0
		}, q.box);
		q.uv = [
			radius * s,
			thickness * s,
			clamp(progress, 0, 1),
			0
		];
		this.renderer.addPrim(this.t.z, q);
	}
	text(str, x, y, o = {}) {
		if (!str) return 0;
		const size = o.size ?? 17;
		const g = this.atlas.text(str, size, o.weight ?? 400, o.italic);
		const align = o.align ?? "left";
		const start = align === "left" ? x : align === "center" ? x - g.advance / 2 : x - g.advance;
		const base = o.baseline ? y : y + size * this.atlas.cap / 2;
		this.glyph(g.uv, start + g.cx, base + g.cy, g.w, g.h, o);
		return g.advance;
	}
	icon(name, x, y, o = {}) {
		const g = this.atlas.icon(name, o.size ?? 22, o.weight);
		const k = o.scale ?? 1;
		this.glyph(g.uv, x, y, g.w * k, g.h * k, o);
	}
	glyph(uv, x, y, w, h, o) {
		const t = this.t;
		const q = this.stamp(1, o.color ?? t.ink, o.alpha);
		const b = q.box;
		b.x = t.x + x * t.s;
		b.y = t.y + y * t.s;
		b.w = w * t.s;
		b.h = h * t.s;
		b.r = 0;
		if (Math.abs(t.s * (o.scale ?? 1) - 1) < .002 && !o.rotate) {
			const s = this.renderer.scale;
			b.x = Math.round((b.x - b.w / 2) * s) / s + b.w / 2;
			b.y = Math.round((b.y - b.h / 2) * s) / s + b.h / 2;
		}
		if (o.color2) q.color2 = this.color(o.color2, o.alpha ?? 1, this.rgba2);
		q.texture = this.atlas.texture;
		q.uv = uv;
		q.blur = t.blur;
		q.rotate = o.rotate ?? 0;
		q.vibrancy = o.vibrancy ?? 0;
		q.reveal = o.reveal;
		this.renderer.addPrim(t.z, q);
	}
	glass(node, z = this.t.z) {
		const t = this.t;
		const o = this.slab;
		const m = Object.assign(o.material, node.material);
		m.opacity *= t.alpha;
		if (t.alpha < 1) {
			m.amount *= t.alpha;
			m.outerAmount *= t.alpha;
			m.blur *= t.alpha;
			m.dispersion *= t.alpha;
		}
		m.amount *= t.s;
		m.height *= t.s;
		const n = node.shapes.length;
		o.shapes.length = n;
		for (let i = 0; i < n; i++) o.shapes[i] = this.box(node.shapes[i], this.boxes[i] ??= box());
		o.smooth = node.smooth * t.s;
		o.glow = node.glow;
		o.sdf = node.sdf && {
			...node.sdf,
			x: t.x + node.sdf.x * t.s,
			y: t.y + node.sdf.y * t.s,
			w: node.sdf.w * t.s,
			h: node.sdf.h * t.s
		};
		this.renderer.addGlass(z, o);
	}
	ink(dark) {
		return mixColor([
			0,
			0,
			0,
			.9
		], [
			1,
			1,
			1,
			1
		], dark);
	}
	accent(name, dark = this.stage.dark.value) {
		return mixColor(colors[name][0], colors[name][1], clamp(dark, 0, 1));
	}
	vivid(name, dark = this.stage.dark.value) {
		const d = clamp(dark, 0, 1);
		return mixColor(this.accent(name, d), [
			1,
			1,
			1,
			1
		], .32 * d);
	}
	secondary(a = .6) {
		return alpha(this.t.ink, a);
	}
};
var Hit = class {
	stage;
	el;
	shown = false;
	attrs = {};
	name = "";
	level = -1;
	at = [
		NaN,
		NaN,
		NaN,
		NaN,
		NaN
	];
	options;
	constructor(stage, options) {
		this.stage = stage;
		this.options = options;
		const el = document.createElement("button");
		this.el = el;
		el.className = "hit";
		el.style.display = "none";
		this.label(options.label);
		if (options.role) el.setAttribute("role", options.role);
		if (options.z) this.stack(options.z);
		const at = (e) => [e.clientX / stage.unit, e.clientY / stage.unit];
		el.addEventListener("pointerdown", (e) => {
			if (e.button !== 0) return;
			try {
				el.setPointerCapture(e.pointerId);
			} catch {}
			const [x, y] = at(e);
			this.options.onDown?.(x, y, e);
			stage.wake();
		});
		el.addEventListener("pointermove", (e) => {
			if (!el.hasPointerCapture(e.pointerId)) return;
			const [x, y] = at(e);
			this.options.onMove?.(x, y, e);
			stage.wake();
		});
		const up = (e, cancelled) => {
			const [x, y] = at(e);
			this.options.onUp?.(x, y, e, cancelled);
			stage.wake();
		};
		el.addEventListener("pointerup", (e) => up(e, false));
		el.addEventListener("pointercancel", (e) => up(e, true));
		el.addEventListener("keydown", (e) => {
			if (this.options.onKey?.(e.key)) e.preventDefault();
			stage.wake();
		});
		el.addEventListener("click", (e) => {
			if (e.detail === 0) this.options.onTap?.();
			stage.wake();
		});
		stage.overlay.appendChild(el);
	}
	aria(values) {
		const was = this.attrs;
		for (const k in values) if (was[k] !== values[k]) this.el.setAttribute(k, String(was[k] = values[k]));
	}
	label(text) {
		if (text === this.name) return;
		this.name = text;
		this.el.setAttribute("aria-label", text);
	}
	stack(z) {
		if (z === this.level) return;
		this.level = z;
		this.el.style.zIndex = String(z);
	}
	hide() {
		if (!this.shown) return false;
		const focused = document.activeElement === this.el;
		this.shown = false;
		this.el.style.display = "none";
		return focused;
	}
	place(x, y, w, h, r, visible = true) {
		if (!visible) {
			this.hide();
			return;
		}
		const st = this.el.style;
		if (!this.shown) {
			this.shown = true;
			st.display = "";
		}
		const u = this.stage.unit;
		const a = this.at;
		const left = (x - w / 2) * u;
		const top = (y - h / 2) * u;
		const wide = w * u;
		const tall = h * u;
		const round = r * u;
		if (!(Math.abs(left - a[0]) < .05 && Math.abs(top - a[1]) < .05)) {
			a[0] = left;
			a[1] = top;
			st.transform = `translate(${left}px, ${top}px)`;
		}
		if (!(Math.abs(wide - a[2]) < .05 && Math.abs(tall - a[3]) < .05)) {
			a[2] = wide;
			a[3] = tall;
			st.width = `${wide}px`;
			st.height = `${tall}px`;
		}
		if (!(Math.abs(round - a[4]) < .05)) {
			a[4] = round;
			st.borderRadius = `${round}px`;
		}
	}
	dispose() {
		this.el.remove();
	}
};
var Stage = class {
	canvas;
	overlay;
	options;
	renderer;
	atlas;
	painter;
	dark = new Spring(0, .45, 1);
	style = "regular";
	tuning = {
		refraction: 1,
		depth: 1,
		frost: 1,
		dispersion: 0,
		light: 1,
		glow: 1
	};
	width = 0;
	height = 0;
	unit = 1;
	frames = 0;
	speed = 1;
	paused = false;
	cost = 0;
	raf = 0;
	last = 0;
	awake = 0;
	light = new Spring(-155, .9, 1);
	touch = new Spring(0, .35, 1);
	timer = 0;
	due = 1e400;
	probed = 0;
	inked = 0;
	lost = false;
	off = new AbortController();
	watcher;
	epoch = 0;
	constructor(canvas, overlay, options) {
		this.canvas = canvas;
		this.overlay = overlay;
		this.options = options;
		this.build();
		const signal = this.off.signal;
		const reduce = matchMedia("(prefers-reduced-motion: reduce)");
		motion.reduced = reduce.matches;
		reduce.addEventListener("change", () => motion.reduced = reduce.matches, { signal });
		addEventListener("resize", () => this.resize(), { signal });
		if (options.host) {
			this.watcher = new ResizeObserver(() => this.resize());
			this.watcher.observe(options.host);
		}
		if (options.tilt !== false) this.follow(signal);
		document.addEventListener("visibilitychange", () => this.wake(), { signal });
		canvas.addEventListener("webglcontextlost", (e) => {
			e.preventDefault();
			this.lost = true;
		}, { signal });
		canvas.addEventListener("webglcontextrestored", () => this.revive(), { signal });
		this.setTypeface(this.atlas.face);
		this.resize();
	}
	build() {
		const face = this.atlas?.face;
		this.renderer = new Renderer(this.canvas);
		this.atlas = new Atlas(this.renderer);
		if (face) this.atlas.face = face;
		this.painter = new Painter(this, this.renderer, this.atlas);
	}
	revive() {
		this.lost = false;
		this.frames = 0;
		this.build();
		this.options.restored?.();
		this.resize();
	}
	follow(signal) {
		addEventListener("pointermove", (e) => {
			if (motion.reduced || e.pointerType !== "mouse") return;
			const nx = e.clientX / innerWidth - .5;
			const ny = e.clientY / innerHeight - .5;
			this.light.to(-155 + nx * 34 - ny * 22);
			this.run(3);
		}, { signal });
		addEventListener("deviceorientation", (e) => {
			if (motion.reduced || e.gamma === null) return;
			this.light.to(-155 + clamp(e.gamma, -45, 45) * .8);
			if (!this.light.settled) this.run(3);
		}, { signal });
	}
	dispose() {
		this.off.abort();
		this.watcher?.disconnect();
		clearTimeout(this.timer);
		cancelAnimationFrame(this.raf);
		this.paused = true;
		this.renderer.release();
	}
	setDark(on) {
		this.dark.to(on ? 1 : 0);
		this.wake();
	}
	setTypeface(face) {
		this.atlas.face = face;
		this.overlay.style.fontFamily = face.text;
		this.wake();
	}
	setTouch(x, y, on) {
		if (on) {
			this.renderer.touch.x = x;
			this.renderer.touch.y = y;
		}
		this.touch.to(on ? .2 : 0);
		this.run(3);
	}
	resize() {
		if (this.lost) return;
		const host = this.options.host;
		const w = Math.max(host ? host.clientWidth : innerWidth, 1);
		const h = Math.max(host ? host.clientHeight : innerHeight, 1);
		const dpr = Math.min(devicePixelRatio || 1, 3, Math.sqrt(9e6 / (w * h)));
		this.unit = this.options.unit?.(w, h) ?? 1;
		const cw = Math.round(w * dpr);
		const ch = Math.round(h * dpr);
		if (this.canvas.width !== cw) this.canvas.width = cw;
		if (this.canvas.height !== ch) this.canvas.height = ch;
		this.width = w / this.unit;
		this.height = h / this.unit;
		const scale = this.canvas.width / w * this.unit;
		if (Math.abs(scale - this.renderer.scale) > 1e-4 || !this.frames) this.atlas.reset(scale);
		this.renderer.resize(this.canvas.width, this.canvas.height, scale);
		this.options.layout?.(this.width, this.height);
		this.wake();
	}
	wake() {
		this.epoch++;
		this.run(12);
	}
	stir() {
		this.run(12);
	}
	later(ms) {
		const due = performance.now() + ms;
		if (due >= this.due - 1) return;
		this.due = due;
		clearTimeout(this.timer);
		this.timer = window.setTimeout(() => {
			this.due = 1e400;
			this.epoch++;
			this.run(1);
		}, ms);
	}
	run(frames) {
		this.awake = Math.max(this.awake, frames);
		if (!this.raf) {
			this.last = performance.now();
			this.raf = requestAnimationFrame(this.tick);
		}
	}
	advance(ms, step = 1e3 / 120) {
		for (let t = 0; t < ms; t += step) this.render(step / 1e3, performance.now(), t + step >= ms);
	}
	tick = (now) => {
		this.raf = 0;
		if (this.paused || this.lost) return;
		const dt = clamp((now - this.last) / 1e3, .001, .05) * this.speed;
		this.last = now;
		const active = this.render(dt, now, true);
		this.awake = active || this.renderer.probePending ? Math.max(this.awake, 3) : this.awake - 1;
		if (this.awake > 0 && !document.hidden && !this.raf) this.raf = requestAnimationFrame(this.tick);
	};
	render(dt, now, present) {
		const start = performance.now();
		let active = this.dark.step(dt);
		if (active || this.renderer.probeVersion !== this.probed) this.epoch++;
		this.probed = this.renderer.probeVersion;
		active = this.light.step(dt) || active;
		active = this.touch.step(dt) || active;
		this.renderer.touch.strength = this.touch.value;
		const a = this.light.value * Math.PI / 180;
		this.renderer.lightX = Math.cos(a);
		this.renderer.lightY = Math.sin(a);
		active = this.options.frame(this.painter, dt, now) || active;
		if (this.atlas.version !== this.inked) {
			this.inked = this.atlas.version;
			this.epoch++;
			active = true;
		}
		if (present) {
			this.atlas.commit();
			this.renderer.flush(now);
		} else this.renderer.discard();
		this.frames++;
		this.cost = this.cost * .9 + (performance.now() - start) * .1;
		return active;
	}
};
// src/liquid/press.ts
var Press = class {
	amount = new Spring(0, .3, .86);
	dx = new Spring(0, .4, .86);
	dy = new Spring(0, .4, .86);
	glow = new Spring(0, .4, 1);
	gx = new Spring(0, .12, 1);
	gy = new Spring(0, .12, 1);
	sx = 0;
	sy = 0;
	down = false;
	held = 0;
	reach = 12;
	tail = 0;
	lamp = {
		x: 0,
		y: 0,
		strength: 0,
		radius: 64
	};
	begin(x, y) {
		this.down = true;
		this.held = this.tail = 0;
		this.sx = x;
		this.sy = y;
		if (this.glow.value < .02) {
			this.gx.snap(x);
			this.gy.snap(y);
		}
		this.move(x, y);
		this.amount.tune(.22, .86).to(1);
		this.glow.tune(.16, 1).to(1);
	}
	move(x, y) {
		if (!this.down) return;
		this.gx.to(x);
		this.gy.to(y);
		if (motion.reduced) return;
		const d = Math.hypot(x - this.sx, y - this.sy);
		const k = d > .01 ? this.reach * Math.tanh(1.15 * d / this.reach) / d : 0;
		this.dx.tune(.4, 1).to((x - this.sx) * k);
		this.dy.tune(.4, 1).to((y - this.sy) * k);
	}
	end() {
		this.down = false;
		this.tail = Math.max(.1 - this.held, 0);
		if (this.tail <= 0) this.release();
		this.dx.tune(.4, .86).to(0);
		this.dy.tune(.4, .86).to(0);
	}
	release() {
		this.amount.tune(.34, .84).to(0);
		this.glow.tune(.24, 1).to(0);
	}
	douse() {
		this.tail = 0;
		if (this.down) return;
		this.amount.velocity = Math.min(this.amount.velocity, 0);
		this.amount.tune(.34, 1).to(0);
		this.glow.tune(.07, 1).to(0);
	}
	kick(strength = 5) {
		if (this.tail > 0) return;
		this.amount.tune(.36, .84).to(0, strength);
		this.glow.tune(.4, 1).to(0, strength);
	}
	step(dt) {
		if (this.down) this.held += dt;
		else if (this.tail > 0) {
			this.tail -= dt;
			if (this.tail <= 0) this.release();
		}
		let a = this.amount.step(dt);
		a = this.dx.step(dt) || a;
		a = this.dy.step(dt) || a;
		a = this.glow.step(dt) || a;
		a = this.gx.step(dt) || a;
		a = this.gy.step(dt) || a;
		return a || this.down || this.tail > 0;
	}
	get light() {
		const l = this.lamp;
		l.x = this.gx.value;
		l.y = this.gy.value;
		l.strength = .2 * clamp(this.glow.value, 0, 1.2);
		return l;
	}
	get energy() {
		return .42 * clamp(this.glow.value);
	}
	apply(b, limit = 1) {
		const side = Math.min(b.w, b.h);
		const grow = clamp(8 * Math.min(1, 60 / side), 3, 8) * motion.travel * limit * this.amount.value;
		this.reach = Math.min(side, 64) * .17 * motion.travel;
		const ox = this.dx.value * limit;
		const oy = this.dy.value * limit;
		const ax = Math.abs(ox);
		const ay = Math.abs(oy);
		const w = b.w + grow + ax * .22 - ay * .25;
		const h = b.h + grow + ay * .22 - ax * .25;
		const capsule = b.r >= side / 2 - .5;
		return {
			box: {
				x: b.x + ox,
				y: b.y + oy,
				w,
				h,
				r: capsule ? Math.min(w, h) / 2 : b.r
			},
			scale: 1 + .27 * grow * (b.w + b.h) / (b.w * b.h)
		};
	}
};
// src/liquid/rest.ts
var Rest = class {
	stage;
	calm = 0;
	seen = -1;
	turn = 0;
	tapes = [];
	recorded = false;
	recording = null;
	pose = /* @__PURE__ */ new Float64Array(20);
	next = /* @__PURE__ */ new Float64Array(20);
	constructor(stage) {
		this.stage = stage;
	}
	get fresh() {
		return this.seen === this.stage.epoch;
	}
	get asleep() {
		return this.calm > 1 && this.seen === this.stage.epoch;
	}
	disturb() {
		this.calm = 0;
		this.seen = -1;
		this.stage.stir();
	}
	begin() {
		this.turn = this.stage.epoch;
	}
	note(active) {
		this.calm = active || this.seen !== this.turn ? 0 : this.calm + 1;
		this.seen = this.turn;
	}
	replay(p, x, y, on = true) {
		const n = this.next;
		const t = p.t;
		const c = t.clip;
		n[0] = x;
		n[1] = y;
		n[2] = on ? 1 : 0;
		n[3] = t.x;
		n[4] = t.y;
		n[5] = t.s;
		n[6] = t.alpha;
		n[7] = t.blur;
		n[8] = t.z;
		n[9] = t.ink[0];
		n[10] = t.ink[1];
		n[11] = t.ink[2];
		n[12] = t.ink[3];
		n[13] = c ? c.x : 0;
		n[14] = c ? c.y : 0;
		n[15] = c ? c.w : -1;
		n[16] = c ? c.h : 0;
		n[17] = c ? c.r : 0;
		n[18] = p.stage.width;
		n[19] = p.stage.height;
		let same = true;
		for (let i = 0; i < 20 && same; i++) same = n[i] === this.pose[i];
		this.next = this.pose;
		this.pose = n;
		if (same && this.recorded && this.asleep) {
			p.renderer.replay(this.tapes);
			return true;
		}
		this.recorded = false;
		this.recording = same && this.asleep ? p.renderer.mark() : null;
		return false;
	}
	close(p) {
		if (!this.recording) return;
		this.tapes = p.renderer.tape(this.recording);
		this.recording = null;
		this.recorded = true;
	}
};
// src/liquid/controls.ts
var QUIET = {
	x: 0,
	y: 0,
	strength: .003,
	radius: 1
};
var STRETCH = {
	response: .477,
	damping: .62,
	gain: .02297,
	memory: .1025
};
var Lens = class {
	rest;
	raised;
	lift = new Spring(0, .236, .93);
	clear = new Spring(0, .296, .93);
	pos;
	stretch = new Spring(0, STRETCH.response, STRETCH.damping);
	shift = 0;
	bulge = 1;
	last;
	from = 0;
	flow = 0;
	constructor(x, rest, raised) {
		this.rest = rest;
		this.raised = raised;
		this.pos = new Spring(x, .5, .86);
		this.last = x;
	}
	place(x) {
		this.pos.snap(x);
		this.last = x + this.shift;
		this.from = this.shift;
		this.flow = 0;
		this.stretch.snap(0);
	}
	raise() {
		this.lift.tune(.236, .93).to(1);
		this.clear.tune(.296, .93).to(1);
	}
	lower() {
		this.lift.tune(.28, .91).to(0);
		this.clear.tune(.348, 1).to(0);
	}
	track(x) {
		this.pos.tune(.06, 1).to(x);
	}
	release(x, velocity = 0) {
		this.pos.tune(.5, .86).to(x, velocity || void 0);
	}
	flick(x, speed) {
		const way = Math.sign(x - this.pos.value);
		this.pos.tune(.62, .92).to(x, way * Math.max(speed, way * this.pos.velocity));
	}
	get still() {
		return this.lift.settled && this.clear.settled && this.lift.value === 0;
	}
	step(dt) {
		let a = this.lift.step(dt);
		a = this.clear.step(dt) || a;
		const n = Math.max(1, Math.ceil(dt / .009));
		const h = dt / n;
		const keep = Math.exp(-h / STRETCH.memory);
		for (let i = 0; i < n; i++) {
			a = this.pos.step(h) || a;
			const x = this.pos.value + lerp(this.from, this.shift, (i + 1) / n);
			const v = (x - this.last) / h;
			this.last = x;
			if (motion.reduced) continue;
			const d = (v - this.flow) * (1 - keep);
			this.flow += d;
			if (Math.abs(this.flow) < .2 && v === 0) this.flow = 0;
			this.stretch.velocity += d * STRETCH.gain;
			a = this.stretch.step(h) || a;
		}
		this.from = this.shift;
		return a || this.flow !== 0;
	}
	strain = 0;
	box(y) {
		const p = this.lift.value;
		const q = .5 * Math.tanh((this.stretch.value + this.strain) * 2) * clamp(p);
		const w = lerp(this.rest.w, this.raised.w, p);
		const h = lerp(this.rest.h, this.raised.h, p);
		return {
			x: this.pos.value,
			y,
			w: w * (1 + q),
			h: h * (1 - q),
			r: Math.min(w, h) / 2,
			stretch: q
		};
	}
	material(stage, shade, fill) {
		const c = clamp(this.clear.value);
		const m = resolveMaterial("lens", 0, "regular", stage.tuning);
		m.shadow *= c * shade[3];
		m.tint = [
			shade[0],
			shade[1],
			shade[2],
			0
		];
		m.bezel = Math.max(c, .001);
		m.outerAmount *= this.bulge;
		m.fill = [
			fill[0],
			fill[1],
			fill[2],
			fill[3] * (1 - c)
		];
		return m;
	}
};
var THUMB = {
	w: 36.2,
	h: 23.75
};
var THUMB_RAISED = {
	w: 58,
	h: 38.7
};
function drawThumb(p, lens, x, y, shade, shadow) {
	const b = lens.box(y);
	b.x += x;
	if (shadow) {
		const a = 1 - clamp(lens.clear.value);
		if (a > .002) p.shadow({
			...b,
			y: b.y + .8
		}, [
			0,
			0,
			0,
			.27 * a
		], 13);
	}
	if (lens.still) p.rect(b, [
		1,
		1,
		1,
		1
	]);
	else p.glass({
		shapes: [b],
		smooth: .001,
		material: lens.material(p.stage, shade, [
			1,
			1,
			1,
			1
		]),
		glow: QUIET
	}, p.t.z + 1);
}
var FLICK = 320;
var TRAVEL = 10;
var Toggle = class {
	options;
	x = 0;
	y = 0;
	width = 64.4;
	height = 28;
	lens;
	tint = new Spring(0, .5, .86);
	hit;
	start = 0;
	moved = false;
	down = false;
	side = false;
	release = 0;
	rest;
	constructor(stage, options) {
		this.options = options;
		const on = options.value();
		this.rest = new Rest(stage);
		this.lens = new Lens(this.goal(on), THUMB, THUMB_RAISED);
		this.tint.snap(on ? 1 : 0);
		const flip = () => {
			this.options.onChange(!this.options.value());
			this.lens.raise();
			this.release = .3;
			this.lens.flick(this.goal(this.options.value()), FLICK);
		};
		this.hit = new Hit(stage, {
			label: options.label,
			role: "switch",
			onDown: (x) => {
				this.start = x;
				this.side = this.options.value();
				this.moved = false;
				this.down = true;
				this.release = 0;
				this.lens.raise();
			},
			onMove: (x) => {
				const d = x - this.start;
				if (!this.moved && Math.abs(d) < 4) return;
				this.moved = true;
				const want = this.side ? d > -10 : d > TRAVEL;
				if (want === this.options.value()) return;
				this.options.onChange(want);
				const now = this.options.value();
				this.lens.flick(this.goal(now), FLICK);
				this.side = now;
				this.start = x;
			},
			onUp: (_x, _y, _e, cancelled) => {
				this.down = false;
				if (!this.moved && !cancelled) flip();
				else this.release = .05;
			},
			onTap: flip
		});
	}
	goal(on) {
		return on ? 11.9 : -11.9;
	}
	update(dt) {
		this.rest.begin();
		const on = this.options.value();
		this.tint.tune(on ? .648 : .429, on ? .87 : .85).to(on ? 1 : 0);
		if (!this.down) {
			if (this.lens.pos.target !== this.goal(on)) this.lens.release(this.goal(on));
			if (this.release > 0) {
				this.release -= dt;
				if (this.release <= 0) this.lens.lower();
			}
		}
		let a = this.lens.step(dt);
		a = this.tint.step(dt) || a || this.release > 0;
		this.rest.note(a);
		return a;
	}
	draw(p, x = this.x, y = this.y, enabled = true) {
		if (this.rest.replay(p, x, y, enabled)) return;
		const dark = p.stage.dark.value;
		const t = clamp(this.tint.value);
		const track = {
			x,
			y,
			w: this.width,
			h: this.height,
			r: 14
		};
		const off = [
			.47,
			.47,
			.5,
			lerp(.16, .32, dark)
		];
		const accent = p.accent(this.options.color ?? "green");
		if (t < 1) p.rect(track, off, { alpha: 1 - t });
		if (t > 0) p.rect(track, accent, { alpha: t });
		drawThumb(p, this.lens, x, y, accent, false);
		const b = p.box({
			...track,
			w: 71,
			h: 44
		});
		this.hit.stack(p.t.z * 10 + 2);
		this.hit.aria({ "aria-checked": this.options.value() });
		this.hit.place(b.x, b.y, b.w, b.h, b.r, enabled);
		this.rest.close(p);
	}
	hide() {
		this.hit.hide();
	}
	dispose() {
		this.hit.dispose();
	}
};
var Slider = class {
	options;
	x = 0;
	y = 0;
	width = 280;
	lens;
	over = new Spring(0, .3, .9);
	hit;
	grab = 0;
	down = false;
	rest;
	constructor(stage, options) {
		this.options = options;
		this.rest = new Rest(stage);
		this.lens = new Lens(0, THUMB, THUMB_RAISED);
		this.lens.bulge = 0;
		this.lens.place(this.at(options.value()));
		const local = (x) => x - this.x;
		this.hit = new Hit(stage, {
			label: options.label,
			role: "slider",
			onDown: (x) => {
				this.down = true;
				const d = local(x) - this.lens.pos.value;
				this.grab = Math.abs(d) < 26 ? d : 0;
				this.lens.raise();
				this.drag(local(x) - this.grab);
			},
			onMove: (x) => this.drag(local(x) - this.grab),
			onUp: () => {
				this.down = false;
				this.over.tune(.4, .86).to(0);
				this.lens.release(this.at(this.options.value()));
				this.lens.lower();
			},
			onKey: (k) => {
				const step = k === "ArrowRight" || k === "ArrowUp" ? .05 : k === "ArrowLeft" || k === "ArrowDown" ? -.05 : 0;
				if (!step) return false;
				this.options.onChange(clamp(this.options.value() + step));
				return true;
			}
		});
	}
	get reach() {
		return this.width / 2 - THUMB.w / 2;
	}
	at(v) {
		return lerp(-this.reach, this.reach, clamp(v));
	}
	drag(raw) {
		const c = clamp(raw, -this.reach, this.reach);
		this.lens.track(c);
		this.over.tune(.12, 1).to(rubberband(raw - c, 46, .32));
		this.options.onChange((c + this.reach) / (2 * this.reach));
	}
	update(dt) {
		this.rest.begin();
		if (!this.down) {
			const goal = this.at(this.options.value());
			if (Math.abs(this.lens.pos.target - goal) > .01) this.lens.release(goal);
		}
		let a = this.over.step(dt);
		this.lens.shift = this.over.value;
		a = this.lens.step(dt) || a;
		this.rest.note(a);
		return a;
	}
	draw(p, x = this.x, y = this.y, enabled = true) {
		this.x = p.t.x + x * p.t.s;
		if (this.rest.replay(p, x, y, enabled)) return;
		const dark = p.stage.dark.value;
		const o = this.over.value;
		const h = 5.6 * (1 - .0129 * Math.min(Math.abs(o), 40));
		const left = -this.width / 2 + (o < 0 ? o : o * .35);
		const right = this.width / 2 + (o > 0 ? o : o * .35);
		const fill = left + (right - left) * clamp((this.lens.pos.value + this.reach) / (2 * this.reach));
		const accent = p.accent(this.options.color ?? "blue");
		p.rect({
			x: x + (left + right) / 2,
			y,
			w: right - left,
			h,
			r: h / 2
		}, [
			.47,
			.47,
			.5,
			lerp(.24, .36, dark)
		]);
		if (fill - left > .5) p.rect({
			x: x + (left + fill) / 2,
			y,
			w: Math.max(fill - left, h),
			h,
			r: h / 2
		}, accent);
		this.lens.strain = .0026 * Math.abs(o);
		drawThumb(p, this.lens, x + o, y - .5, accent, true);
		const b = p.box({
			x,
			y,
			w: this.width + 16,
			h: 44,
			r: 22
		});
		this.hit.stack(p.t.z * 10 + 2);
		const v = this.options.value();
		this.hit.aria({
			"aria-valuemin": 0,
			"aria-valuemax": 100,
			"aria-valuenow": Math.round(v * 100),
			"aria-valuetext": this.options.format?.(v) ?? `${Math.round(v * 100)}%`
		});
		this.hit.place(b.x, b.y, b.w, b.h, b.r, enabled);
		this.rest.close(p);
	}
	hide() {
		this.hit.hide();
	}
	dispose() {
		this.hit.dispose();
	}
};
var Selector = class {
	stage;
	options;
	x = 0;
	y = 0;
	w = 300;
	h = 32;
	pad = 2;
	lens;
	hits = [];
	tracker = new VelocityTracker();
	down = false;
	grab = 0;
	travelled = 0;
	startX = 0;
	bar = new Spring(0, .34, .86);
	rest;
	constructor(stage, options) {
		this.stage = stage;
		this.options = options;
		this.rest = new Rest(stage);
		this.lens = new Lens(0, {
			w: 10,
			h: 10
		}, {
			w: 10,
			h: 10
		});
		options.items.forEach((item, i) => {
			this.hits.push(new Hit(stage, {
				label: item.label,
				role: options.kind === "tabs" ? "tab" : "radio",
				onDown: (x, y, e) => this.begin(x, y, e.timeStamp),
				onMove: (x, y, e) => this.move(x, y, e.timeStamp),
				onUp: (x, y, e) => this.end(x, y, e.timeStamp),
				onTap: () => this.choose(i),
				onKey: (k) => {
					const d = k === "ArrowRight" ? 1 : k === "ArrowLeft" ? -1 : 0;
					if (!d) return false;
					const n = clamp(i + d, 0, options.items.length - 1);
					this.choose(n);
					this.hits[n].el.focus();
					return true;
				}
			}));
		});
	}
	get step() {
		return (this.w - this.pad * 2) / this.options.items.length;
	}
	at(i) {
		return -this.w / 2 + this.pad + this.step * (i + .5);
	}
	get index() {
		return Math.max(0, this.options.items.findIndex((i) => i.id === this.options.value()));
	}
	get spot() {
		return this.at(this.index);
	}
	layout(w, h, pad) {
		if (w === this.w && h === this.h && pad === this.pad && this.lens.rest.w > 10) return;
		this.w = w;
		this.h = h;
		this.pad = pad;
		const tab = this.options.kind === "tabs";
		this.lens.rest = {
			w: this.step,
			h: h - pad * 2
		};
		this.lens.raised = tab ? {
			w: this.step + 22,
			h: h + 16
		} : {
			w: this.step + 14,
			h: h + 13
		};
		this.lens.place(this.at(this.index));
	}
	choose(i) {
		const id = this.options.items[i].id;
		this.lens.release(this.at(i), this.lens.pos.velocity);
		if (id !== this.options.value()) this.options.onChange(id);
	}
	begin(x, y, t) {
		this.down = true;
		this.travelled = 0;
		this.startX = x;
		this.tracker.reset();
		this.tracker.add(t, x, y);
		const local = x - this.x;
		const inside = Math.abs(local - this.lens.pos.value) < this.step / 2;
		this.grab = inside ? local - this.lens.pos.value : 0;
		this.lens.raise();
		this.bar.tune(.3, .86).to(1);
		if (!inside) this.lens.pos.tune(.26, .86).to(this.limit(local));
		this.stage.setTouch(x, y, true);
	}
	limit(v) {
		const c = clamp(v, this.at(0), this.at(this.options.items.length - 1));
		return c + rubberband(v - c, 40, .3);
	}
	move(x, y, t) {
		if (!this.down) return;
		this.travelled = Math.max(this.travelled, Math.abs(x - this.startX));
		this.tracker.add(t, x, y);
		this.stage.setTouch(x, y, true);
		if (this.travelled > 3) this.lens.pos.tune(.13, 1).to(this.limit(x - this.x - this.grab));
	}
	end(x, y, t) {
		if (!this.down) return;
		this.down = false;
		this.stage.setTouch(x, y, false);
		this.bar.tune(.38, .86).to(0);
		const [vx] = this.tracker.get(t);
		const base = this.travelled > 3 ? this.lens.pos.target + project(vx, .985) : x - this.x;
		const i = clamp(Math.round((base + this.w / 2 - this.pad) / this.step - .5), 0, this.options.items.length - 1);
		this.choose(i);
		this.lens.lower();
	}
	update(dt) {
		this.rest.begin();
		if (!this.down) {
			const goal = this.at(this.index);
			if (Math.abs(this.lens.pos.target - goal) > .01) this.lens.release(goal);
		}
		let a = this.lens.step(dt);
		a = this.bar.step(dt) || a;
		this.rest.note(a);
		return a;
	}
	draw(p, x = this.x, y = this.y, enabled = true) {
		this.x = p.t.x + x * p.t.s;
		if (this.rest.replay(p, x, y, enabled)) return;
		const dark = p.stage.dark.value;
		const { items, kind } = this.options;
		const lift = clamp(this.lens.lift.value);
		const b = this.lens.box(y);
		b.x += x;
		const world = p.box(b);
		const inkDark = p.t.ink[0];
		if (kind === "segmented") p.rect({
			x,
			y,
			w: this.w,
			h: this.h,
			r: this.h / 2
		}, [
			.463,
			.463,
			.502,
			lerp(.14, .28, dark)
		]);
		const flat = 1 - smooth(0, .6, lift);
		if (kind === "segmented") {
			if (flat > 0) {
				p.push({ alpha: flat });
				p.shadow({
					...b,
					y: b.y + 2
				}, [
					0,
					0,
					0,
					.13
				], 8);
				p.rect(b, [
					lerp(1, .39, dark),
					lerp(1, .39, dark),
					lerp(1, .4, dark),
					1
				]);
				p.pop();
			}
		} else if (flat > 0 && enabled) p.rect(b, [
			inkDark,
			inkDark,
			inkDark,
			lerp(.11, .1, inkDark) * flat
		]);
		items.forEach((item, i) => {
			const cx = x + this.at(i);
			if (kind === "segmented") {
				const near = clamp(1 - Math.abs(cx - b.x) / this.step);
				p.text(item.label, cx, y, {
					size: 14,
					weight: near > .5 ? 600 : 500,
					align: "center"
				});
			} else {
				const accent = p.vivid("blue", inkDark);
				const soft = [
					p.t.ink[0],
					p.t.ink[1],
					p.t.ink[2],
					lerp(.78, .96, inkDark)
				];
				const s = 1 + .12 * clamp(1 - Math.abs(cx - b.x) / (this.step * .9)) * lift;
				if (item.icon && (enabled || i !== this.index)) p.icon(item.icon, cx, y - 7.5, {
					size: 27,
					scale: s,
					color: soft,
					color2: accent,
					reveal: world,
					vibrancy: .1 * inkDark
				});
				p.text(item.label, cx, y + 16.5, {
					size: 10,
					weight: 600,
					align: "center",
					color: soft,
					color2: accent,
					reveal: world
				});
			}
			const h = p.box({
				x: cx,
				y,
				w: this.step,
				h: Math.max(this.h, 40),
				r: this.h / 2
			});
			const hit = this.hits[i];
			hit.stack(p.t.z * 10 + 2);
			hit.aria(kind === "tabs" ? { "aria-selected": i === this.index } : { "aria-checked": i === this.index });
			hit.place(h.x, h.y, h.w, h.h, h.r, enabled);
		});
		if (lift > .004) {
			const m = this.lens.material(p.stage, [
				0,
				0,
				0,
				.6
			], [
				1,
				1,
				1,
				0
			]);
			m.opacity = smooth(0, .5, lift);
			m.black = lerp(.02, .03, inkDark);
			p.glass({
				shapes: [b],
				smooth: .001,
				material: m,
				glow: QUIET
			}, p.t.z + 1);
		}
		this.rest.close(p);
	}
	hide() {
		this.hits.forEach((h) => h.hide());
	}
	dispose() {
		this.hits.forEach((h) => h.dispose());
	}
};
var Stepper = class {
	options;
	x = 0;
	y = 0;
	flash = [new Spring(0, .25, 1), new Spring(0, .25, 1)];
	hits;
	timer = 0;
	rest;
	constructor(stage, options) {
		this.options = options;
		this.rest = new Rest(stage);
		const bump = (d) => {
			const next = clamp(options.value() + d, options.min, options.max);
			if (next !== options.value()) options.onChange(next);
			stage.wake();
		};
		this.hits = [-1, 1].map((d, i) => new Hit(stage, {
			label: `${d < 0 ? "Decrease" : "Increase"} ${options.label}`,
			onDown: () => {
				this.flash[i].tune(.12, 1).to(1);
				bump(d);
				let wait = 420;
				const again = () => {
					bump(d);
					wait = Math.max(60, wait * .72);
					this.timer = window.setTimeout(again, wait);
				};
				this.timer = window.setTimeout(again, wait);
			},
			onUp: () => {
				clearTimeout(this.timer);
				this.flash[i].tune(.35, 1).to(0);
			},
			onTap: () => bump(d)
		}));
	}
	update(dt) {
		this.rest.begin();
		let a = this.flash[0].step(dt);
		a = this.flash[1].step(dt) || a;
		this.rest.note(a);
		return a;
	}
	draw(p, x = this.x, y = this.y, enabled = true) {
		if (this.rest.replay(p, x, y, enabled)) return;
		const dark = p.stage.dark.value;
		const { value, min, max } = this.options;
		const v = value();
		p.rect({
			x,
			y,
			w: 94,
			h: 32,
			r: 16
		}, [
			.463,
			.463,
			.502,
			lerp(.14, .28, dark)
		]);
		const c = p.t.ink[0];
		this.flash.forEach((f, i) => {
			if (f.value > .01) p.rect({
				x: x + (i ? 23.5 : -23.5),
				y,
				w: 43,
				h: 28,
				r: 14
			}, [
				c,
				c,
				c,
				.12 * f.value
			]);
		});
		p.rect({
			x,
			y,
			w: 1,
			h: 18,
			r: .5
		}, [
			c,
			c,
			c,
			.2
		]);
		p.icon("minus", x - 23.5, y, {
			size: 19,
			alpha: v <= min ? .3 : 1
		});
		p.icon("plus", x + 23.5, y, {
			size: 19,
			alpha: v >= max ? .3 : 1
		});
		this.hits.forEach((h, i) => {
			const b = p.box({
				x: x + (i ? 23.5 : -23.5),
				y,
				w: 47,
				h: 40,
				r: 16
			});
			h.stack(p.t.z * 10 + 2);
			h.place(b.x, b.y, b.w, b.h, b.r, enabled);
		});
		this.rest.close(p);
	}
	hide() {
		this.hits.forEach((h) => h.hide());
	}
	dispose() {
		this.hits.forEach((h) => h.dispose());
	}
};
export { smooth as C, typefaces as E, rubberband as S, customIcons as T, VelocityTracker as _, Toggle as a, motion as b, Hit as c, colors as d, lensMaterial as f, Spring as g, Scroll as h, Stepper as i, Painter as l, resolveMaterial as m, Selector as n, Rest as o, mixMaterial as p, Slider as r, Press as s, Lens as t, Stage as u, clamp as v, cornerParams as w, project as x, lerp as y };
