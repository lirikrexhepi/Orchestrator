import { C as smooth, E as typefaces, S as rubberband, T as customIcons, _ as VelocityTracker, a as Toggle, b as motion, c as Hit, d as colors, f as lensMaterial, g as Spring, h as Scroll, i as Stepper, l as Painter, m as resolveMaterial, n as Selector, o as Rest, p as mixMaterial, r as Slider, s as Press, t as Lens, u as Stage, v as clamp, x as project, y as lerp } from "./engine-cBfVNddF.js";
// src/liquid/blob.ts
var Blob = class {
	x;
	y;
	w;
	h;
	radius;
	swell = new Spring(0, .4, .86);
	springs;
	goal;
	dying = false;
	fresh = false;
	mate;
	charge = 0;
	flexed;
	delay = 0;
	energy = 0;
	constructor(b) {
		this.x = new Spring(b.x);
		this.y = new Spring(b.y);
		this.w = new Spring(b.w);
		this.h = new Spring(b.h);
		this.radius = new Spring(b.r);
		this.goal = { ...b };
		this.springs = [
			this.x,
			this.y,
			this.w,
			this.h,
			this.radius,
			this.swell
		];
	}
	snap(b) {
		this.goal = { ...b };
		this.x.snap(b.x);
		this.y.snap(b.y);
		this.w.snap(b.w);
		this.h.snap(b.h);
		this.radius.snap(b.r);
		this.swell.snap(0);
		this.charge = 0;
	}
	flow(b, f) {
		const g = this.goal;
		if (g.x === b.x && g.y === b.y && g.w === b.w && g.h === b.h && g.r === b.r) return;
		this.goal = { ...b };
		const steer = (centre, size, at, length, across) => {
			const shrink = length < size.value - .5;
			centre.tune(f.response, f.damping).to(at);
			const own = size === this.h && f.height || f.size;
			if (own) size.tune(own.response, own.damping).to(length);
			else if (shrink) size.tune(f.response * 1.35, Math.min(1, f.damping + .13)).to(length);
			else if (this.fresh && across) size.tune(f.response * 1.2, f.damping).to(length);
			else size.tune(f.response, f.damping).to(length);
		};
		steer(this.x, this.w, b.x, b.w, b.w < b.h && b.w < 80);
		steer(this.y, this.h, b.y, b.h, b.h <= b.w && b.h < 80);
		this.radius.tune(f.response, 1).to(b.r);
	}
	pulse(strength = 1) {
		this.charge += 80 * strength * motion.travel;
	}
	carry(dt, share) {
		const m = this.mate;
		if (!m || this.delay > 0) return;
		const weight = Math.min(this.w.value * this.h.value / Math.max(m.w.value * m.h.value, 1), 1.5);
		const k = 2.4 * dt * share * weight;
		m.x.velocity += this.x.velocity * k;
		m.y.velocity += this.y.velocity * k;
	}
	step(dt) {
		if (this.delay > 0) {
			this.delay -= dt;
			return true;
		}
		let active = false;
		if (this.charge > .5) {
			const spent = this.charge * (1 - Math.exp(-dt / .045));
			this.charge -= spent;
			this.swell.velocity += spent;
		}
		for (const s of this.springs) active = s.step(dt) || active;
		return active;
	}
	get moving() {
		if (this.delay > 0) return true;
		for (let i = 0; i < 4; i++) {
			const s = this.springs[i];
			if (Math.abs(s.value - s.target) > 1.2 || Math.abs(s.velocity) > 40) return true;
		}
		return false;
	}
	get speed() {
		if (this.delay > 0) return 0;
		return Math.max(Math.abs(this.x.velocity) + Math.abs(this.w.velocity) / 2, Math.abs(this.y.velocity) + Math.abs(this.h.velocity) / 2);
	}
	get target() {
		return this.goal;
	}
	get box() {
		const wide = this.w.value >= this.h.value;
		const capsule = this.radius.value >= Math.min(this.w.value, this.h.value) / 2 - .5;
		const w = Math.max(this.w.value + (wide ? 0 : this.swell.value), 2);
		const h = Math.max(this.h.value + (wide ? this.swell.value : 0), 2);
		const side = Math.min(w, h) / 2;
		return {
			x: this.x.value,
			y: this.y.value,
			w,
			h,
			r: Math.max(2, capsule ? side : Math.min(this.radius.value, side))
		};
	}
};
// src/liquid/surface.ts
var DEFAULT_FLOW = {
	response: .39,
	damping: .82
};
var Surface = class Surface {
	stage;
	options;
	x = 0;
	y = 0;
	z;
	visible = true;
	state;
	scheme = new Spring(0, .7, 1);
	calm = new Spring(0, .7, 1);
	children;
	parts = /* @__PURE__ */ new Map();
	views = /* @__PURE__ */ new Map();
	hits = /* @__PURE__ */ new Map();
	presses = /* @__PURE__ */ new Map();
	goo = new Spring(0, .5, 1);
	scrim = new Spring(0, .4, 1);
	blend = new Spring(1, .2, 1);
	spacing = new Spring(6, .4, 1);
	origin;
	material;
	raised = false;
	spec;
	first = true;
	snapNext = false;
	turned = false;
	hold = 0;
	stamp = 0;
	hot = null;
	held = false;
	dragged = false;
	refocus = false;
	at = {
		x: 0,
		y: 0
	};
	timer = 0;
	active = null;
	veil;
	schemeKnown = false;
	rest;
	busy = true;
	goal;
	px = NaN;
	py = NaN;
	elements = /* @__PURE__ */ new Map();
	constructor(stage, options) {
		this.stage = stage;
		this.options = options;
		this.state = options.initial;
		this.rest = new Rest(stage);
		this.z = options.z ?? 10;
		this.children = options.children ?? [];
		addEventListener("keydown", this.escape);
	}
	escape = (e) => {
		if (e.key === "Escape" && this.visible && this.spec?.dismiss) this.go(this.spec.dismiss);
	};
	define(name, state) {
		this.options.states[name] = state;
		return this;
	}
	go(state) {
		if (state === this.state || !this.options.states[state]) return;
		const previous = this.state;
		this.state = state;
		if (this.material) this.origin = { ...this.material };
		this.blend.snap(0).to(1);
		this.turned = true;
		for (const p of this.presses.values()) p.douse();
		this.options.onChange?.(state, previous);
		this.stage.wake();
	}
	settle() {
		this.snapNext = true;
		this.rest.disturb();
	}
	kick(part, strength = 5) {
		for (const id of part ? [part] : this.parts.keys()) this.press(id).kick(strength);
		this.rest.disturb();
	}
	toLocal(x, y) {
		return {
			x: x - this.x,
			y: y - this.y
		};
	}
	get level() {
		return this.raised ? this.z + 60 : this.z;
	}
	get lifted() {
		return !!this.spec?.elevated;
	}
	get settled() {
		return this.goo.value < .02;
	}
	box(part) {
		const b = this.parts.get(part)?.box;
		return b && {
			...b,
			x: b.x + this.x,
			y: b.y + this.y
		};
	}
	press(part) {
		let p = this.presses.get(part);
		if (!p) {
			p = new Press();
			this.presses.set(part, p);
		}
		return p;
	}
	nearest(b, exclude) {
		let best;
		let bd = 1e400;
		for (const [id, blob] of this.parts) {
			if (id === exclude || blob.dying) continue;
			const c = blob.box;
			const dx = Math.max(Math.abs(c.x - b.x) - c.w / 2, 0);
			const dy = Math.max(Math.abs(c.y - b.y) - c.h / 2, 0);
			const d = dx * dx + dy * dy;
			if (d < bd) {
				bd = d;
				best = blob;
			}
		}
		return best;
	}
	static seed(source, target, k) {
		const size = Math.max(4, Math.min(source.w, source.h, target.w * 1.2, target.h * 1.2) * k);
		const rx = Math.max(source.w / 2 - size / 2 - 1, 0) * smooth(40, 90, source.w);
		const ry = Math.max(source.h / 2 - size / 2 - 1, 0) * smooth(40, 90, source.h);
		return {
			x: clamp(target.x, source.x - rx, source.x + rx),
			y: clamp(target.y, source.y - ry, source.y + ry),
			w: size,
			h: size,
			r: size / 2
		};
	}
	update(dt, now) {
		const still = this.x === this.px && this.y === this.py;
		this.px = this.x;
		this.py = this.y;
		if (!this.options.live && this.rest.asleep && still) return false;
		this.rest.begin();
		const kept = this.rest.fresh && !this.busy && !this.options.live;
		const spec = kept ? this.spec : this.options.states[this.state](this);
		this.spec = spec;
		const flow = spec.flow ?? DEFAULT_FLOW;
		const snap = this.first || this.snapNext;
		let active = false;
		let moving = false;
		for (const id in spec.parts) {
			const part = spec.parts[id];
			const target = {
				x: part.x,
				y: part.y,
				w: part.w,
				h: part.h,
				r: part.r ?? Math.min(part.w, part.h) / 2
			};
			let blob = this.parts.get(id);
			if (!blob) {
				const source = snap ? void 0 : (part.from ? this.parts.get(part.from) : void 0) ?? this.nearest(target, id);
				blob = new Blob(source ? Surface.seed(source.box, target, .12) : target);
				blob.delay = source ? part.delay ?? .06 : 0;
				blob.mate = source;
				blob.fresh = !!source;
				this.parts.set(id, blob);
			} else if (this.turned && !snap) {
				const side = Math.min(target.w, target.h);
				const change = Math.abs(side - Math.min(blob.w.value, blob.h.value));
				blob.pulse(clamp(1 - change / 44) * clamp(60 / side) * (1 - clamp(this.presses.get(id)?.amount.value ?? 0)) * clamp(side / 44));
			}
			blob.dying = false;
			if (snap) blob.snap(target);
			else blob.flow(target, flow);
		}
		for (const [id, blob] of this.parts) {
			if (spec.parts[id]) continue;
			const into = this.lastParts[id]?.into;
			const mate = (into ? this.parts.get(into) : void 0) ?? this.nearest(blob.box, id);
			const dest = mate?.target;
			if (!blob.dying) blob.delay = .05;
			blob.dying = true;
			blob.mate = mate;
			if (snap || !dest) {
				this.parts.delete(id);
				continue;
			}
			blob.flow(Surface.seed(dest, blob.box, .5), {
				response: flow.response * .74,
				damping: .85
			});
			const b = blob.box;
			if (Math.abs(b.x - dest.x) + b.w / 2 < dest.w / 2 - 1 && Math.abs(b.y - dest.y) + b.h / 2 < dest.h / 2 - 1 && b.w < Math.min(dest.w, dest.h) * .8) this.parts.delete(id);
		}
		if (!kept) for (const id in spec.parts) this.lastParts[id] = spec.parts[id];
		if (this.turned) this.hold = .22;
		this.turned = false;
		this.hold -= dt;
		let speed = 0;
		const share = 1 / Math.max(this.parts.size - 1, 1);
		for (const blob of this.parts.values()) {
			if (blob.mate) blob.carry(dt, share);
			active = blob.step(dt) || active;
			moving = moving || blob.moving;
			speed = Math.max(speed, blob.speed);
		}
		const flowing = this.hold > 0 ? 1 : smooth(30, 340, speed);
		this.goo.tune(flowing > this.goo.value ? .08 : .72, 1).to(flowing);
		if (snap) this.goo.snap(0);
		active = this.goo.step(dt) || active;
		this.spacing.to(spec.spacing ?? 6);
		if (snap) this.spacing.snap(this.spacing.target);
		active = this.spacing.step(dt) || active;
		active = this.blend.step(dt) || active;
		this.scrim.to(spec.scrim ?? 0);
		active = this.scrim.step(dt) || active;
		for (const p of this.presses.values()) active = p.step(dt) || active;
		for (const id in spec.views) {
			const view = spec.views[id];
			let live = this.views.get(id);
			const part = spec.parts[view.part];
			const rest = {
				x: part.x,
				y: part.y,
				w: part.w,
				h: part.h,
				r: part.r ?? Math.min(part.w, part.h) / 2
			};
			const f = view.frame ?? {
				x: 0,
				y: 0,
				w: part.w,
				h: part.h
			};
			if (!live) {
				live = {
					spec: view,
					presence: new Spring(snap ? 1 : 0, .45, 1),
					wait: snap ? 0 : view.delay ?? .11,
					rest,
					fx: new Spring(f.x),
					fy: new Spring(f.y),
					fw: new Spring(f.w),
					fh: new Spring(f.h)
				};
				this.views.set(id, live);
			}
			live.spec = view;
			live.rest = rest;
			if (live.wait > 0) {
				live.wait -= dt;
				active = true;
			} else live.presence.tune(.45, 1).to(1);
			const damping = Math.min(1, flow.damping + .08);
			const slide = (s, goal) => {
				if (snap) s.snap(goal);
				else s.tune(flow.response, damping).to(goal);
				active = s.step(dt) || active;
			};
			slide(live.fx, f.x);
			slide(live.fy, f.y);
			slide(live.fw, f.w);
			slide(live.fh, f.h);
			active = live.presence.step(dt) || active;
		}
		for (const [id, live] of this.views) {
			if (spec.views?.[id]) continue;
			live.presence.tune(.25, 1).to(0);
			live.wait = 0;
			active = live.presence.step(dt) || active;
			if (snap || live.presence.value < .015) this.views.delete(id);
		}
		if (spec.elevated) this.raised = true;
		else if (this.raised && !moving && this.scrim.value < .01) this.raised = false;
		this.pickScheme(spec);
		active = this.scheme.step(dt) || active;
		active = this.calm.step(dt) || active;
		if (!kept || !this.goal || !this.scheme.settled || !this.calm.settled) {
			this.goal = resolveMaterial(spec.kind ?? "regular", this.scheme.value, this.stage.style, this.stage.tuning, spec.tint);
			if (!spec.kind || spec.kind === "regular") {
				const calm = clamp(this.calm.value);
				this.goal.shadow *= lerp(1, .57, calm);
				this.goal.white += .013 * calm * (1 - clamp(this.scheme.value));
			}
		}
		this.material = this.origin && this.blend.value < .999 ? mixMaterial(this.origin, this.goal, clamp(this.blend.value)) : this.goal;
		this.busy = snap;
		for (const c of this.children) this.busy = c.update(dt, now) || this.busy;
		this.first = false;
		this.snapNext = false;
		active = active || moving || this.busy;
		this.rest.note(active);
		return active;
	}
	lastParts = {};
	pickScheme(spec) {
		if (this.options.follow && !spec.elevated) {
			const lead = this.options.follow().scheme;
			if (this.schemeKnown) this.scheme.to(lead.target);
			else this.scheme.snap(lead.target);
			this.schemeKnown = true;
			return;
		}
		const base = this.stage.dark.target;
		if (spec.elevated || spec.kind === "panel" || this.options.adaptive === false || !this.stage.renderer.probeReady) {
			this.scheme.to(base);
			if (!this.schemeKnown && !this.stage.renderer.probeReady) this.scheme.snap(base);
			return;
		}
		let sum = 0;
		let area = 0;
		for (const id in spec.parts) {
			const b = this.parts.get(id).target;
			const a = b.w * b.h;
			sum += this.stage.renderer.luma(b.x + this.x, b.y + this.y, b.w, b.h) * a;
			area += a;
		}
		const l = sum / Math.max(area, 1);
		this.calm.to(this.quiet(spec) * smooth(.8, .9, l));
		if (!this.schemeKnown) this.calm.snap(this.calm.target);
		const clear = spec.kind === "clear" || this.stage.style === "clear";
		const low = base ? .82 : clear ? .5 : .25;
		const high = low + .04;
		if (l < low) this.scheme.to(1);
		else if (l > high) this.scheme.to(0);
		if (!this.schemeKnown) {
			this.schemeKnown = true;
			this.scheme.snap(l < (low + high) / 2 ? 1 : 0);
		}
	}
	quiet(spec) {
		let worst = 0;
		for (const id in spec.parts) {
			const b = this.parts.get(id).target;
			worst = Math.max(worst, this.stage.renderer.relief(b.x + this.x, b.y + this.y, b.w + 44, b.h + 44));
		}
		return 1 - smooth(.25, .5, worst);
	}
	draw(p) {
		if (!this.visible || !this.material) return;
		if (!this.options.live && this.rest.replay(p, this.x, this.y)) return;
		const spec = this.spec;
		const z = this.level;
		this.stamp++;
		p.push({
			x: this.x,
			y: this.y,
			z
		});
		if (this.scrim.value > .002) p.renderer.addPrim(z - 1, {
			mode: 0,
			box: {
				x: this.stage.width / 2,
				y: this.stage.height / 2,
				w: this.stage.width + 40,
				h: this.stage.height + 40,
				r: 0
			},
			color: [
				0,
				0,
				0,
				this.scrim.value * p.t.alpha
			]
		});
		const shapes = [];
		let glow = void 0;
		let energy = 0;
		const night = clamp(this.scheme.value);
		const shine = this.stage.tuning.glow;
		for (const [id, blob] of this.parts) {
			const press = this.presses.get(id);
			const f = press ? press.apply(blob.box, spec.flex ?? 1) : {
				box: blob.box,
				scale: 1
			};
			blob.flexed = f;
			blob.energy = press ? press.energy * shine * clamp(100 / Math.max(f.box.w, f.box.h)) * lerp(1, .3, night) : 0;
			energy = Math.max(energy, blob.energy);
			if (blob.delay <= 0 || blob.dying) shapes.push(f.box);
			if (!press) continue;
			const light = press.light;
			light.strength *= shine;
			if (light.strength > .01 && (!glow || light.strength > glow.strength)) glow = light;
		}
		const k = shapes.length > 1 ? lerp(this.spacing.value, Math.max(Math.min(spec.goo ?? 34, this.minSide() * .8), this.spacing.value), this.goo.value) : .001;
		const m = this.material;
		if (energy > .001 && this.parts.size > 1) {
			for (const blob of this.parts.values()) if (blob.flexed) blob.flexed.box.heat = blob.energy / energy;
		}
		const own = m.energy;
		m.energy = own + energy;
		p.glass({
			shapes,
			smooth: Math.max(k, .001),
			material: m,
			glow
		});
		m.energy = own;
		const ink = spec.ink ?? (spec.kind === "prominent" ? [
			1,
			1,
			1,
			1
		] : p.ink(clamp(this.scheme.value)));
		for (const [id, live] of this.views) if (!spec.views?.[id]) this.view(p, spec, id, live, ink, z, false);
		for (const id in spec.views) {
			const live = this.views.get(id);
			if (live) this.view(p, spec, id, live, ink, z, true);
		}
		for (const live of this.hits.values()) if (live.stamp !== this.stamp && live.hit.hide()) this.refocus = true;
		if (this.refocus) for (const live of this.hits.values()) {
			if (live.stamp !== this.stamp) continue;
			this.refocus = false;
			live.hit.el.focus({ preventScroll: true });
			break;
		}
		if (spec.dismiss) {
			this.veil ??= new Hit(this.stage, {
				label: "Dismiss",
				onDown: () => this.spec.dismiss && this.go(this.spec.dismiss)
			});
			this.veil.el.tabIndex = -1;
			this.veil.stack(z * 10 - 1);
			this.veil.place(this.stage.width / 2, this.stage.height / 2, this.stage.width, this.stage.height, 0);
		} else this.veil?.hide();
		p.pop();
		this.rest.close(p);
	}
	view(p, spec, id, live, ink, z, present) {
		const blob = this.parts.get(live.spec.part);
		const part = blob?.flexed;
		const presence = clamp(live.presence.value);
		if (!part || presence < .004) return;
		const wash = spec.kind === "prominent" ? 0 : .35 * clamp(blob.energy) * (1 - clamp(this.scheme.value));
		const matched = !!live.spec.frame;
		const raw = blob.box;
		const rw = raw.w / live.rest.w;
		const rh = raw.h / live.rest.h;
		const s = (matched ? 1 : clamp(rw < 1 && rh < 1 ? Math.max(rw, rh) : rw > 1 && rh > 1 ? Math.min(rw, rh) : 1, .2, 1.3)) * (matched ? 1 : present ? 1 : lerp(1.12, 1, presence)) * part.scale;
		const clip = (this.goo.value > .02 || presence < .99) && !matched ? p.box(part.box) : void 0;
		const { x, y, s: unit } = p.t;
		p.push({
			x: part.box.x,
			y: part.box.y,
			s,
			alpha: clamp(presence / .75) * (1 - wash),
			blur: (presence > .985 ? 0 : (1 - presence) * 8.5) + (wash > .02 ? wash * 1.6 : 0),
			ink,
			clip,
			z
		});
		live.spec.draw(p, {
			w: part.box.w / s,
			h: part.box.h / s,
			frame: {
				x: live.fx.value,
				y: live.fy.value,
				w: live.fw.value,
				h: live.fh.value
			},
			hot: this.hot,
			presence,
			press: clamp(this.presses.get(live.spec.part)?.amount.value ?? 0, 0, 1.3),
			dark: this.scheme.value,
			place: (el, f) => this.placeElement(p, el, f, present)
		});
		if (present && live.spec.hits && p.t.alpha > .3 * (1 - wash)) for (const h of live.spec.hits) this.placeHit(id, h, live, x, y, unit, z);
		p.pop();
	}
	hide() {
		for (const live of this.hits.values()) live.hit.hide();
		this.veil?.hide();
	}
	minSide() {
		let m = 1e400;
		for (const b of this.parts.values()) m = Math.min(m, Math.max(Math.min(b.box.w, b.box.h), 30));
		return m;
	}
	placeElement(p, el, f, on) {
		const t = p.t;
		const u = this.stage.unit;
		const w = f.w * t.s * u;
		const h = f.h * t.s * u;
		const next = [
			on ? 1 : 0,
			(t.x + f.x * t.s) * u - w / 2,
			(t.y + f.y * t.s) * u - h / 2,
			w,
			h,
			t.alpha
		];
		const was = this.elements.get(el);
		if (was && next.every((v, i) => Math.abs(v - was[i]) < .004)) return;
		this.elements.set(el, next);
		el.style.display = on ? "" : "none";
		el.style.transform = `translate(${next[1]}px, ${next[2]}px)`;
		el.style.width = `${w}px`;
		el.style.height = `${h}px`;
		el.style.opacity = String(t.alpha);
	}
	placeHit(view, spec, owner, x, y, unit, z) {
		const part = owner.spec.part;
		let group = owner.hits;
		if (!group) owner.hits = group = /* @__PURE__ */ new Map();
		let live = group.get(spec.id);
		if (!live) {
			const key = `${view}/${spec.id}`;
			live = this.hits.get(key) ?? this.createHit(key, spec, part);
			group.set(spec.id, live);
		}
		live.spec = spec;
		live.part = part;
		live.stamp = this.stamp;
		const b = live.box;
		b.x = x + (owner.rest.x + spec.x) * unit;
		b.y = y + (owner.rest.y + spec.y) * unit;
		b.w = spec.w * unit;
		b.h = spec.h * unit;
		b.r = (spec.r ?? Math.min(spec.w, spec.h) / 2) * unit;
		live.hit.stack(z * 10);
		live.hit.label(spec.label);
		if (spec.aria) live.hit.aria(spec.aria);
		live.hit.place(b.x, b.y, b.w, b.h, b.r);
	}
	createHit(key, spec, part) {
		const live = {
			hit: new Hit(this.stage, {
				label: spec.label,
				role: spec.role,
				onDown: (x, y) => this.down(key, x, y),
				onMove: (x, y) => this.move(x, y),
				onUp: (x, y, _e, cancelled) => this.up(x, y, cancelled),
				onKey: (k) => live.spec.onKey?.(k) || this.rove(live, k),
				onTap: () => {
					this.press(live.part).kick(4);
					live.spec.onTap?.();
				}
			}),
			spec,
			part,
			box: {
				x: 0,
				y: 0,
				w: 0,
				h: 0,
				r: 0
			},
			stamp: 0
		};
		this.hits.set(key, live);
		return live;
	}
	rove(from, key) {
		const d = key === "ArrowDown" ? 1 : key === "ArrowUp" ? -1 : 0;
		if (!d || !from.spec.slide) return false;
		const list = [...this.hits.values()].filter((l) => l.stamp === this.stamp && l.spec.slide);
		list[(list.indexOf(from) + d + list.length) % list.length].hit.el.focus();
		return true;
	}
	find(x, y, slop, filter) {
		for (const [key, l] of this.hits) {
			if (l.stamp !== this.stamp || !filter(l)) continue;
			if (Math.abs(x - l.box.x) <= l.box.w / 2 + slop && Math.abs(y - l.box.y) <= l.box.h / 2 + slop) return key;
		}
		return null;
	}
	idOf(key) {
		return key ? this.hits.get(key).spec.id : null;
	}
	down(key, x, y) {
		const live = this.hits.get(key);
		this.active = {
			key,
			x,
			y,
			part: live.part
		};
		this.at.x = x;
		this.at.y = y;
		this.held = this.dragged = false;
		this.hot = live.spec.id;
		if (!live.spec.quiet) {
			this.press(live.part).begin(x, y);
			this.stage.setTouch(x, y, true);
		}
		live.spec.onDrag?.(x - this.x, y - this.y, "start");
		clearTimeout(this.timer);
		if (live.spec.onHold) this.timer = window.setTimeout(() => {
			this.held = true;
			this.dragged = false;
			if (this.active) Object.assign(this.active, {
				x: this.at.x,
				y: this.at.y
			});
			this.hot = null;
			this.press(live.part).end();
			live.spec.onHold();
			this.stage.wake();
		}, 280);
	}
	move(x, y) {
		const a = this.active;
		if (!a) return;
		const live = this.hits.get(a.key);
		this.at.x = x;
		this.at.y = y;
		if (Math.hypot(x - a.x, y - a.y) > 12) {
			this.dragged = true;
			if (!this.held) clearTimeout(this.timer);
		}
		if (!live.spec.quiet && !this.held) {
			this.press(a.part).move(x, y);
			this.stage.setTouch(x, y, true);
		}
		live.spec.onDrag?.(x - this.x, y - this.y, "move");
		if (this.held && !this.dragged) this.hot = null;
		else if (this.held || live.spec.slide) this.hot = this.idOf(this.find(x, y, 0, (l) => !!l.spec.slide));
		else this.hot = this.find(x, y, 28, (l) => l === live) ? live.spec.id : null;
	}
	up(x, y, cancelled) {
		const a = this.active;
		if (!a) return;
		clearTimeout(this.timer);
		this.active = null;
		const live = this.hits.get(a.key);
		this.press(a.part).end();
		this.stage.setTouch(x, y, false);
		live.spec.onDrag?.(x - this.x, y - this.y, "end");
		let target = null;
		if (!cancelled) {
			if (this.held && !this.dragged) target = null;
			else if (this.held || live.spec.slide) target = this.find(x, y, 0, (l) => !!l.spec.slide);
			else if (this.find(x, y, 28, (l) => l === live)) target = a.key;
		}
		this.held = false;
		this.hot = null;
		if (target) this.hits.get(target).spec.onTap?.();
	}
	dispose() {
		removeEventListener("keydown", this.escape);
		for (const live of this.hits.values()) live.hit.dispose();
		this.veil?.dispose();
	}
};
// src/liquid/components.ts
var get = (v) => typeof v === "function" ? v() : v;
function label(p, x, y, o) {
	const size = o.size ?? 17;
	const weight = o.weight ?? 510;
	const icon = o.iconSize ?? size * 1.35;
	if (o.icon && !o.title) return p.icon(o.icon, x, y, {
		size: icon,
		color: o.color,
		vibrancy: .06
	});
	const tw = o.title ? p.atlas.text(o.title, size, weight).advance : 0;
	if (o.icon) {
		const gap = o.gap ?? size * .42;
		const total = icon * .86 + gap + tw;
		p.icon(o.icon, x - total / 2 + icon * .43, y, {
			size: icon,
			color: o.color
		});
		p.text(o.title, x + total / 2 - tw, y, {
			size,
			weight,
			color: o.color
		});
	} else p.text(o.title ?? "", x, y, {
		size,
		weight,
		align: "center",
		color: o.color
	});
}
function button(stage, o) {
	const h = o.height ?? 44;
	return new Surface(stage, {
		initial: "idle",
		z: o.z,
		follow: o.follow,
		states: { idle: () => {
			const w = get(o.width) ?? h;
			return {
				kind: o.kind ?? "regular",
				tint: get(o.tint),
				parts: { body: {
					x: 0,
					y: 0,
					w,
					h
				} },
				views: { content: {
					part: "body",
					hits: [{
						id: "tap",
						label: o.label,
						x: 0,
						y: 0,
						w,
						h,
						aria: o.pressed ? { "aria-pressed": o.pressed() } : void 0,
						onTap: o.onTap
					}],
					draw: (p) => label(p, 0, 0, {
						title: get(o.title),
						icon: get(o.icon),
						iconSize: o.iconSize,
						size: o.size,
						weight: o.weight ?? (o.kind === "prominent" ? 600 : 510),
						color: get(o.ink)
					})
				} }
			};
		} }
	});
}
function toolbar(stage, items, o = {}) {
	const cell = o.cell ?? 46;
	const h = o.height ?? 44;
	const w = cell * items.length + 6;
	return new Surface(stage, {
		initial: "idle",
		z: o.z,
		states: { idle: () => ({
			kind: o.kind ?? "regular",
			parts: { body: {
				x: 0,
				y: 0,
				w,
				h
			} },
			views: { items: {
				part: "body",
				hits: items.map((item, i) => ({
					id: item.id,
					label: item.label,
					x: (i - (items.length - 1) / 2) * cell,
					y: 0,
					w: cell,
					h,
					aria: item.active ? { "aria-pressed": item.active() } : void 0,
					onTap: item.onTap
				})),
				draw: (p, v) => items.forEach((item, i) => {
					const on = item.active?.() ?? false;
					p.icon(get(item.icon), (i - (items.length - 1) / 2) * cell, 0, {
						size: 23,
						color: on ? p.vivid(item.color ?? "blue", v.dark) : void 0
					});
				})
			} }
		}) }
	});
}
function menu(stage, o) {
	const h = o.height ?? 44;
	const w = o.width ?? 44;
	const mw = o.menuWidth ?? 250;
	const row = 43;
	const pad = 10;
	return new Surface(stage, {
		initial: "button",
		z: o.z,
		states: {
			button: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w,
					h
				} },
				flow: {
					response: .32,
					damping: .8,
					size: {
						response: .32,
						damping: .8
					}
				},
				views: { trigger: {
					part: "body",
					delay: .05,
					hits: [{
						id: "open",
						label: o.label,
						x: 0,
						y: 0,
						w,
						h,
						aria: {
							"aria-haspopup": "menu",
							"aria-expanded": false
						},
						onTap: () => s.go("menu"),
						onHold: () => s.go("menu")
					}],
					draw: (p) => label(p, 0, 0, {
						title: o.title,
						icon: get(o.icon ?? "ellipsis"),
						iconSize: o.title ? void 0 : 24
					})
				} }
			}),
			menu: (s) => {
				const items = o.items();
				const gaps = items.filter((i) => i.section).length * 13;
				const height = items.length * row + gaps + 20;
				const x = o.anchor === "left" ? mw / 2 - w / 2 : o.anchor === "center" ? 0 : w / 2 - mw / 2;
				const y = o.grow === "up" ? h / 2 - height / 2 : height / 2 - h / 2;
				let cursor = -height / 2 + pad;
				const rows = items.map((item) => {
					if (item.section) cursor += 13;
					const cy = cursor + row / 2;
					cursor += row;
					return {
						item,
						y: cy
					};
				});
				return {
					kind: "panel",
					elevated: true,
					dismiss: "button",
					flex: .6,
					flow: {
						response: .39,
						damping: .8
					},
					parts: { body: {
						x,
						y,
						w: mw,
						h: height,
						r: 30
					} },
					views: { list: {
						part: "body",
						delay: .05,
						hits: rows.map(({ item, y }) => ({
							id: item.id,
							label: item.title,
							role: item.checked === void 0 ? "menuitem" : "menuitemradio",
							aria: item.checked === void 0 ? void 0 : { "aria-checked": item.checked },
							slide: true,
							x: 0,
							y,
							w: mw - 12,
							h: row,
							r: 22,
							onTap: () => {
								s.go("button");
								item.onTap();
							}
						})),
						draw: (p, v) => {
							for (const { item, y } of rows) {
								const c = p.t.ink[0];
								if (v.hot === item.id) p.rect({
									x: 0,
									y,
									w: mw - 16,
									h: row,
									r: 21
								}, [
									c,
									c,
									c,
									.1
								]);
								if (item.section) p.rect({
									x: 0,
									y: y - row / 2 - 6.5,
									w: mw - 44,
									h: 1,
									r: .5
								}, [
									c,
									c,
									c,
									.14
								]);
								const color = item.destructive ? p.vivid("red", v.dark) : void 0;
								if (item.icon) p.icon(item.icon, -mw / 2 + 34, y, {
									size: 23,
									color
								});
								p.text(item.title, -mw / 2 + (item.icon ? 58 : 24), y, {
									size: 17,
									weight: 420,
									color
								});
								if (item.checked) p.icon("checkmark_alt", mw / 2 - 30, y, { size: 19 });
							}
						}
					} }
				};
			}
		}
	});
}
function actions(stage, o) {
	const size = o.size ?? 50;
	const gap = o.gap ?? 12;
	const dir = {
		up: [0, -1],
		down: [0, 1],
		left: [-1, 0],
		right: [1, 0]
	}[o.direction ?? "right"];
	const spin = new Spring(0, .38, .86);
	const trigger = (s, open) => ({
		part: "root",
		frame: {
			x: 0,
			y: 0,
			w: size,
			h: size
		},
		hits: [{
			id: "toggle",
			label: open ? "Close" : o.label,
			x: 0,
			y: 0,
			w: size,
			h: size,
			aria: { "aria-expanded": open },
			onTap: () => s.go(open ? "closed" : "open")
		}],
		draw: (p) => p.icon(o.icon ?? "plus", 0, 0, {
			size: size * .52,
			rotate: spin.value
		})
	});
	return new Surface(stage, {
		initial: "closed",
		z: o.z,
		children: [{
			update: (dt) => spin.step(dt),
			draw: () => {}
		}],
		onChange: (state) => spin.to(state === "open" ? Math.PI * .75 : 0),
		states: {
			closed: (s) => ({
				parts: { root: {
					x: 0,
					y: 0,
					w: size,
					h: size
				} },
				views: { trigger: trigger(s, false) },
				flow: {
					response: .36,
					damping: .86
				}
			}),
			open: (s) => {
				const shift = o.centered ? -o.items.length * (size + gap) / 2 : 0;
				const parts = { root: {
					x: dir[0] * shift,
					y: dir[1] * shift,
					w: size,
					h: size
				} };
				const views = { trigger: trigger(s, true) };
				o.items.forEach((item, i) => {
					const d = (i + 1) * (size + gap) + shift;
					parts[item.id] = {
						x: dir[0] * d,
						y: dir[1] * d,
						w: size,
						h: size,
						from: i ? o.items[i - 1].id : "root",
						into: "root",
						delay: i * .045
					};
					views[item.id] = {
						part: item.id,
						delay: .08 + i * .05,
						hits: [{
							id: item.id,
							label: item.label,
							x: 0,
							y: 0,
							w: size,
							h: size,
							onTap: () => {
								item.onTap();
								if (!item.stay) s.go("closed");
							}
						}],
						draw: (p) => p.icon(get(item.icon), 0, 0, { size: size * .48 })
					};
				});
				return {
					parts,
					views,
					flow: {
						response: .39,
						damping: .82
					}
				};
			}
		}
	});
}
function quantity(stage, o) {
	const roll = new Spring(o.value(), .32, .9);
	const set = (s, v) => {
		o.onChange(v);
		sync(s);
	};
	const sync = (s) => {
		const v = o.value();
		if (v > 0) roll.to(v);
		else roll.to(s.settled ? 0 : roll.target);
		if (v > 0 && s.state === "add") {
			roll.snap(v);
			s.go("count");
		}
		if (v === 0 && s.state === "count") s.go("add");
	};
	const surface = new Surface(stage, {
		initial: o.value() > 0 ? "count" : "add",
		z: o.z,
		children: [{
			update: (dt) => {
				sync(surface);
				return roll.step(dt);
			},
			draw: () => {}
		}],
		states: {
			add: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w: 132,
					h: 50
				} },
				flow: {
					response: .38,
					damping: .86
				},
				views: { title: {
					part: "body",
					hits: [{
						id: "add",
						label: o.title,
						x: 0,
						y: 0,
						w: 132,
						h: 50,
						onTap: () => set(s, 1)
					}],
					draw: (p) => label(p, 0, 0, {
						title: o.title,
						icon: o.icon ?? "bag_fill",
						weight: 600
					})
				} }
			}),
			count: (s) => {
				const v = o.value();
				const side = (id, icon, next, off) => ({
					part: id,
					hits: [{
						id,
						label: id === "minus" ? "Remove one" : "Add one",
						x: 0,
						y: 0,
						w: 50,
						h: 50,
						onTap: () => !off && set(s, next)
					}],
					draw: (p) => p.icon(icon, 0, 0, {
						size: 25,
						alpha: off ? .35 : 1
					})
				});
				return {
					flow: {
						response: .39,
						damping: .82
					},
					parts: {
						body: {
							x: 0,
							y: 0,
							w: 64,
							h: 50
						},
						minus: {
							x: -67,
							y: 0,
							w: 50,
							h: 50,
							into: "body"
						},
						plus: {
							x: 67,
							y: 0,
							w: 50,
							h: 50,
							into: "body"
						}
					},
					views: {
						value: {
							part: "body",
							draw: (p, ctx) => {
								const clip = p.box({
									x: 0,
									y: 0,
									w: ctx.w,
									h: 40,
									r: 20
								});
								const n = Math.round(roll.value);
								for (let i = n - 1; i <= n + 1; i++) {
									const off = i - roll.value;
									const fade = clamp(1 - Math.abs(off) * 1.5);
									if (fade <= 0 || i < 0) continue;
									p.push({
										alpha: fade,
										blur: Math.abs(off) * 3,
										clip
									});
									p.text(String(i), 0, off * 26, {
										size: 21,
										weight: 640,
										align: "center"
									});
									p.pop();
								}
							}
						},
						minus: side("minus", v === 1 ? "trash" : "minus", v - 1, false),
						plus: side("plus", "plus", v + 1, v >= (o.max ?? 20))
					}
				};
			}
		}
	});
	return surface;
}
function confirm(stage, o) {
	const w = o.width ?? 150;
	const h = o.height ?? 50;
	return new Surface(stage, {
		initial: "button",
		z: o.z,
		states: {
			button: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w,
					h
				} },
				flow: {
					response: .313,
					damping: .955,
					size: {
						response: .313,
						damping: .955
					}
				},
				views: { trigger: {
					part: "body",
					delay: .05,
					hits: [{
						id: "open",
						label: o.label,
						x: 0,
						y: 0,
						w,
						h,
						aria: { "aria-haspopup": "dialog" },
						onTap: () => s.go("alert")
					}],
					draw: (p) => label(p, 0, 0, {
						title: o.title,
						icon: o.icon
					})
				} }
			}),
			alert: (s) => {
				const c = s.toLocal(stage.width / 2, stage.height / 2);
				const aw = Math.min(310, stage.width - 48);
				const ah = 126 + o.message.length * 21;
				const bw = (aw - 28 - 10) / 2;
				const by = ah / 2 - 14 - 24;
				const pill = (id, title, x, act) => ({
					id,
					label: title,
					x,
					y: by,
					w: bw,
					h: 48,
					onTap: act
				});
				return {
					kind: "panel",
					elevated: true,
					dismiss: "button",
					scrim: .22,
					flex: .5,
					flow: {
						response: .39,
						damping: .92
					},
					parts: { body: {
						x: c.x,
						y: c.y,
						w: aw,
						h: ah,
						r: 34
					} },
					views: { dialog: {
						part: "body",
						delay: .05,
						hits: [pill("cancel", "Cancel", -bw / 2 - 5, () => s.go("button")), pill("confirm", o.confirm, bw / 2 + 5, () => {
							s.go("button");
							o.onConfirm();
						})],
						draw: (p, v) => {
							const left = -aw / 2 + 24;
							p.text(o.heading, left, -ah / 2 + 34, {
								size: 17,
								weight: 640
							});
							o.message.forEach((m, i) => p.text(m, left, -ah / 2 + 60 + i * 21, {
								size: 15,
								weight: 420,
								color: p.secondary(.86)
							}));
							const ink = p.t.ink[0];
							const hot = (id) => v.hot === id ? .09 : 0;
							p.rect({
								x: -bw / 2 - 5,
								y: by,
								w: bw,
								h: 48,
								r: 24
							}, [
								ink,
								ink,
								ink,
								.09 + hot("cancel")
							]);
							p.text("Cancel", -bw / 2 - 5, by, {
								size: 17,
								weight: 560,
								align: "center"
							});
							const main = p.accent(o.destructive ? "red" : "blue", v.dark);
							p.rect({
								x: bw / 2 + 5,
								y: by,
								w: bw,
								h: 48,
								r: 24
							}, main);
							if (hot("confirm")) p.rect({
								x: bw / 2 + 5,
								y: by,
								w: bw,
								h: 48,
								r: 24
							}, [
								1,
								1,
								1,
								.2
							]);
							p.text(o.confirm, bw / 2 + 5, by, {
								size: 17,
								weight: 600,
								align: "center",
								color: [
									1,
									1,
									1,
									1
								]
							});
						}
					} }
				};
			}
		}
	});
}
function actionSheet(stage, o) {
	const h = o.height ?? 44;
	const w = o.width ?? 44;
	const sw = o.sheetWidth ?? 241;
	const edge = o.anchor === "center" ? 0 : (sw - w) / 2 - 5.5;
	return new Surface(stage, {
		initial: "button",
		z: o.z,
		states: {
			button: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w,
					h
				} },
				flow: {
					response: .313,
					damping: .955,
					size: {
						response: .313,
						damping: .955
					}
				},
				views: { trigger: {
					part: "body",
					delay: .06,
					hits: [{
						id: "open",
						label: o.label,
						x: 0,
						y: 0,
						w,
						h,
						aria: { "aria-haspopup": "dialog" },
						onTap: () => s.go("sheet")
					}],
					draw: (p) => label(p, 0, 0, {
						title: o.title,
						icon: o.icon,
						iconSize: o.title ? void 0 : 24
					})
				} }
			}),
			sheet: (s) => {
				const top = 46 + o.message.length * 20;
				const sh = top + o.actions.length * 56;
				const first = -sh / 2 + top - 6 + 24;
				return {
					kind: "panel",
					elevated: true,
					dismiss: "button",
					flex: .6,
					flow: {
						response: .21,
						damping: 1.35,
						size: {
							response: .32,
							damping: 1
						},
						height: {
							response: .28,
							damping: 1
						}
					},
					parts: { body: {
						x: o.anchor === "right" ? -edge : edge,
						y: sh / 2 - h / 2 - 5.9,
						w: sw,
						h: sh,
						r: 32
					} },
					views: { sheet: {
						part: "body",
						delay: .02,
						hits: o.actions.map((a, i) => ({
							id: a.id,
							label: a.title,
							x: 0,
							y: first + i * 56,
							w: sw - 28,
							h: 48,
							onTap: () => {
								s.go("button");
								a.onTap();
							}
						})),
						draw: (p, v) => {
							const ink = p.t.ink[0];
							o.message.forEach((m, i) => p.text(m, -sw / 2 + 24, -sh / 2 + 34 + i * 20, {
								size: 16.4,
								weight: 400
							}));
							o.actions.forEach((a, i) => {
								const y = first + i * 56;
								p.rect({
									x: 0,
									y,
									w: sw - 28,
									h: 48,
									r: 24
								}, [
									ink,
									ink,
									ink,
									v.hot === a.id ? .15 : .075
								]);
								p.text(a.title, 0, y, {
									size: 19.5,
									weight: 400,
									align: "center",
									color: a.destructive ? p.accent("red", v.dark) : void 0
								});
							});
						}
					} }
				};
			}
		}
	});
}
function download(stage, o = {}) {
	const total = o.seconds ?? 2.6;
	let progress = 0;
	const done = new Spring(0, .36, .82);
	const surface = new Surface(stage, {
		initial: "get",
		z: o.z,
		children: [{
			update: (dt) => {
				if (surface.state !== "loading") return done.step(dt);
				progress = Math.min(1, progress + dt / total * (.5 + 1.1 * Math.sin(progress * Math.PI)));
				if (progress >= 1) {
					surface.go("open");
					surface.kick("body", 4);
				}
				return true;
			},
			draw: () => {}
		}],
		states: {
			get: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w: 92,
					h: 50
				} },
				flow: {
					response: .38,
					damping: .86
				},
				views: { get: {
					part: "body",
					hits: [{
						id: "get",
						label: "Get",
						x: 0,
						y: 0,
						w: 92,
						h: 50,
						onTap: () => {
							progress = 0;
							s.go("loading");
						}
					}],
					draw: (p, v) => p.text("Get", 0, 0, {
						size: 17,
						weight: 660,
						align: "center",
						color: p.vivid("blue", v.dark)
					})
				} }
			}),
			loading: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w: 50,
					h: 50
				} },
				flow: {
					response: .38,
					damping: .86
				},
				views: { ring: {
					part: "body",
					hits: [{
						id: "stop",
						label: "Stop download",
						x: 0,
						y: 0,
						w: 50,
						h: 50,
						aria: { "aria-valuenow": 0 },
						onTap: () => s.go("get")
					}],
					draw: (p, v) => {
						const c = p.t.ink[0];
						p.ring(0, 0, 14, 3, 1, [
							c,
							c,
							c,
							.18
						]);
						p.ring(0, 0, 14, 3, progress, p.vivid("blue", v.dark));
						p.rect({
							x: 0,
							y: 0,
							w: 8.5,
							h: 8.5,
							r: 2.2
						}, p.vivid("blue", v.dark));
					}
				} }
			}),
			open: (s) => ({
				kind: "prominent",
				tint: colors.blue[0],
				parts: { body: {
					x: 0,
					y: 0,
					w: 108,
					h: 50
				} },
				flow: {
					response: .39,
					damping: .84
				},
				views: { open: {
					part: "body",
					hits: [{
						id: "open",
						label: "Open",
						x: 0,
						y: 0,
						w: 108,
						h: 50,
						onTap: () => {
							o.onOpen?.();
							s.go("get");
						}
					}],
					draw: (p) => p.text("Open", 0, 0, {
						size: 17,
						weight: 640,
						align: "center"
					})
				} }
			})
		}
	});
	return surface;
}
function volume(stage, o) {
	const width = o.width ?? 236;
	const icon = o.icon ?? ((v) => v <= .001 ? "speaker_slash_fill" : v < .34 ? "speaker_1_fill" : v < .67 ? "speaker_2_fill" : "speaker_3_fill");
	const shown = new Spring(o.value(), .18, 1);
	const over = new Spring(0, .4, .86);
	let start = 0;
	let origin = 0;
	let idle = 0;
	let dragging = false;
	const surface = new Surface(stage, {
		initial: "icon",
		z: o.z,
		children: [{
			update: (dt) => {
				shown.to(o.value());
				const a = shown.step(dt);
				const b = over.step(dt);
				if (surface.state === "slider" && !dragging) {
					idle += dt;
					if (idle > 2.4) surface.go("icon");
					return true;
				}
				return a || b;
			},
			draw: () => {}
		}],
		onChange: () => idle = 0,
		states: {
			icon: (s) => ({
				parts: { body: {
					x: 0,
					y: 0,
					w: 50,
					h: 50
				} },
				flow: {
					response: .42,
					damping: .8
				},
				views: { icon: {
					part: "body",
					frame: {
						x: 0,
						y: 0,
						w: 24,
						h: 24
					},
					hits: [{
						id: "open",
						label: o.label ?? "Volume",
						x: 0,
						y: 0,
						w: 50,
						h: 50,
						onTap: () => s.go("slider")
					}],
					draw: (p) => p.icon(icon(o.value()), 0, 0, { size: 25 })
				} }
			}),
			slider: () => {
				const stretch = over.value;
				const w = width + Math.abs(stretch);
				const h = 50 - Math.min(Math.abs(stretch) * .35, 12);
				return {
					parts: { body: {
						x: stretch / 2,
						y: 0,
						w,
						h
					} },
					flow: {
						response: dragging ? .1 : .42,
						damping: dragging ? 1 : .86
					},
					flex: .45,
					views: {
						fill: {
							part: "body",
							delay: .05,
							draw: (p, v) => {
								const clip = p.box({
									x: 0,
									y: 0,
									w: v.w,
									h: v.h,
									r: Math.min(v.w, v.h) / 2
								});
								const fw = v.w * shown.value;
								p.push({ clip });
								p.rect({
									x: -v.w / 2 + fw / 2,
									y: 0,
									w: fw,
									h: v.h + 2,
									r: 0
								}, v.dark > .5 ? [
									1,
									1,
									1,
									.88
								] : [
									1,
									1,
									1,
									.92
								]);
								p.pop();
							}
						},
						icon: {
							part: "body",
							frame: {
								x: -w / 2 + 25,
								y: 0,
								w: 24,
								h: 24
							},
							hits: [{
								id: "level",
								label: o.label ?? "Volume",
								role: "slider",
								aria: {
									"aria-valuemin": 0,
									"aria-valuemax": 100,
									"aria-valuenow": Math.round(o.value() * 100)
								},
								x: w / 2 - 25,
								y: 0,
								w,
								h: 50,
								onKey: (k) => {
									const d = k === "ArrowRight" ? .05 : k === "ArrowLeft" ? -.05 : 0;
									if (!d) return false;
									idle = 0;
									o.onChange(clamp(o.value() + d));
									return true;
								},
								onDrag: (x, _y, phase) => {
									idle = 0;
									dragging = phase !== "end";
									if (phase === "start") {
										start = x;
										origin = o.value();
									}
									const raw = origin + (x - start) / width;
									const v = clamp(raw);
									if (phase === "move") {
										o.onChange(v);
										const excess = (raw - v) * width;
										over.tune(.12, 1).to(Math.sign(excess) * 34 * (1 - Math.exp(-Math.abs(excess) / 90)));
									}
									if (phase === "end") over.tune(.4, .86).to(0);
								}
							}],
							draw: (p, v) => {
								const covered = smooth(.08, .16, shown.value);
								const ink = lerp(v.dark, .32, covered);
								p.icon(icon(o.value()), v.frame.x, 0, {
									size: 25,
									color: [
										ink,
										ink,
										ink,
										1
									]
								});
							}
						}
					}
				};
			}
		}
	});
	return surface;
}
var clock = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, "0")}`;
function player(stage, o) {
	const st = o.state;
	const track = () => o.tracks[st.index];
	const skip = (d) => {
		st.index = (st.index + d + o.tracks.length) % o.tracks.length;
		st.time = 0;
		stage.wake();
	};
	const toggle = () => {
		st.playing = !st.playing;
		o.onToggle?.();
		stage.wake();
	};
	let heard = 0;
	const pop = new Spring(st.playing ? 1 : 0, .3, .84);
	const art = (frame, radius, hits) => ({
		part: "body",
		frame,
		hits,
		draw: (p, v) => {
			const t = track().art();
			const f = v.frame;
			const k = lerp(.94, 1, clamp(pop.value));
			p.shadow({
				x: f.x,
				y: f.y + 3,
				w: f.w * k,
				h: f.h * k,
				r: radius
			}, [
				0,
				0,
				0,
				.24
			], 9);
			if (t) p.image(t, {
				x: f.x,
				y: f.y,
				w: f.w * k,
				h: f.h * k,
				r: radius
			}, track().uv);
		}
	});
	const playIcon = (p, x, y, size) => {
		const t = clamp(pop.value);
		if (t < .99) p.icon("play_fill", x, y, {
			size: size * lerp(1, .4, t),
			alpha: 1 - t
		});
		if (t > .01) p.icon("pause_fill", x, y, {
			size: size * lerp(.4, 1, t),
			alpha: t
		});
	};
	const surface = new Surface(stage, {
		initial: "mini",
		z: o.z,
		adaptive: o.style !== "module",
		children: [{
			update: (dt, now) => {
				if (st.playing) {
					if (heard) st.time += clamp((now - heard) / 1e3, 0, 2);
					if (st.time >= track().duration) skip(1);
					stage.later(surface.state === "card" ? 250 : 1e3);
				}
				heard = st.playing ? now : 0;
				pop.to(st.playing ? 1 : 0);
				return pop.step(dt);
			},
			draw: () => {}
		}],
		states: {
			mini: (s) => {
				if (o.style === "module") {
					const q = o.size ?? 160;
					const left = -q / 2 + 18;
					const by = q / 2 - 30;
					return {
						kind: "clear",
						ink: [
							1,
							1,
							1,
							1
						],
						flex: .7,
						parts: { body: {
							x: 0,
							y: 0,
							w: q,
							h: q,
							r: 42
						} },
						flow: {
							response: .42,
							damping: .84
						},
						views: {
							surface: {
								part: "body",
								hits: [{
									id: "expand",
									label: "Expand player",
									x: 0,
									y: -24,
									w: q,
									h: q - 48,
									r: 36,
									onTap: () => s.go("card")
								}],
								draw: () => {}
							},
							art: art({
								x: left + 21,
								y: -q / 2 + 38,
								w: 42,
								h: 42
							}, 10),
							title: {
								part: "body",
								frame: {
									x: left,
									y: 0,
									w: 0,
									h: 14
								},
								draw: (p, v) => void p.text(track().title, v.frame.x, v.frame.y, {
									size: 15,
									weight: 600
								})
							},
							artist: {
								part: "body",
								frame: {
									x: left,
									y: 18,
									w: 0,
									h: 12
								},
								draw: (p, v) => void p.text(track().artist, v.frame.x, v.frame.y, {
									size: 13,
									weight: 420,
									color: p.secondary(.66)
								})
							},
							skip: {
								part: "body",
								hits: [{
									id: "back",
									label: "Previous track",
									x: -46,
									y: by,
									w: 44,
									h: 44,
									onTap: () => skip(-1)
								}, {
									id: "next",
									label: "Next track",
									x: 46,
									y: by,
									w: 44,
									h: 44,
									onTap: () => skip(1)
								}],
								draw: (p) => {
									p.icon("backward_fill", -46, by, { size: 24 });
									p.icon("forward_fill", 46, by, { size: 24 });
								}
							},
							play: {
								part: "body",
								frame: {
									x: 0,
									y: by,
									w: 30,
									h: 30
								},
								hits: [{
									id: "play",
									label: st.playing ? "Pause" : "Play",
									x: 0,
									y: by,
									w: 44,
									h: 44,
									onTap: toggle
								}],
								draw: (p, v) => playIcon(p, v.frame.x, v.frame.y, v.frame.w)
							}
						}
					};
				}
				const w = o.width?.() ?? 300;
				const h = 56;
				return {
					parts: { body: {
						x: 0,
						y: 0,
						w,
						h
					} },
					flow: {
						response: .44,
						damping: .82
					},
					views: {
						surface: {
							part: "body",
							hits: [{
								id: "expand",
								label: "Expand player",
								x: -40,
								y: 0,
								w: w - 80,
								h,
								onTap: () => s.go("card")
							}],
							draw: () => {}
						},
						art: art({
							x: -w / 2 + 28,
							y: 0,
							w: 38,
							h: 38
						}, 9),
						title: {
							part: "body",
							frame: {
								x: -w / 2 + 58,
								y: -9,
								w: 0,
								h: 14
							},
							draw: (p, v) => void p.text(track().title, v.frame.x, v.frame.y, {
								size: 15,
								weight: 600
							})
						},
						artist: {
							part: "body",
							frame: {
								x: -w / 2 + 58,
								y: 10,
								w: 0,
								h: 12
							},
							draw: (p, v) => void p.text(track().artist, v.frame.x, v.frame.y, {
								size: 13,
								weight: 420,
								color: p.secondary(.66)
							})
						},
						play: {
							part: "body",
							frame: {
								x: w / 2 - 30,
								y: 0,
								w: 24,
								h: 24
							},
							hits: [{
								id: "play",
								label: st.playing ? "Pause" : "Play",
								x: w / 2 - 30,
								y: 0,
								w: 48,
								h: 48,
								onTap: toggle
							}],
							draw: (p, v) => playIcon(p, v.frame.x, v.frame.y, v.frame.w)
						}
					}
				};
			},
			card: (s) => {
				const w = Math.min(350, stage.width - 32);
				const h = 196;
				const centre = s.toLocal(stage.width / 2, stage.height / 2 - 40);
				const x = o.grow === "center" ? centre.x : 0;
				const y = o.grow === "center" ? centre.y : o.grow === "down" ? h / 2 - 28 : 28 - h / 2;
				const left = -w / 2 + 22;
				const bar = w - 44;
				const by = 22;
				return {
					kind: o.style === "module" ? "clear" : "panel",
					ink: o.style === "module" ? [
						1,
						1,
						1,
						1
					] : void 0,
					elevated: true,
					dismiss: "mini",
					flex: .6,
					flow: {
						response: .4,
						damping: .86
					},
					scrim: o.grow === "center" ? .3 : 0,
					parts: { body: {
						x,
						y,
						w,
						h,
						r: 36
					} },
					views: {
						art: art({
							x: left + 32,
							y: -44,
							w: 64,
							h: 64
						}, 13),
						title: {
							part: "body",
							frame: {
								x: left + 78,
								y: -54,
								w: 0,
								h: 17
							},
							draw: (p, v) => void p.text(track().title, v.frame.x, v.frame.y, {
								size: 15,
								weight: 600
							})
						},
						artist: {
							part: "body",
							frame: {
								x: left + 78,
								y: -33,
								w: 0,
								h: 15
							},
							draw: (p, v) => void p.text(track().artist, v.frame.x, v.frame.y, {
								size: 13,
								weight: 420,
								color: p.secondary(.66)
							})
						},
						progress: {
							part: "body",
							delay: .08,
							hits: [{
								id: "seek",
								label: "Seek",
								role: "slider",
								quiet: true,
								aria: {
									"aria-valuemin": 0,
									"aria-valuemax": track().duration,
									"aria-valuenow": Math.round(st.time)
								},
								x: 0,
								y: by,
								w: bar,
								h: 26,
								onDrag: (x) => {
									st.time = clamp((x + bar / 2) / bar) * track().duration;
									stage.wake();
								}
							}],
							draw: (p, v) => {
								const t = clamp(st.time / track().duration);
								const thick = v.hot === "seek" ? 11 : 7;
								const c = p.t.ink[0];
								p.rect({
									x: 0,
									y: by,
									w: bar,
									h: thick,
									r: thick / 2
								}, [
									c,
									c,
									c,
									.18
								]);
								p.push({ clip: p.box({
									x: 0,
									y: by,
									w: bar,
									h: thick,
									r: thick / 2
								}) });
								p.rect({
									x: -bar / 2 + bar * t / 2,
									y: by,
									w: bar * t,
									h: thick,
									r: 0
								}, [
									c,
									c,
									c,
									.75
								]);
								p.pop();
								p.text(clock(st.time), -bar / 2, 39, {
									size: 11,
									weight: 500,
									color: p.secondary(.55)
								});
								p.text(`-${clock(track().duration - st.time)}`, bar / 2, 39, {
									size: 11,
									weight: 500,
									align: "right",
									color: p.secondary(.55)
								});
							}
						},
						skip: {
							part: "body",
							delay: .1,
							hits: [{
								id: "back",
								label: "Previous track",
								x: -78,
								y: h / 2 - 34,
								w: 60,
								h: 48,
								onTap: () => skip(-1)
							}, {
								id: "next",
								label: "Next track",
								x: 78,
								y: h / 2 - 34,
								w: 60,
								h: 48,
								onTap: () => skip(1)
							}],
							draw: (p, v) => {
								const c = p.t.ink[0];
								if (v.hot === "back") p.rect({
									x: -78,
									y: h / 2 - 34,
									w: 48,
									h: 48,
									r: 24
								}, [
									c,
									c,
									c,
									.1
								]);
								if (v.hot === "next") p.rect({
									x: 78,
									y: h / 2 - 34,
									w: 48,
									h: 48,
									r: 24
								}, [
									c,
									c,
									c,
									.1
								]);
								p.icon("backward_fill", -78, h / 2 - 34, { size: 32 });
								p.icon("forward_fill", 78, h / 2 - 34, { size: 32 });
							}
						},
						play: {
							part: "body",
							frame: {
								x: 0,
								y: h / 2 - 34,
								w: 38,
								h: 38
							},
							hits: [{
								id: "play",
								label: st.playing ? "Pause" : "Play",
								x: 0,
								y: h / 2 - 34,
								w: 60,
								h: 52,
								onTap: toggle
							}],
							draw: (p, v) => {
								const c = p.t.ink[0];
								if (v.hot === "play") p.rect({
									x: v.frame.x,
									y: v.frame.y,
									w: 52,
									h: 52,
									r: 26
								}, [
									c,
									c,
									c,
									.1
								]);
								playIcon(p, v.frame.x, v.frame.y, v.frame.w);
							}
						}
					}
				};
			}
		}
	});
	return surface;
}
function tabs(stage, o) {
	const selector = new Selector(stage, {
		label: "Tabs",
		items: o.items,
		value: o.value,
		onChange: o.onChange,
		kind: "tabs"
	});
	const input = document.createElement("input");
	input.type = "text";
	input.className = "field";
	input.placeholder = "Search";
	input.setAttribute("aria-label", "Search");
	input.autocomplete = "off";
	input.spellcheck = false;
	input.style.display = "none";
	stage.overlay.appendChild(input);
	input.addEventListener("input", () => stage.wake());
	const h = 62;
	const f = 48;
	const flow = {
		response: .33,
		damping: .78,
		size: {
			response: .33,
			damping: .78
		}
	};
	let seen = 1;
	const open = (s) => {
		s.go("search");
		input.style.display = "";
		input.focus({ preventScroll: true });
	};
	const close = (s) => {
		input.blur();
		input.value = "";
		s.go("tabs");
	};
	return new Surface(stage, {
		initial: "tabs",
		z: o.z ?? 30,
		children: [{
			update: (dt) => selector.update(dt),
			draw: () => {}
		}],
		onChange: (state) => {
			if (state === "tabs") {
				input.blur();
				input.value = "";
			}
		},
		states: {
			tabs: (s) => {
				const bar = Math.min(stage.width - 42 - h - 8, o.items.length * 86 + 8);
				const total = bar + 8 + h;
				const left = -total / 2;
				const grow = selector.bar.value;
				selector.layout(bar, h, 4);
				return {
					parts: {
						bar: {
							x: left + bar / 2,
							y: 0,
							w: bar + grow * 7,
							h: h + grow * 3
						},
						search: {
							x: left + total - h / 2,
							y: 0,
							w: h,
							h
						}
					},
					flow,
					goo: 6,
					views: {
						tabs: {
							part: "bar",
							delay: .06,
							draw: (p, v) => {
								seen = v.presence;
								selector.draw(p, 0, 0, s.state === "tabs");
							}
						},
						current: {
							part: "bar",
							frame: {
								x: selector.spot,
								y: -7.5,
								w: 27,
								h: 27
							},
							draw: (p, v) => {
								if (s.state === "tabs" && seen < .98) p.icon(o.items.find((i) => i.id === o.value()).icon, v.frame.x, v.frame.y, {
									size: 27,
									scale: v.frame.w / 27,
									alpha: 1 - seen
								});
							}
						},
						glass: {
							part: "search",
							frame: {
								x: 0,
								y: 0,
								w: 27,
								h: 27
							},
							hits: [{
								id: "search",
								label: "Search",
								x: 0,
								y: 0,
								w: h,
								h,
								onTap: () => open(s)
							}],
							draw: (p, v) => p.icon("search", v.frame.x, v.frame.y, {
								size: 27,
								scale: v.frame.w / 27
							})
						}
					}
				};
			},
			search: (s) => {
				const total = Math.min(stage.width - 32, 520);
				const left = -total / 2;
				const fw = total - 116;
				const results = o.search(input.value);
				const row = 54;
				const rh = Math.max(results.length, 1) * row + 16;
				const current = o.items.find((i) => i.id === o.value());
				return {
					elevated: true,
					kind: "panel",
					dismiss: "tabs",
					goo: 6,
					flow,
					parts: {
						bar: {
							x: left + f / 2,
							y: 0,
							w: f,
							h: f
						},
						search: {
							x: left + f + 10 + fw / 2,
							y: 0,
							w: fw,
							h: f
						},
						close: {
							x: left + total - f / 2,
							y: 0,
							w: f,
							h: f,
							from: "search",
							into: "search"
						},
						results: {
							x: 0,
							y: -36 - rh / 2,
							w: total,
							h: rh,
							r: 30,
							from: "search",
							into: "search",
							delay: .05
						}
					},
					views: {
						current: {
							part: "bar",
							frame: {
								x: 0,
								y: 0,
								w: 25,
								h: 25
							},
							hits: [{
								id: "back",
								label: "Back to tabs",
								x: 0,
								y: 0,
								w: f,
								h: f,
								onTap: () => close(s)
							}],
							draw: (p, v) => p.icon(current.icon, v.frame.x, v.frame.y, {
								size: 27,
								scale: v.frame.w / 27
							})
						},
						glass: {
							part: "search",
							frame: {
								x: -fw / 2 + 27,
								y: 0,
								w: 21,
								h: 21
							},
							draw: (p, v) => p.icon("search", v.frame.x, v.frame.y, {
								size: 27,
								scale: v.frame.w / 27,
								color: p.secondary(.8)
							})
						},
						field: {
							part: "search",
							delay: .06,
							draw: (p, v) => {
								v.place(input, {
									x: 20,
									y: 0,
									w: fw - 62,
									h: 40
								});
								const c = Math.round(p.t.ink[0] * 255);
								input.style.color = input.style.caretColor = `rgb(${c},${c},${c})`;
								input.style.fontSize = `${17 * stage.unit}px`;
								input.style.zIndex = String(p.t.z * 10 + 3);
							}
						},
						close: {
							part: "close",
							delay: .1,
							hits: [{
								id: "close",
								label: "Close search",
								x: 0,
								y: 0,
								w: f,
								h: f,
								onTap: () => close(s)
							}],
							draw: (p) => p.icon("xmark", 0, 0, { size: 21 })
						},
						results: {
							part: "results",
							delay: .1,
							hits: results.map((r, i) => ({
								id: r.id,
								label: `${r.title}, ${r.subtitle}`,
								slide: true,
								x: 0,
								y: -rh / 2 + 8 + row * (i + .5),
								w: total - 16,
								h: row,
								r: 22,
								onTap: () => {
									close(s);
									r.onTap();
								}
							})),
							draw: (p, v) => {
								const c = p.t.ink[0];
								if (!results.length) p.text("No Results", 0, 0, {
									size: 17,
									weight: 600,
									align: "center",
									color: p.secondary(.6)
								});
								results.forEach((r, i) => {
									const y = -rh / 2 + 8 + row * (i + .5);
									if (v.hot === r.id) p.rect({
										x: 0,
										y,
										w: total - 16,
										h: row,
										r: 22
									}, [
										c,
										c,
										c,
										.1
									]);
									p.icon(r.icon, -total / 2 + 38, y, { size: 25 });
									p.text(r.title, -total / 2 + 66, y - 9, {
										size: 17,
										weight: 520
									});
									p.text(r.subtitle, -total / 2 + 66, y + 11, {
										size: 13,
										color: p.secondary(.62)
									});
								});
							}
						}
					}
				};
			}
		}
	});
}
// src/liquid/droplets.ts
var Droplets = class {
	stage;
	options;
	bounds = {
		left: 0,
		top: 0,
		right: 0,
		bottom: 0
	};
	bodies = [];
	constructor(stage, options) {
		this.stage = stage;
		this.options = options;
	}
	add(d) {
		const body = {
			d,
			base: {
				w: d.w,
				h: d.h
			},
			x: new Spring(d.x, .4, .8),
			y: new Spring(d.y, .4, .8),
			sx: new Spring(0, .3, .8),
			sy: new Spring(0, .3, .8),
			press: new Press(),
			tracker: new VelocityTracker(),
			down: false,
			gx: 0,
			gy: 0,
			hit: new Hit(this.stage, {
				label: d.label,
				onDown: (x, y, e) => {
					body.down = true;
					body.gx = x - body.x.value;
					body.gy = y - body.y.value;
					body.tracker.reset();
					body.tracker.add(e.timeStamp, x, y);
					body.press.begin(x, y);
					this.stage.setTouch(x, y, true);
				},
				onMove: (x, y, e) => {
					body.tracker.add(e.timeStamp, x, y);
					const b = this.bounds;
					const nx = x - body.gx;
					const ny = y - body.gy;
					const cx = clamp(nx, b.left + d.w / 2, b.right - d.w / 2);
					const cy = clamp(ny, b.top + d.h / 2, b.bottom - d.h / 2);
					body.x.tune(.09, 1).to(cx + rubberband(nx - cx, 160));
					body.y.tune(.09, 1).to(cy + rubberband(ny - cy, 160));
					body.press.move(x, y);
					body.press.dx.to(0);
					body.press.dy.to(0);
					this.stage.setTouch(x, y, true);
				},
				onUp: (x, y, e) => {
					body.down = false;
					body.press.end();
					this.stage.setTouch(x, y, false);
					const [vx, vy] = body.tracker.get(e.timeStamp);
					const b = this.bounds;
					body.x.tune(.5, .86).to(clamp(body.x.value + project(vx, .994), b.left + d.w / 2, b.right - d.w / 2), vx);
					body.y.tune(.5, .86).to(clamp(body.y.value + project(vy, .994), b.top + d.h / 2, b.bottom - d.h / 2), vy);
				},
				onKey: (k) => {
					const dx = k === "ArrowRight" ? 24 : k === "ArrowLeft" ? -24 : 0;
					const dy = k === "ArrowDown" ? 24 : k === "ArrowUp" ? -24 : 0;
					if (!dx && !dy) return false;
					body.x.tune(.4, .8).to(body.x.target + dx);
					body.y.tune(.4, .8).to(body.y.target + dy);
					return true;
				}
			})
		};
		this.bodies.push(body);
		return this;
	}
	scale(k) {
		for (const b of this.bodies) {
			b.d.w = b.base.w * k;
			b.d.h = b.base.h * k;
		}
	}
	move(id, x, y, snap = false) {
		const b = this.bodies.find((q) => q.d.id === id);
		if (!b) return;
		if (snap) {
			b.x.snap(x);
			b.y.snap(y);
		} else {
			b.x.tune(.5, .86).to(x);
			b.y.tune(.5, .86).to(y);
		}
		this.stage.wake();
	}
	update(dt) {
		let active = false;
		for (const b of this.bodies) {
			active = b.x.step(dt) || active;
			active = b.y.step(dt) || active;
			const k = motion.reduced ? 0 : motion.travel / 5200;
			b.sx.to(clamp(Math.abs(b.x.velocity) * k, 0, .22));
			b.sy.to(clamp(Math.abs(b.y.velocity) * k, 0, .22));
			if (b.sx.target < .002) b.sx.target = 0;
			if (b.sy.target < .002) b.sy.target = 0;
			active = b.sx.step(dt) || active;
			active = b.sy.step(dt) || active;
			active = b.press.step(dt) || active;
		}
		return active;
	}
	draw(p) {
		p.push({ z: this.options.z ?? 10 });
		const shapes = [];
		let glow = void 0;
		let energy = 0;
		for (const b of this.bodies) {
			const { w, h, r } = b.d;
			const sx = b.sx.value;
			const sy = b.sy.value;
			const box = {
				x: b.x.value,
				y: b.y.value,
				w: w * (1 + sx) * (1 - sy * .7),
				h: h * (1 + sy) * (1 - sx * .7),
				r: r ?? Math.min(w, h) / 2
			};
			if (r === void 0) box.r = Math.min(box.w, box.h) / 2;
			const f = b.press.apply(box, 1).box;
			shapes.push(f);
			if (b.press.light.strength > .01) {
				glow = {
					...b.press.light,
					radius: 110
				};
				energy = b.press.energy * .5;
			}
			const q = p.box(f);
			b.hit.stack(p.t.z * 10 + (b.down ? 5 : 1));
			b.hit.place(q.x, q.y, q.w, q.h, q.r, p.t.alpha > .5);
		}
		const m = this.options.material();
		m.energy += energy;
		p.glass({
			shapes,
			smooth: Math.max(this.options.smooth(), .001),
			material: m,
			glow
		});
		p.pop();
	}
	hide() {
		this.bodies.forEach((b) => b.hit.hide());
	}
};
// src/liquid/sdf.ts
var INF = 1e20;
function edt1d(f, d, v, z, n) {
	v[0] = 0;
	z[0] = -1e20;
	z[1] = INF;
	for (let q = 1, k = 0; q < n; q++) {
		let s;
		do {
			const r = v[k];
			s = (f[q] - f[r] + q * q - r * r) / (q - r) / 2;
		} while (s <= z[k] && --k > -1);
		k++;
		v[k] = q;
		z[k] = s;
		z[k + 1] = INF;
	}
	for (let q = 0, k = 0; q < n; q++) {
		while (z[k + 1] < q) k++;
		const r = v[k];
		d[q] = f[r] + (q - r) * (q - r);
	}
}
function edt(grid, w, h) {
	const n = Math.max(w, h);
	const f = new Float64Array(n);
	const d = new Float64Array(n);
	const v = new Int16Array(n);
	const z = new Float64Array(n + 1);
	for (let x = 0; x < w; x++) {
		for (let y = 0; y < h; y++) f[y] = grid[y * w + x];
		edt1d(f, d, v, z, h);
		for (let y = 0; y < h; y++) grid[y * w + x] = d[y];
	}
	for (let y = 0; y < h; y++) {
		for (let x = 0; x < w; x++) f[x] = grid[y * w + x];
		edt1d(f, d, v, z, w);
		for (let x = 0; x < w; x++) grid[y * w + x] = d[x];
	}
}
function distanceField(ctx, w, h, pixelsPerPoint) {
	const rgba = ctx.getImageData(0, 0, w, h).data;
	const n = w * h;
	const outer = new Float64Array(n);
	const inner = new Float64Array(n);
	for (let i = 0; i < n; i++) {
		const a = rgba[i * 4 + 3] / 255;
		outer[i] = a === 1 ? 0 : a === 0 ? INF : Math.max(0, .5 - a) ** 2;
		inner[i] = a === 1 ? INF : a === 0 ? 0 : Math.max(0, a - .5) ** 2;
	}
	edt(outer, w, h);
	edt(inner, w, h);
	const out = new Float32Array(n);
	for (let i = 0; i < n; i++) out[i] = (Math.sqrt(outer[i]) - Math.sqrt(inner[i])) / pixelsPerPoint;
	return out;
}
export { Blob, Droplets, Hit, Lens, Painter, Press, Rest, Scroll, Selector, Slider, Spring, Stage, Stepper, Surface, Toggle, VelocityTracker, actionSheet, actions, button, clamp, colors, confirm, customIcons, distanceField, download, label, lensMaterial, lerp, menu, mixMaterial, motion, player, project, quantity, resolveMaterial, rubberband, smooth, tabs, toolbar, typefaces, volume };
