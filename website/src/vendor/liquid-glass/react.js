import { createContext, createElement, forwardRef, useCallback, useContext, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState } from "react";
import { l as animate, n as squircle, r as GlassLayer, s as installGels, t as Morph, u as halt } from "./engine-CDTFtZKh.js";
import { t as Lens, v as clamp } from "./engine-cBfVNddF.js";
import { jsx, jsxs } from "react/jsx-runtime";
// src/react/index.tsx
var Context = createContext({
	layer: null,
	dark: true
});
var useGlass = () => useContext(Context);
function GlassProvider({ dark = true, backdrop, tuning, disabled = false, className, style, children }) {
	const host = useRef(null);
	const [layer, setLayer] = useState(null);
	const latest = useRef({
		dark,
		backdrop,
		tuning
	});
	latest.current = {
		dark,
		backdrop,
		tuning
	};
	useLayoutEffect(() => {
		document.documentElement.dataset.glass = dark ? "dark" : "light";
		layer?.setDark(dark);
	}, [dark, layer]);
	useEffect(() => installGels(), []);
	useLayoutEffect(() => {
		if (disabled || !host.current) return;
		let made = null;
		try {
			made = new GlassLayer(host.current, latest.current);
		} catch {
			made = null;
		}
		setLayer(made);
		return () => {
			setLayer(null);
			made?.dispose();
		};
	}, [disabled]);
	const strength = Array.isArray(backdrop.strength) ? backdrop.strength.join() : backdrop.strength;
	useLayoutEffect(() => {
		layer?.setBackdrop(latest.current.backdrop);
	}, [
		layer,
		backdrop.image,
		backdrop.color.join(),
		strength
	]);
	const [top, bottom] = Array.isArray(backdrop.strength) ? backdrop.strength : [backdrop.strength ?? 1, backdrop.strength ?? 1];
	const [r, g, b] = backdrop.color.map((c) => Math.round(c * 255));
	const plain = layer ? {} : {
		backgroundColor: `rgb(${r}, ${g}, ${b})`,
		backgroundImage: backdrop.image ? `linear-gradient(rgba(${r}, ${g}, ${b}, ${1 - top}), rgba(${r}, ${g}, ${b}, ${1 - bottom})), url("${backdrop.image}")` : void 0,
		backgroundSize: "cover",
		backgroundPosition: "center"
	};
	const value = useMemo(() => ({
		layer,
		dark
	}), [layer, dark]);
	return /* @__PURE__ */ jsxs(Context.Provider, {
		value,
		children: [/* @__PURE__ */ jsx("div", {
			ref: host,
			"aria-hidden": true,
			className,
			style: {
				position: "absolute",
				inset: 0,
				zIndex: 0,
				overflow: "hidden",
				pointerEvents: "none",
				...plain,
				...style
			}
		}), children]
	});
}
function usePane(ref, options) {
	const { layer } = useGlass();
	const pane = useRef(null);
	const latest = useRef(options);
	latest.current = options;
	const on = options !== null;
	const key = options ? JSON.stringify(options) : "";
	useLayoutEffect(() => {
		if (!layer || !on || !ref.current || !latest.current) return;
		const p = layer.add(ref.current, latest.current);
		pane.current = p;
		return () => {
			pane.current = null;
			p.remove();
		};
	}, [
		layer,
		on,
		ref
	]);
	useLayoutEffect(() => {
		if (latest.current) pane.current?.update(latest.current);
	}, [key]);
	return layer !== null;
}
var Glass = forwardRef(function Glass({ as = "div", radius, surface = "lens", size = "small", kind, tint, tone, opacity, group, blend, className = "", style, children, ...rest }, ref) {
	const own = useRef(null);
	useImperativeHandle(ref, () => own.current);
	const lens = surface === "lens";
	const live = usePane(own, lens ? {
		radius,
		kind,
		tint,
		tone,
		opacity,
		group,
		blend
	} : null);
	const frost = !lens || !live;
	useLayoutEffect(() => {
		return frost && radius !== void 0 && own.current ? squircle(own.current, radius) : void 0;
	}, [frost, radius]);
	return createElement(as, {
		...rest,
		ref: own,
		"data-size": frost ? size : void 0,
		className: frost ? `lg-frost ${className}` : className,
		style: radius === void 0 ? style : {
			borderRadius: radius,
			...style
		}
	}, children);
});
var GlassSwitch = forwardRef(function GlassSwitch({ checked, onChange, width = 64, height = 28, inset, color, className = "", style, disabled, ...rest }, ref) {
	const own = useRef(null);
	const thumb = useRef(null);
	useImperativeHandle(ref, () => own.current);
	const gap = inset ?? Math.max(1.5, height * .075);
	const tall = height - gap * 2;
	const wide = Math.min(tall * 1.5, width * .6);
	const reach = (width - wide) / 2 - gap;
	const lens = useRef(null);
	if (!lens.current) lens.current = new Lens(checked ? reach : -reach, {
		w: wide,
		h: tall
	}, {
		w: wide * 1.55,
		h: tall * 1.6
	});
	const drag = useRef({
		x: 0,
		moved: false,
		side: checked,
		down: false,
		hold: 0
	});
	const state = useRef({
		checked,
		onChange,
		reach
	});
	state.current = {
		checked,
		onChange,
		reach
	};
	const draw = useCallback(() => {
		const el = thumb.current;
		const l = lens.current;
		if (!el || !l) return;
		const b = l.box(0);
		const s = el.style;
		s.width = `${b.w.toFixed(2)}px`;
		s.height = `${b.h.toFixed(2)}px`;
		s.transform = `translate(${(width / 2 + b.x - b.w / 2).toFixed(2)}px, ${(height / 2 - b.h / 2).toFixed(2)}px)`;
		s.setProperty("--clear", clamp(l.clear.value).toFixed(3));
	}, [width, height]);
	const step = useCallback((dt) => {
		const l = lens.current;
		if (!l) return false;
		const d = drag.current;
		if (!d.down && d.hold > 0) {
			d.hold -= dt;
			if (d.hold <= 0) l.lower();
		}
		const active = l.step(dt) || d.hold > 0;
		draw();
		return active;
	}, [draw]);
	useLayoutEffect(() => {
		lens.current.rest = {
			w: wide,
			h: tall
		};
		lens.current.raised = {
			w: wide * 1.55,
			h: tall * 1.6
		};
		draw();
		return () => halt(step);
	}, [
		draw,
		step,
		wide,
		tall
	]);
	const first = useRef(true);
	useLayoutEffect(() => {
		const l = lens.current;
		const x = checked ? reach : -reach;
		if (first.current) {
			first.current = false;
			l.place(x);
			draw();
			return;
		}
		if (l.pos.target === x) return;
		l.release(x);
		animate(step);
	}, [
		checked,
		reach,
		draw,
		step
	]);
	const down = (e) => {
		if (e.button !== 0 || disabled) return;
		e.currentTarget.setPointerCapture(e.pointerId);
		drag.current = {
			x: e.clientX,
			moved: false,
			side: checked,
			down: true,
			hold: 0
		};
		lens.current.raise();
		animate(step);
	};
	const move = (e) => {
		const d = drag.current;
		if (!d.down) return;
		const by = e.clientX - d.x;
		if (!d.moved && Math.abs(by) < 4) return;
		d.moved = true;
		const far = Math.max(6, reach);
		const want = d.side ? by > -far : by > far;
		if (want === state.current.checked) return;
		state.current.onChange(want);
		d.side = want;
		d.x = e.clientX;
	};
	const up = () => {
		const d = drag.current;
		if (!d.down) return;
		d.down = false;
		d.hold = d.moved ? .05 : .24;
		animate(step);
	};
	const click = () => {
		if (drag.current.moved) {
			drag.current.moved = false;
			return;
		}
		if (drag.current.hold <= 0) {
			lens.current.raise();
			drag.current.hold = .24;
			animate(step);
		}
		onChange(!checked);
	};
	return /* @__PURE__ */ jsx("button", {
		type: "button",
		...rest,
		ref: own,
		role: "switch",
		"aria-checked": checked,
		disabled,
		className: `lg-switch ${className}`,
		style: {
			width,
			height,
			...color ? { "--lg-accent": color } : null,
			...style
		},
		onPointerDown: down,
		onPointerMove: move,
		onPointerUp: up,
		onPointerCancel: up,
		onClick: click,
		children: /* @__PURE__ */ jsx("span", {
			ref: thumb,
			className: "lg-thumb"
		})
	});
});
var GlassSegments = forwardRef(function GlassSegments({ active, axis = "x", onPick, className = "", thumbClassName = "", thumbStyle, children, onPointerDownCapture, ...rest }, ref) {
	const own = useRef(null);
	const thumb = useRef(null);
	useImperativeHandle(ref, () => own.current);
	const lens = useRef(null);
	const cross = useRef({
		at: 0,
		w: 0,
		h: 0,
		shown: false,
		hold: 0,
		down: false
	});
	const latest = useRef({
		active,
		onPick
	});
	latest.current = {
		active,
		onPick
	};
	if (!lens.current) lens.current = new Lens(0, {
		w: 0,
		h: 0
	}, {
		w: 0,
		h: 0
	});
	const draw = useCallback(() => {
		const el = thumb.current;
		const l = lens.current;
		if (!el || !l) return;
		const c = cross.current;
		const s = el.style;
		if (!c.shown) {
			s.opacity = "0";
			return;
		}
		const b = l.box(0);
		const along = axis === "x";
		const w = along ? b.w : b.h;
		const h = along ? b.h : b.w;
		const x = along ? b.x : c.at;
		const y = along ? c.at : b.x;
		s.opacity = "1";
		s.width = `${w.toFixed(2)}px`;
		s.height = `${h.toFixed(2)}px`;
		s.transform = `translate(${(x - w / 2).toFixed(2)}px, ${(y - h / 2).toFixed(2)}px)`;
		s.setProperty("--clear", clamp(l.clear.value).toFixed(3));
	}, [axis]);
	const step = useCallback((dt) => {
		const l = lens.current;
		const c = cross.current;
		if (!l) return false;
		if (!c.down && c.hold > 0) {
			c.hold -= dt;
			if (c.hold <= 0) l.lower();
		}
		const a = l.step(dt) || c.hold > 0;
		draw();
		return a;
	}, [draw]);
	const settle = useCallback((jump) => {
		const root = own.current;
		const l = lens.current;
		if (!root || !l) return;
		const c = cross.current;
		const el = active === null ? null : root.querySelector(`[data-segment="${CSS.escape(String(active))}"]`);
		if (!el || !el.offsetWidth) {
			c.shown = false;
			draw();
			return;
		}
		let x = 0;
		let y = 0;
		for (let n = el; n && n !== root; n = n.offsetParent) {
			x += n.offsetLeft;
			y += n.offsetTop;
		}
		const w = el.offsetWidth;
		const h = el.offsetHeight;
		const along = axis === "x";
		const at = along ? x + w / 2 : y + h / 2;
		const size = along ? {
			w,
			h
		} : {
			w: h,
			h: w
		};
		const same = Math.abs(l.pos.target - at) < .5 && Math.abs(size.w - l.rest.w) < .5 && Math.abs(size.h - l.rest.h) < .5;
		c.at = along ? y + h / 2 : x + w / 2;
		l.rest = size;
		l.raised = {
			w: size.w + 6,
			h: size.h + 6
		};
		if (thumb.current) {
			const seen = getComputedStyle(el);
			thumb.current.style.borderRadius = seen.borderRadius;
			thumb.current.style.setProperty("corner-shape", seen.getPropertyValue("corner-shape"));
		}
		if (!c.shown || jump) {
			c.shown = true;
			l.place(at);
			draw();
			return;
		}
		if (same) {
			draw();
			return;
		}
		l.raise();
		l.release(at);
		c.hold = .16;
		animate(step);
	}, [
		active,
		axis,
		draw,
		step
	]);
	useLayoutEffect(() => settle(false), [settle]);
	useEffect(() => {
		const root = own.current;
		if (!root) return;
		const watch = new ResizeObserver(() => settle(true));
		watch.observe(root);
		return () => {
			watch.disconnect();
			halt(step);
		};
	}, [settle, step]);
	return /* @__PURE__ */ jsxs("div", {
		...rest,
		ref: own,
		className: `lg-segments ${className}`,
		onPointerDownCapture: (e) => {
			onPointerDownCapture?.(e);
			const c = cross.current;
			if (!(e.target.closest("[data-segment]")?.getAttribute("data-segment") === String(active)) || !c.shown) return;
			c.down = true;
			const l = lens.current;
			l.raise();
			animate(step);
			const along = axis === "x";
			const root = own.current;
			const read = (ev) => along ? ev.clientX : ev.clientY;
			const box = root.getBoundingClientRect();
			const scale = (along ? box.width / root.offsetWidth : box.height / root.offsetHeight) || 1;
			const edge = along ? box.left + root.clientLeft : box.top + root.clientTop;
			const stops = [...root.querySelectorAll("[data-segment]")].filter((el) => el.offsetWidth && !el.matches(":disabled, [aria-disabled=\"true\"]")).map((el) => {
				const r = el.getBoundingClientRect();
				return {
					value: el.getAttribute("data-segment"),
					at: ((along ? r.left + r.width / 2 : r.top + r.height / 2) - edge) / scale
				};
			}).sort((a, b) => a.at - b.at);
			const pointer = e.pointerId;
			const from = read(e);
			const home = l.pos.target;
			const low = stops[0]?.at ?? home;
			const high = stops[stops.length - 1]?.at ?? home;
			const soft = (over) => over * 26 / (26 + Math.abs(over));
			let moved = false;
			let trail = [{
				t: e.timeStamp,
				x: from
			}];
			const move = (ev) => {
				if (ev.pointerId !== pointer || !latest.current.onPick || stops.length < 2) return;
				const x = read(ev);
				if (!moved && Math.abs(x - from) < 4) return;
				moved = true;
				trail = [...trail.filter((p) => ev.timeStamp - p.t < 80), {
					t: ev.timeStamp,
					x
				}];
				const at = home + (x - from) / scale;
				l.track(at < low ? low + soft(at - low) : at > high ? high + soft(at - high) : at);
				animate(step);
			};
			const up = (ev) => {
				if (ev.pointerId !== pointer) return;
				window.removeEventListener("pointermove", move);
				window.removeEventListener("pointerup", up);
				window.removeEventListener("pointercancel", up);
				c.down = false;
				c.hold = .06;
				if (moved) {
					const first = trail[0];
					const last = trail[trail.length - 1];
					const speed = last.t > first.t ? (last.x - first.x) / (last.t - first.t) * 1e3 / scale : 0;
					const landing = home + (last.x - from) / scale + (ev.type === "pointercancel" ? 0 : speed * .099);
					const nearest = stops.reduce((a, b) => Math.abs(b.at - landing) < Math.abs(a.at - landing) ? b : a);
					const swallow = (click) => {
						click.stopPropagation();
						click.preventDefault();
					};
					window.addEventListener("click", swallow, {
						capture: true,
						once: true
					});
					setTimeout(() => window.removeEventListener("click", swallow, true), 0);
					l.release(home, speed);
					if (ev.type !== "pointercancel" && nearest.value !== String(latest.current.active)) latest.current.onPick?.(nearest.value);
				}
				animate(step);
			};
			window.addEventListener("pointermove", move);
			window.addEventListener("pointerup", up);
			window.addEventListener("pointercancel", up);
		},
		children: [/* @__PURE__ */ jsx("span", {
			ref: thumb,
			"aria-hidden": true,
			className: `lg-segment-thumb ${thumbClassName}`,
			style: thumbStyle
		}), children]
	});
});
var GlassMorph = forwardRef(function GlassMorph({ open, radius, trigger, origin, keepTrigger, size = "large", className = "", bodyClassName = "", bodyStyle, style, onClosed, children, ...rest }, ref) {
	const [shown, setShown] = useState(open);
	if (open && !shown) setShown(true);
	const panel = useRef(null);
	const skin = useRef(null);
	const body = useRef(null);
	const morph = useRef(null);
	const closed = useRef(onClosed);
	closed.current = onClosed;
	const frozen = useRef(children);
	if (open) frozen.current = children;
	useImperativeHandle(ref, () => panel.current, [shown]);
	useLayoutEffect(() => {
		if (!shown || !panel.current || !skin.current || !body.current) return;
		const m = new Morph({
			panel: panel.current,
			skin: skin.current,
			body: body.current,
			trigger: trigger?.current
		}, {
			radius,
			origin,
			keepTrigger,
			settled: (on) => {
				if (on) return;
				setShown(false);
				closed.current?.();
			}
		});
		morph.current = m;
		const watch = new ResizeObserver(() => m.resize());
		watch.observe(panel.current);
		return () => {
			watch.disconnect();
			m.dispose();
			morph.current = null;
		};
	}, [shown]);
	useLayoutEffect(() => {
		if (!shown) return;
		if (open) morph.current?.open();
		else morph.current?.close();
	}, [open, shown]);
	if (!shown) return null;
	return /* @__PURE__ */ jsxs("div", {
		...rest,
		ref: panel,
		className: `lg-morph ${className}`,
		style: {
			borderRadius: radius,
			...style,
			pointerEvents: open ? style?.pointerEvents : "none"
		},
		children: [/* @__PURE__ */ jsx("div", {
			ref: skin,
			"aria-hidden": true,
			"data-size": size,
			className: "lg-morph-skin lg-frost",
			style: { borderRadius: radius }
		}), /* @__PURE__ */ jsx("div", {
			ref: body,
			className: bodyClassName,
			style: bodyStyle,
			children: frozen.current
		})]
	});
});
export { Glass, GlassMorph, GlassProvider, GlassSegments, GlassSwitch, squircle, useGlass, usePane };
