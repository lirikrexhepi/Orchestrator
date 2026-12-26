import { C as smooth, b as motion, g as Spring, m as resolveMaterial, s as Press, u as Stage, v as clamp, w as cornerParams, y as lerp } from "./engine-cBfVNddF.js";
// src/dom/ticker.ts
var jobs = /* @__PURE__ */ new Set();
var raf = 0;
var last = 0;
var tick = (now) => {
	raf = 0;
	const dt = Math.min(Math.max((now - last) / 1e3, .001), .05);
	last = now;
	for (const job of jobs) if (!job(dt)) jobs.delete(job);
	if (jobs.size) raf = requestAnimationFrame(tick);
};
function animate(job) {
	jobs.add(job);
	if (raf) return;
	last = performance.now();
	raf = requestAnimationFrame(tick);
}
function halt(job) {
	jobs.delete(job);
}
// src/dom/gel.ts
var still = {
	x: 0,
	y: 0,
	w: 1,
	h: 1
};
var alive = /* @__PURE__ */ new WeakMap();
var watchers = /* @__PURE__ */ new Set();
var gelOf = (el) => alive.get(el);
function onGel(watch) {
	watchers.add(watch);
	return () => void watchers.delete(watch);
}
var Gel = class {
	el;
	press = new Press();
	pose = still;
	rest = {
		x: 0,
		y: 0,
		w: 1,
		h: 1,
		r: 0
	};
	centre = {
		x: 0,
		y: 0
	};
	strength = 1;
	lit = false;
	split = false;
	light = true;
	drag = true;
	constructor(el) {
		this.el = el;
	}
	measure() {
		const r = this.el.getBoundingClientRect();
		const p = this.pose;
		this.rest.w = Math.max(r.width / p.w, 1);
		this.rest.h = Math.max(r.height / p.h, 1);
		this.centre.x = r.left + r.width / 2 - p.x;
		this.centre.y = r.top + r.height / 2 - p.y;
		const mode = this.el.dataset.gel ?? "";
		this.light = !mode.includes("dim");
		this.drag = !mode.includes("fixed");
		const long = Math.max(this.rest.w, this.rest.h);
		if (long > 180) this.drag = false;
		this.strength = mode.includes("soft") ? .35 : clampStrength(long);
		if (this.pose === still) this.split = this.el.style.transform !== "";
	}
	begin(x, y) {
		this.measure();
		this.press.begin(x - this.centre.x, y - this.centre.y);
		this.run();
	}
	move(x, y) {
		if (!this.drag) return;
		this.press.move(x - this.centre.x, y - this.centre.y);
		this.run();
	}
	end() {
		if (!this.press.down) return;
		this.press.end();
		this.run();
	}
	kick(strength = 4) {
		this.measure();
		this.press.kick(strength);
		this.run();
	}
	run() {
		alive.set(this.el, this);
		animate(this.step);
		for (const watch of watchers) watch(this.el);
	}
	place(x, y, w, h) {
		const s = this.el.style;
		if (this.split) {
			s.translate = `${x.toFixed(2)}px ${y.toFixed(2)}px`;
			s.scale = `${w.toFixed(5)} ${h.toFixed(5)}`;
		} else s.transform = `translate(${x.toFixed(2)}px, ${y.toFixed(2)}px) scale(${w.toFixed(5)}, ${h.toFixed(5)})`;
	}
	step = (dt) => {
		const active = this.press.step(dt) && this.el.isConnected;
		const { w, h } = this.rest;
		if (active) {
			const { box } = this.press.apply(this.rest, this.strength);
			this.pose = {
				x: box.x,
				y: box.y,
				w: box.w / w,
				h: box.h / h
			};
			this.place(box.x, box.y, this.pose.w, this.pose.h);
		} else {
			this.pose = still;
			const s = this.el.style;
			if (this.split) s.translate = s.scale = "";
			else s.transform = "";
			alive.delete(this.el);
		}
		this.shine(active);
		for (const watch of watchers) watch(this.el);
		return active;
	};
	shine(active) {
		const s = this.el.style;
		const l = this.press.light;
		if (!this.light || !active || l.strength < .002) {
			if (!this.lit) return;
			this.lit = false;
			this.el.removeAttribute("data-lit");
			for (const k of [
				"--gel-x",
				"--gel-y",
				"--gel-glow"
			]) s.removeProperty(k);
			return;
		}
		if (!this.lit) {
			this.lit = true;
			this.el.setAttribute("data-lit", "");
		}
		s.setProperty("--gel-x", `${(l.x + this.rest.w / 2).toFixed(1)}px`);
		s.setProperty("--gel-y", `${(l.y + this.rest.h / 2).toFixed(1)}px`);
		s.setProperty("--gel-glow", l.strength.toFixed(3));
	}
	halt() {
		halt(this.step);
	}
};
var clampStrength = (long) => long <= 64 ? 1 : Math.max(.25, 64 / long);
var CONTROL = "button, a, input, textarea, select, [role=\"button\"], [contenteditable=\"true\"], [data-gel]";
var gelRegistry = /* @__PURE__ */ new WeakMap();
function installGels(root = document) {
	const existing = gelRegistry.get(root);
	if (existing) {
		existing.count += 1;
		return existing.release;
	}
	const off = new AbortController();
	const o = {
		capture: true,
		passive: true,
		signal: off.signal
	};
	let held = null;
	const target = (e) => {
		const hit = e.target?.closest?.(CONTROL);
		if (!hit || hit.dataset.gel === void 0 || hit.matches(":disabled, [aria-disabled=\"true\"]")) return null;
		return hit;
	};
	const release = () => {
		held?.end();
		held = null;
	};
	root.addEventListener("pointerdown", (e) => {
		release();
		if (e.button !== 0 || !e.isPrimary) return;
		const el = target(e);
		if (!el) return;
		held = alive.get(el) ?? new Gel(el);
		held.begin(e.clientX, e.clientY);
	}, o);
	root.addEventListener("pointermove", (e) => held?.move(e.clientX, e.clientY), o);
	for (const type of [
		"pointerup",
		"pointercancel",
		"dragstart"
	]) root.addEventListener(type, release, o);
	root.addEventListener("keydown", (e) => {
		if (e.repeat || e.key !== "Enter" && e.key !== " ") return;
		const el = target(e);
		if (el && el === e.target) (alive.get(el) ?? new Gel(el)).kick();
	}, o);
	root.defaultView?.addEventListener("blur", release, o);
	const entry = {
		count: 1,
		release: () => {
			entry.count -= 1;
			if (entry.count > 0) return;
			gelRegistry.delete(root);
			release();
			off.abort();
		}
	};
	gelRegistry.set(root, entry);
	return entry.release;
}
// src/dom/layer.ts
var FOLLOW = 900;
var QUIET = 14;
var FADE = 320;
var Pane = class {
	layer;
	el;
	options;
	seat = {
		box: {
			x: 0,
			y: 0,
			w: 0,
			h: 0,
			r: 0
		},
		alpha: 0
	};
	chain = [];
	constructor(layer, el, options) {
		this.layer = layer;
		this.el = el;
		this.options = options;
	}
	update(options) {
		this.options = options;
		this.layer.follow(80);
	}
	remove() {
		this.layer.drop(this);
	}
};
var GlassLayer = class {
	host;
	stage;
	canvas = document.createElement("canvas");
	panes = /* @__PURE__ */ new Set();
	backdrop;
	image = null;
	wanted = null;
	until = 0;
	quiet = 0;
	born = 0;
	shown = 1;
	origin = {
		x: 0,
		y: 0
	};
	off = new AbortController();
	sizes = new ResizeObserver(() => this.follow());
	styles = new MutationObserver(() => this.follow());
	gone = false;
	tones = /* @__PURE__ */ new Map();
	owned = /* @__PURE__ */ new Set();
	unwatch;
	onReady;
	constructor(host, options) {
		this.host = host;
		const c = this.canvas;
		c.setAttribute("aria-hidden", "true");
		c.style.cssText = "position:absolute;inset:0;width:100%;height:100%;pointer-events:none;z-index:0";
		host.prepend(c);
		this.backdrop = options.backdrop;
		let ready = false;
		try {
			this.stage = new Stage(c, document.createElement("div"), {
				host,
				tilt: options.tilt ?? false,
				layout: () => ready && this.follow(200),
				restored: () => this.reload(),
				frame: (p) => this.frame(p)
			});
		} catch (reason) {
			c.remove();
			throw reason;
		}
		ready = true;
		Object.assign(this.stage.tuning, options.tuning);
		this.stage.dark.snap(options.dark === false ? 0 : 1);
		const o = {
			capture: true,
			passive: true,
			signal: this.off.signal
		};
		const nudge = () => this.follow();
		for (const type of [
			"transitionrun",
			"animationstart",
			"pointerdown",
			"pointerup",
			"keydown",
			"dragstart",
			"dragend"
		]) document.addEventListener(type, nudge, o);
		this.unwatch = onGel((el) => {
			if (this.owned.has(el)) this.follow(120);
		});
		this.setBackdrop(options.backdrop);
	}
	setDark(on) {
		this.stage.setDark(on);
		this.tones.clear();
	}
	setBackdrop(backdrop) {
		this.backdrop = backdrop;
		const src = backdrop.image ?? null;
		if (src !== this.wanted) {
			this.wanted = src;
			if (src) this.load(src);
		}
		this.stage.wake();
	}
	async load(src) {
		try {
			const img = new Image();
			img.decoding = "async";
			img.src = src;
			await img.decode();
			const most = Math.max(this.stage.canvas.width, this.stage.canvas.height, 1280);
			const k = Math.min(1, most / Math.max(img.naturalWidth, img.naturalHeight));
			const source = await createImageBitmap(img, {
				resizeWidth: Math.max(1, Math.round(img.naturalWidth * k)),
				resizeHeight: Math.max(1, Math.round(img.naturalHeight * k)),
				resizeQuality: "high"
			});
			if (this.gone || src !== this.wanted) return source.close();
			const old = this.image;
			this.image = {
				src,
				source,
				w: source.width,
				h: source.height,
				texture: this.stage.renderer.imageTexture(source, old?.texture)
			};
			old?.source.close();
			if (!old && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
				this.born = performance.now();
				this.shown = 0;
			}
			this.stage.wake();
			this.onReady?.();
		} catch {
			if (src === this.wanted) this.wanted = null;
		}
	}
	reload() {
		if (this.image) this.image.texture = this.stage.renderer.imageTexture(this.image.source);
		this.follow();
	}
	add(el, options) {
		const pane = new Pane(this, el, options);
		this.panes.add(pane);
		this.owned.add(el);
		for (let n = el; n && n !== this.host.parentElement && n !== document.body; n = n.parentElement) pane.chain.push(n);
		this.observe();
		this.follow();
		return pane;
	}
	drop(pane) {
		if (!this.panes.delete(pane)) return;
		this.owned.delete(pane.el);
		this.observe();
		this.stage.wake();
	}
	observe() {
		this.sizes.disconnect();
		this.styles.disconnect();
		const seen = /* @__PURE__ */ new Set();
		for (const pane of this.panes) {
			this.sizes.observe(pane.el);
			for (const n of pane.chain) {
				if (n === this.host || n === pane.el || seen.has(n)) continue;
				seen.add(n);
				this.sizes.observe(n);
				this.styles.observe(n, {
					attributes: true,
					attributeFilter: [
						"style",
						"class",
						"hidden"
					],
					childList: true
				});
			}
		}
	}
	follow(ms = FOLLOW) {
		if (this.gone) return;
		this.until = Math.max(this.until, performance.now() + ms);
		this.quiet = 0;
		this.stage.stir();
	}
	sit(pane) {
		const { el, options, seat } = pane;
		const r = el.getBoundingClientRect();
		let alpha = r.width > 1 && r.height > 1 ? 1 : 0;
		let corner = options.radius ?? 0;
		if (alpha) for (const n of pane.chain) {
			const s = getComputedStyle(n);
			if (n === el && options.radius === void 0) corner = parseFloat(s.borderTopLeftRadius) || 0;
			if (s.visibility === "hidden" || s.display === "none") alpha = 0;
			else if (s.opacity !== "1") alpha *= parseFloat(s.opacity);
			if (!alpha) break;
		}
		const pose = gelOf(el)?.pose;
		const scale = el.offsetWidth ? r.width / el.offsetWidth / (pose?.w ?? 1) : 1;
		const b = seat.box;
		const x = r.left + r.width / 2 - this.origin.x;
		const y = r.top + r.height / 2 - this.origin.y;
		const round = Math.min(corner * scale, r.width / 2, r.height / 2);
		if (!(Math.abs(b.x - x) + Math.abs(b.y - y) + Math.abs(b.w - r.width) + Math.abs(b.h - r.height) + Math.abs(b.r - round) > .01 || Math.abs(seat.alpha - alpha) > .001)) return false;
		b.x = x;
		b.y = y;
		b.w = r.width;
		b.h = r.height;
		b.r = round;
		seat.alpha = alpha;
		return true;
	}
	material(o) {
		const dark = this.stage.dark.value;
		const key = `${o.kind ?? "regular"}|${dark}|${o.tint?.join() ?? ""}|${o.tone ? JSON.stringify(o.tone) : ""}|${o.opacity ?? 1}`;
		let m = this.tones.get(key);
		if (!m) {
			if (this.tones.size > 64) this.tones.clear();
			m = {
				...resolveMaterial(o.kind ?? "regular", dark, this.stage.style, this.stage.tuning, o.tint),
				...o.tone
			};
			m.opacity = o.opacity ?? 1;
			this.tones.set(key, m);
		}
		return m;
	}
	paint(p) {
		const { width: w, height: h } = this.stage;
		const { color, strength = 1 } = this.backdrop;
		const full = {
			x: w / 2,
			y: h / 2,
			w: w + 4,
			h: h + 4,
			r: 0
		};
		const img = this.image;
		if (!img || !this.wanted) {
			p.rect(full, color);
			return;
		}
		const k = Math.max(w / img.w, h / img.h);
		p.image(img.texture, {
			x: w / 2,
			y: h / 2,
			w: img.w * k,
			h: img.h * k,
			r: 0
		});
		const [top, bottom] = (typeof strength === "number" ? [strength, strength] : strength).map((v) => v * this.shown);
		if (top >= 1 && bottom >= 1) return;
		const veil = (a) => [
			color[0],
			color[1],
			color[2],
			1 - a
		];
		p.rect({
			x: w / 2,
			y: h / 2,
			w,
			h,
			r: 0
		}, veil(top), { color2: veil(bottom) });
	}
	frame(p) {
		if (this.shown < 1) {
			const t = Math.min(1, (performance.now() - this.born) / FADE);
			this.shown = 1 - (1 - t) ** 3;
			this.stage.epoch++;
		}
		const fading = this.shown < 1;
		this.paint(p);
		const watching = performance.now() < this.until;
		let moved = false;
		if (watching) {
			const o = this.host.getBoundingClientRect();
			this.origin.x = o.left;
			this.origin.y = o.top;
			for (const pane of this.panes) moved = this.sit(pane) || moved;
			this.quiet = moved ? 0 : this.quiet + 1;
		}
		p.push({ z: 10 });
		const groups = /* @__PURE__ */ new Map();
		for (const pane of this.panes) {
			const { seat, options } = pane;
			if (seat.alpha < .004) continue;
			if (options.group) {
				const list = groups.get(options.group);
				if (list) list.push(pane);
				else groups.set(options.group, [pane]);
			} else this.slab(p, [pane]);
		}
		for (const list of groups.values()) this.slab(p, list);
		p.pop();
		return fading || watching && this.quiet < QUIET;
	}
	slab(p, list) {
		const first = list[0];
		const m = this.material(first.options);
		let glow;
		let energy = 0;
		for (const { el, seat } of list) {
			const press = gelOf(el)?.press;
			if (!press) continue;
			const l = press.light;
			if (l.strength < .004) continue;
			const k = this.stage.tuning.glow;
			energy = Math.max(energy, press.energy * k * Math.min(1, 100 / Math.max(seat.box.w, seat.box.h)) * (1 - .7 * this.stage.dark.value));
			if (!glow || l.strength > glow.strength) glow = {
				x: seat.box.x + l.x,
				y: seat.box.y + l.y,
				strength: l.strength * k,
				radius: l.radius
			};
		}
		const own = m.energy;
		m.energy = own + energy;
		p.push({ alpha: Math.max(...list.map((q) => q.seat.alpha)) });
		p.glass({
			shapes: list.map((q) => q.seat.box),
			smooth: list.length > 1 ? first.options.blend ?? 12 : .001,
			material: m,
			glow
		});
		p.pop();
		m.energy = own;
	}
	dispose() {
		this.gone = true;
		this.off.abort();
		this.unwatch();
		this.sizes.disconnect();
		this.styles.disconnect();
		this.panes.clear();
		this.image?.source.close();
		this.stage.dispose();
		this.canvas.remove();
	}
};
// src/dom/squircle.ts
var native = typeof CSS !== "undefined" && CSS.supports("corner-shape", "superellipse(1.5)");
var pair = [0, 0];
var radii = /* @__PURE__ */ new WeakMap();
var sizes = null;
function roundTo(el, radius, w, h) {
	if (!native || w <= 0 || h <= 0) {
		el.style.borderRadius = `${radius}px`;
		return;
	}
	cornerParams(radius, w, h, pair);
	el.style.borderRadius = `${pair[0].toFixed(2)}px`;
	el.style.setProperty("corner-shape", `superellipse(${Math.log2(pair[1]).toFixed(3)})`);
}
function squircle(el, radius) {
	roundTo(el, radius, el.offsetWidth, el.offsetHeight);
	if (!native) return () => {};
	sizes ??= new ResizeObserver((entries) => {
		for (const { target } of entries) {
			const r = radii.get(target);
			const node = target;
			if (r !== void 0) roundTo(node, r, node.offsetWidth, node.offsetHeight);
		}
	});
	radii.set(el, radius);
	sizes.observe(el);
	return () => {
		radii.delete(el);
		sizes?.unobserve(el);
		el.style.removeProperty("corner-shape");
		el.style.borderRadius = `${radius}px`;
	};
}
// src/dom/morph.ts
var rectOf = (el) => {
	const r = el.getBoundingClientRect();
	const p = gelOf(el)?.pose;
	const w = r.width / (p?.w ?? 1);
	const h = r.height / (p?.h ?? 1);
	return {
		x: r.left + r.width / 2 - (p?.x ?? 0),
		y: r.top + r.height / 2 - (p?.y ?? 0),
		w,
		h
	};
};
var Morph = class {
	parts;
	options;
	progress = new Spring(0, .36, .9);
	x = new Spring(0, .34, .9);
	y = new Spring(0, .34, .9);
	w = new Spring(0, .36, .86);
	h = new Spring(0, .4, .84);
	from = {
		x: 0,
		y: 0,
		w: 0,
		h: 0
	};
	to = {
		x: 0,
		y: 0,
		w: 0,
		h: 0
	};
	round = 0;
	opened = false;
	hid = null;
	constructor(parts, options) {
		this.parts = parts;
		this.options = options;
		const { panel } = parts;
		if (getComputedStyle(panel).position === "static") panel.style.position = "relative";
	}
	measure() {
		const { panel, trigger } = this.parts;
		const p = panel.getBoundingClientRect();
		this.to = {
			x: p.width / 2,
			y: p.height / 2,
			w: p.width,
			h: p.height
		};
		if (trigger?.isConnected) {
			const t = rectOf(trigger);
			this.from = {
				x: t.x - p.left,
				y: t.y - p.top,
				w: t.w,
				h: t.h
			};
			this.round = Math.min(parseFloat(getComputedStyle(trigger).borderTopLeftRadius) || 8, t.w / 2, t.h / 2);
		} else {
			const [ox, oy] = this.options.origin ?? [.5, 0];
			const w = p.width * .82;
			const h = p.height * .6;
			this.from = {
				x: lerp(w / 2, p.width - w / 2, ox),
				y: lerp(h / 2, p.height - h / 2, oy),
				w,
				h
			};
			this.round = this.options.radius;
		}
	}
	open() {
		this.opened = true;
		this.measure();
		const { trigger } = this.parts;
		if (motion.reduced) {
			this.snap(this.to);
			this.progress.snap(1);
		} else {
			if (this.progress.value < .001) this.snap(this.from);
			this.progress.tune(.36, .9).to(1);
			this.x.tune(.34, .9).to(this.to.x);
			this.y.tune(.34, .9).to(this.to.y);
			this.w.tune(.36, .86).to(this.to.w);
			this.h.tune(.4, .84).to(this.to.h);
		}
		if (trigger && !this.options.keepTrigger) {
			this.hid = trigger;
			trigger.style.opacity = "0";
		}
		this.draw();
		animate(this.step);
	}
	close() {
		this.opened = false;
		this.measure();
		if (motion.reduced) this.progress.snap(0);
		else {
			this.progress.tune(.28, 1).to(0);
			this.x.tune(.3, .92).to(this.from.x);
			this.y.tune(.3, .92).to(this.from.y);
			this.w.tune(.3, .92).to(this.from.w);
			this.h.tune(.27, .94).to(this.from.h);
		}
		animate(this.step);
	}
	resize() {
		if (!this.opened) return;
		const r = this.parts.panel.getBoundingClientRect();
		if (Math.abs(r.width - this.to.w) < .5 && Math.abs(r.height - this.to.h) < .5) return;
		this.to = {
			x: r.width / 2,
			y: r.height / 2,
			w: r.width,
			h: r.height
		};
		this.x.to(this.to.x);
		this.y.to(this.to.y);
		this.w.to(this.to.w);
		this.h.to(this.to.h);
		animate(this.step);
	}
	snap(s) {
		this.x.snap(s.x);
		this.y.snap(s.y);
		this.w.snap(s.w);
		this.h.snap(s.h);
	}
	step = (dt) => {
		let a = this.progress.step(dt);
		a = this.x.step(dt) || a;
		a = this.y.step(dt) || a;
		a = this.w.step(dt) || a;
		a = this.h.step(dt) || a;
		if (!this.opened && this.progress.value < .004 && Math.abs(this.w.value - this.from.w) < 1.5 && Math.abs(this.h.value - this.from.h) < 1.5) a = false;
		if (a) {
			this.draw();
			return true;
		}
		this.rest();
		return false;
	};
	draw() {
		const { skin, body } = this.parts;
		const p = clamp(this.progress.value);
		const w = Math.max(this.w.value, 1);
		const h = Math.max(this.h.value, 1);
		const left = this.x.value - w / 2;
		const top = this.y.value - h / 2;
		const r = Math.min(lerp(this.round, this.options.radius, smooth(0, .62, p)), w / 2, h / 2);
		const s = skin.style;
		s.inset = "auto";
		s.left = `${left.toFixed(2)}px`;
		s.top = `${top.toFixed(2)}px`;
		s.width = `${w.toFixed(2)}px`;
		s.height = `${h.toFixed(2)}px`;
		roundTo(skin, r, w, h);
		s.opacity = this.opened ? "1" : clamp(p * 6).toFixed(3);
		const c = body.style;
		c.clipPath = `inset(${top.toFixed(2)}px ${(this.to.w - left - w).toFixed(2)}px ${(this.to.h - top - h).toFixed(2)}px ${left.toFixed(2)}px round ${r.toFixed(2)}px)`;
		c.opacity = smooth(.18, .8, p).toFixed(3);
	}
	rest() {
		const { skin, body } = this.parts;
		if (this.opened) {
			const s = skin.style;
			s.inset = "0";
			s.left = s.top = s.right = s.bottom = "0";
			s.width = s.height = "auto";
			roundTo(skin, this.options.radius, this.to.w, this.to.h);
			s.opacity = body.style.opacity = "1";
			body.style.clipPath = "";
		} else this.reveal();
		this.options.settled?.(this.opened);
	}
	reveal() {
		if (this.hid) this.hid.style.opacity = "";
		this.hid = null;
	}
	dispose() {
		halt(this.step);
		this.reveal();
	}
};
export { Gel as a, onGel as c, Pane as i, animate as l, squircle as n, gelOf as o, GlassLayer as r, installGels as s, Morph as t, halt as u };
