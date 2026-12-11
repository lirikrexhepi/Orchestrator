package browser

const threeHelperInitScript = `(() => {
	if (window.__orchestrator3d) return;
	const state = { scenes: [], renderers: [], main: null, last: null, frames: 0, renders: 0, at: 0, waiters: [] };
	const remember = (list, item) => {
		if (!item || list.indexOf(item) >= 0) return;
		list.push(item);
		if (list.length > 16) list.shift();
	};
	const flushWaiters = () => {
		if (!state.waiters.length) return;
		const keep = [];
		for (const w of state.waiters) {
			if (state.frames >= w.target) {
				clearTimeout(w.timer);
				w.resolve({ frames: state.frames });
			} else {
				keep.push(w);
			}
		}
		state.waiters = keep;
	};
	const wrapRenderer = (r) => {
		if (!r || typeof r.render !== 'function' || r.__orchestratorWrapped) return;
		const original = r.render;
		try {
			Object.defineProperty(r, '__orchestratorWrapped', { value: true, enumerable: false });
			r.render = function (scene, camera) {
				const out = original.apply(this, arguments);
				try {
					state.renders++;
					const entry = { renderer: this, scene, camera };
					state.last = entry;
					if (scene && scene.isScene) remember(state.scenes, scene);
					let target = null;
					try { target = typeof this.getRenderTarget === 'function' ? this.getRenderTarget() : null; } catch (e) {}
					const canvas = this.domElement;
					const fullSize = !target || (canvas && Math.abs((target.width || 0) - canvas.width) <= 2 && Math.abs((target.height || 0) - canvas.height) <= 2);
					const quad = camera && camera.isOrthographicCamera && camera.near === 0 && camera.far === 1 && camera.left === -1 && camera.right === 1;
					const size = scene && scene.children ? scene.children.length : 0;
					const now = performance.now();
					if (camera && !quad && fullSize && size > 2) {
						const mainSize = state.main && state.main.scene && state.main.scene.children ? state.main.scene.children.length : -1;
						if (!state.main || size >= mainSize || now - (state.mainAt || 0) > 1000) {
							state.main = entry;
							state.mainAt = now;
						}
					}
					if (!target) {
						if (now - state.at > 2) state.frames++;
						state.at = now;
						flushWaiters();
					}
				} catch (e) {}
				return out;
			};
		} catch (e) {}
	};
	const observe = (obj) => {
		try {
			if (!obj) return;
			if (obj.isScene) remember(state.scenes, obj);
			else if (typeof obj.render === 'function' && (obj.domElement || obj.isWebGLRenderer || obj.isWebGPURenderer || obj.isRenderer)) {
				remember(state.renderers, obj);
				wrapRenderer(obj);
			}
		} catch (e) {}
	};
	try {
		let devtools = window.__THREE_DEVTOOLS__;
		if (!devtools) {
			devtools = new EventTarget();
			Object.defineProperty(window, '__THREE_DEVTOOLS__', { value: devtools, configurable: true, writable: true });
		}
		if (devtools && typeof devtools.addEventListener === 'function') {
			devtools.addEventListener('observe', (ev) => observe(ev && ev.detail));
		}
	} catch (e) {}

	const round = (n) => Math.round(n * 1000) / 1000;
	const vecArr = (v) => (v ? [round(v.x), round(v.y), round(v.z)] : null);
	const ctx = () => {
		const e = state.main || state.last;
		if (!e || !e.camera) throw new Error('No three.js frame rendered yet. Wait for the scene to draw (__orchestrator3d.nextFrame()) and retry.');
		return e;
	};
	const Vec = (camera) => camera.position.constructor;
	const canvasRect = (renderer) => {
		const el = renderer && renderer.domElement;
		if (el && typeof el.getBoundingClientRect === 'function') return el.getBoundingClientRect();
		return { left: 0, top: 0, width: window.innerWidth, height: window.innerHeight };
	};
	const toVec = (V, p) => {
		if (Array.isArray(p)) return new V(+p[0] || 0, +p[1] || 0, +p[2] || 0);
		if (p && typeof p === 'object') return new V(+p.x || 0, +p.y || 0, +p.z || 0);
		throw new Error('point must be [x,y,z] or {x,y,z}');
	};
	const projectVec = (e, world) => {
		const cam = e.camera;
		cam.updateMatrixWorld();
		if (cam.matrixWorldInverse && cam.matrixWorld && typeof cam.matrixWorldInverse.invert === 'function') cam.matrixWorldInverse.copy(cam.matrixWorld).invert();
		const V = Vec(cam);
		const camPos = new V().setFromMatrixPosition(cam.matrixWorld);
		const v = world.clone().project(cam);
		const r = canvasRect(e.renderer);
		const onScreen = v.z >= -1 && v.z <= 1 && Math.abs(v.x) <= 1 && Math.abs(v.y) <= 1;
		return {
			x: round(r.left + ((v.x + 1) / 2) * r.width),
			y: round(r.top + ((1 - v.y) / 2) * r.height),
			depth: round(camPos.distanceTo(world)),
			onScreen,
		};
	};

	const makeRay = (V) => {
		const tmp = () => new V();
		const ray = {
			origin: new V(),
			direction: new V(0, 0, -1),
			set(o, d) { this.origin.copy(o); this.direction.copy(d); return this; },
			copy(r) { this.origin.copy(r.origin); this.direction.copy(r.direction); return this; },
			clone() { const c = makeRay(V); c.origin.copy(this.origin); c.direction.copy(this.direction); return c; },
			equals(r) { return r.origin.equals(this.origin) && r.direction.equals(this.direction); },
			at(t, target) { return (target || tmp()).copy(this.origin).addScaledVector(this.direction, t); },
			lookAt(v) { this.direction.copy(v).sub(this.origin).normalize(); return this; },
			recast(t) { this.origin.copy(this.at(t, tmp())); return this; },
			closestPointToPoint(point, target) {
				const out = target || tmp();
				out.subVectors(point, this.origin);
				const d = out.dot(this.direction);
				if (d < 0) return out.copy(this.origin);
				return out.copy(this.origin).addScaledVector(this.direction, d);
			},
			distanceSqToPoint(point) {
				const v = tmp().subVectors(point, this.origin);
				const d = v.dot(this.direction);
				if (d < 0) return this.origin.distanceToSquared(point);
				v.copy(this.origin).addScaledVector(this.direction, d);
				return v.distanceToSquared(point);
			},
			distanceToPoint(point) { return Math.sqrt(this.distanceSqToPoint(point)); },
			intersectSphere(sphere, target) {
				const v = tmp().subVectors(sphere.center, this.origin);
				const tca = v.dot(this.direction);
				const d2 = v.dot(v) - tca * tca;
				const r2 = sphere.radius * sphere.radius;
				if (d2 > r2) return null;
				const thc = Math.sqrt(r2 - d2);
				const t0 = tca - thc;
				const t1 = tca + thc;
				if (t1 < 0) return null;
				return this.at(t0 < 0 ? t1 : t0, target);
			},
			intersectsSphere(sphere) { return this.distanceSqToPoint(sphere.center) <= sphere.radius * sphere.radius; },
			intersectBox(box, target) {
				let tmin, tmax, tymin, tymax, tzmin, tzmax;
				const ix = 1 / this.direction.x, iy = 1 / this.direction.y, iz = 1 / this.direction.z;
				const o = this.origin;
				if (ix >= 0) { tmin = (box.min.x - o.x) * ix; tmax = (box.max.x - o.x) * ix; } else { tmin = (box.max.x - o.x) * ix; tmax = (box.min.x - o.x) * ix; }
				if (iy >= 0) { tymin = (box.min.y - o.y) * iy; tymax = (box.max.y - o.y) * iy; } else { tymin = (box.max.y - o.y) * iy; tymax = (box.min.y - o.y) * iy; }
				if (tmin > tymax || tymin > tmax) return null;
				if (tymin > tmin || isNaN(tmin)) tmin = tymin;
				if (tymax < tmax || isNaN(tmax)) tmax = tymax;
				if (iz >= 0) { tzmin = (box.min.z - o.z) * iz; tzmax = (box.max.z - o.z) * iz; } else { tzmin = (box.max.z - o.z) * iz; tzmax = (box.min.z - o.z) * iz; }
				if (tmin > tzmax || tzmin > tmax) return null;
				if (tzmin > tmin || tmin !== tmin) tmin = tzmin;
				if (tzmax < tmax || tmax !== tmax) tmax = tzmax;
				if (tmax < 0) return null;
				return this.at(tmin >= 0 ? tmin : tmax, target);
			},
			intersectsBox(box) { return this.intersectBox(box, tmp()) !== null; },
			intersectTriangle(a, b, c, backfaceCulling, target) {
				const edge1 = tmp().subVectors(b, a);
				const edge2 = tmp().subVectors(c, a);
				const normal = tmp().crossVectors(edge1, edge2);
				let DdN = this.direction.dot(normal);
				let sign;
				if (DdN > 0) { if (backfaceCulling) return null; sign = 1; }
				else if (DdN < 0) { sign = -1; DdN = -DdN; }
				else return null;
				const diff = tmp().subVectors(this.origin, a);
				const DdQxE2 = sign * this.direction.dot(edge2.crossVectors(diff, edge2));
				if (DdQxE2 < 0) return null;
				const DdE1xQ = sign * this.direction.dot(edge1.cross(diff));
				if (DdE1xQ < 0) return null;
				if (DdQxE2 + DdE1xQ > DdN) return null;
				const QdN = -sign * diff.dot(normal);
				if (QdN < 0) return null;
				return this.at(QdN / DdN, target);
			},
			applyMatrix4(m) { this.origin.applyMatrix4(m); this.direction.transformDirection(m); return this; },
		};
		return ray;
	};

	const pathOf = (obj) => {
		const out = [];
		let n = obj.parent;
		while (n && out.length < 6) {
			out.unshift(n.name || n.type);
			n = n.parent;
		}
		return out;
	};
	const describe = (obj) => ({
		name: obj.name || '',
		type: obj.type || '',
		uuid: obj.uuid,
		path: pathOf(obj),
		userDataKeys: obj.userData ? Object.keys(obj.userData).slice(0, 12) : [],
	});
	const allScenes = () => {
		const list = state.scenes.slice();
		const e = state.main || state.last;
		if (e && e.scene && list.indexOf(e.scene) < 0) list.push(e.scene);
		return list;
	};
	const visibleTraverse = (root, fn) => {
		const walk = (o) => {
			if (!o || o.visible === false) return;
			fn(o);
			const kids = o.children || [];
			for (let i = 0; i < kids.length; i++) walk(kids[i]);
		};
		walk(root);
	};

	const pick = (x, y, opts) => {
		const options = opts || {};
		const e = ctx();
		const cam = e.camera;
		const V = Vec(cam);
		cam.updateMatrixWorld();
		const r = canvasRect(e.renderer);
		const nx = ((x - r.left) / r.width) * 2 - 1;
		const ny = -((y - r.top) / r.height) * 2 + 1;
		const ray = makeRay(V);
		if (cam.isOrthographicCamera) {
			ray.origin.set(nx, ny, (cam.near + cam.far) / (cam.near - cam.far)).unproject(cam);
			ray.direction.set(0, 0, -1).transformDirection(cam.matrixWorld);
		} else {
			ray.origin.setFromMatrixPosition(cam.matrixWorld);
			ray.direction.set(nx, ny, 0.5).unproject(cam).sub(ray.origin).normalize();
		}
		const raycaster = {
			ray,
			near: 0,
			far: Infinity,
			camera: cam,
			layers: cam.layers,
			firstHitOnly: false,
			params: { Mesh: {}, Line: { threshold: 1 }, Line2: { threshold: 0 }, LOD: {}, Points: { threshold: 1 }, Sprite: {} },
		};
		const includeAll = Boolean(options.all);
		const hits = [];
		for (const scene of (e.scene ? [e.scene] : allScenes())) {
			visibleTraverse(scene, (obj) => {
				if (typeof obj.raycast !== 'function') return;
				if (!includeAll && !(obj.isMesh || obj.isSprite)) return;
				if (cam.layers && obj.layers && typeof obj.layers.test === 'function' && !obj.layers.test(cam.layers)) return;
				const found = [];
				try {
					obj.raycast(raycaster, found);
				} catch (err) {
					try {
						const g = obj.geometry;
						if (g && !g.boundingSphere && typeof g.computeBoundingSphere === 'function') g.computeBoundingSphere();
						if (g && g.boundingSphere) {
							const center = g.boundingSphere.center.clone().applyMatrix4(obj.matrixWorld);
							const radius = g.boundingSphere.radius * obj.matrixWorld.getMaxScaleOnAxis();
							const point = ray.intersectSphere({ center, radius }, new V());
							if (point) found.push({ object: obj, point, distance: ray.origin.distanceTo(point), approx: true });
						}
					} catch (e2) {}
				}
				for (const h of found) hits.push(h);
			});
		}
		hits.sort((a, b) => a.distance - b.distance);
		const seen = new Set();
		const out = [];
		const limit = Math.max(1, Math.min(50, options.limit || 8));
		for (const h of hits) {
			const obj = h.object || {};
			if (seen.has(obj.uuid)) continue;
			seen.add(obj.uuid);
			const item = describe(obj);
			item.point = vecArr(h.point);
			item.distance = round(h.distance);
			if (h.faceIndex !== undefined && h.faceIndex !== null) item.faceIndex = h.faceIndex;
			if (h.instanceId !== undefined) item.instanceId = h.instanceId;
			const mat = Array.isArray(obj.material) ? obj.material[0] : obj.material;
			if (mat && mat.name) item.material = mat.name;
			if (h.approx) item.approx = true;
			out.push(item);
			if (out.length >= limit) break;
		}
		return out;
	};

	const find = (query, opts) => {
		const options = opts || {};
		const q = String(query == null ? '' : query).toLowerCase();
		const e = state.main || state.last;
		const limit = Math.max(1, Math.min(200, options.limit || 50));
		const out = [];
		for (const scene of allScenes()) {
			const walk = (obj) => {
				if (!obj || out.length >= limit) return;
				let match = !q;
				if (!match) {
					const hay = [obj.name, obj.type, obj.uuid];
					if (obj.userData) {
						for (const k of Object.keys(obj.userData).slice(0, 20)) {
							const v = obj.userData[k];
							hay.push(k);
							if (typeof v === 'string' || typeof v === 'number') hay.push(String(v));
						}
					}
					match = hay.some((s) => s && String(s).toLowerCase().includes(q));
				}
				if (match && (options.includeHidden || obj.visible !== false)) {
					try {
						const V = obj.position.constructor;
						obj.updateWorldMatrix && obj.updateWorldMatrix(true, false);
						const item = describe(obj);
						item.visible = obj.visible !== false;
						const pos = new V().setFromMatrixPosition(obj.matrixWorld);
						item.position = vecArr(pos);
						let center = pos;
						const g = obj.geometry;
						if (g) {
							if (!g.boundingSphere && typeof g.computeBoundingSphere === 'function') g.computeBoundingSphere();
							if (g.boundingSphere) {
								center = g.boundingSphere.center.clone().applyMatrix4(obj.matrixWorld);
								item.center = vecArr(center);
								item.radius = round(g.boundingSphere.radius * obj.matrixWorld.getMaxScaleOnAxis());
							}
						}
						if (e && e.camera) item.screen = projectVec(e, center);
						out.push(item);
					} catch (err) {}
				}
				const kids = obj.children || [];
				for (let i = 0; i < kids.length && out.length < limit; i++) walk(kids[i]);
			};
			walk(scene);
		}
		return out;
	};

	const countObjects = (root) => {
		let n = 0;
		const walk = (o) => {
			if (!o || n > 100000) return;
			n++;
			const kids = o.children || [];
			for (let i = 0; i < kids.length; i++) walk(kids[i]);
		};
		walk(root);
		return n;
	};

	const info = () => {
		const e = state.main || state.last;
		const out = {
			version: window.__THREE__ || null,
			ready: Boolean(e),
			frames: state.frames,
			renders: state.renders,
			lastRenderAgoMs: state.at ? Math.round(performance.now() - state.at) : null,
			renderers: state.renderers.map((r) => {
				const rect = canvasRect(r);
				return { canvas: { x: round(rect.left), y: round(rect.top), width: round(rect.width), height: round(rect.height) } };
			}),
			scenes: allScenes().map((s) => ({ uuid: s.uuid, name: s.name || '', children: (s.children || []).length, objects: countObjects(s) })),
		};
		if (e && e.camera) {
			const cam = e.camera;
			const V = Vec(cam);
			cam.updateMatrixWorld();
			const dir = new V(0, 0, -1).transformDirection(cam.matrixWorld);
			const pos = new V().setFromMatrixPosition(cam.matrixWorld);
			out.camera = {
				type: cam.type,
				name: cam.name || '',
				position: vecArr(pos),
				direction: vecArr(dir),
				lookingAt: vecArr(pos.clone().addScaledVector(dir, 10)),
				fov: cam.fov !== undefined ? round(cam.fov) : undefined,
				zoom: cam.zoom !== undefined ? round(cam.zoom) : undefined,
				near: cam.near,
				far: cam.far,
				aspect: cam.aspect !== undefined ? round(cam.aspect) : undefined,
			};
			const rect = canvasRect(e.renderer);
			out.canvas = { x: round(rect.left), y: round(rect.top), width: round(rect.width), height: round(rect.height) };
		}
		return out;
	};

	const project = (point) => {
		const e = ctx();
		return projectVec(e, toVec(Vec(e.camera), point));
	};

	const nextFrame = (n, timeoutMs) => {
		const count = Math.max(1, Math.min(600, n || 1));
		const limit = Math.max(50, Math.min(60000, timeoutMs || 3000));
		const target = state.frames + count;
		return new Promise((resolve) => {
			const w = { target, resolve };
			w.timer = setTimeout(() => {
				state.waiters = state.waiters.filter((x) => x !== w);
				resolve({ frames: state.frames, timeout: true });
			}, limit);
			state.waiters.push(w);
		});
	};

	const api = {
		ready: () => Boolean(state.main || state.last),
		info,
		project,
		pick,
		find,
		nextFrame,
	};
	try {
		Object.defineProperty(window, '__orchestrator3d', { value: api, configurable: true, writable: false, enumerable: false });
	} catch (e) {
		window.__orchestrator3d = api;
	}
})();`
