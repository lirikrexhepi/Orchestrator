import { Atlas, type Typeface } from './atlas';
import { Renderer, type Box, type GlassNode, type RGBA } from './gl/renderer';
import { type ColorName, type GlassStyle, type Tuning } from './materials';
import { Spring } from './spring';
export interface Node {
    update(dt: number, now: number): boolean;
    draw(p: Painter): void;
    visible?: boolean;
    hide?(): void;
    dispose?(): void;
}
interface Transform {
    x: number;
    y: number;
    s: number;
    alpha: number;
    blur: number;
    z: number;
    clip?: Box;
    ink: RGBA;
}
export interface TextOptions {
    size?: number;
    weight?: number;
    color?: RGBA;
    align?: 'left' | 'center' | 'right';
    alpha?: number;
    italic?: boolean;
    reveal?: Box;
    color2?: RGBA;
    vibrancy?: number;
    baseline?: boolean;
}
export interface IconOptions {
    size?: number;
    color?: RGBA;
    alpha?: number;
    rotate?: number;
    scale?: number;
    weight?: number;
    reveal?: Box;
    color2?: RGBA;
    vibrancy?: number;
}
export declare class Painter {
    readonly stage: Stage;
    readonly renderer: Renderer;
    readonly atlas: Atlas;
    private depth;
    private stack;
    t: Transform;
    private rgba;
    private rgba2;
    private clip;
    private prim;
    private boxes;
    private slab;
    constructor(stage: Stage, renderer: Renderer, atlas: Atlas);
    push(t: Partial<Transform>): void;
    pop(): void;
    box(b: Box, out?: Box): Box;
    private color;
    private stamp;
    rect(b: Box, color: RGBA, o?: {
        color2?: RGBA;
        clip?: Box;
        alpha?: number;
    }): void;
    shadow(b: Box, color: RGBA, radius: number): void;
    image(texture: WebGLTexture, b: Box, uv?: [number, number, number, number], tint?: RGBA): void;
    ring(x: number, y: number, radius: number, thickness: number, progress: number, color: RGBA): void;
    text(str: string, x: number, y: number, o?: TextOptions): number;
    icon(name: string, x: number, y: number, o?: IconOptions): void;
    private glyph;
    glass(node: GlassNode, z?: number): void;
    ink(dark: number): RGBA;
    accent(name: ColorName, dark?: number): RGBA;
    vivid(name: ColorName, dark?: number): RGBA;
    secondary(a?: number): RGBA;
}
export interface HitOptions {
    label: string;
    role?: string;
    z?: number;
    onDown?(x: number, y: number, e: PointerEvent): void;
    onMove?(x: number, y: number, e: PointerEvent): void;
    onUp?(x: number, y: number, e: PointerEvent, cancelled: boolean): void;
    onKey?(key: string): boolean | void;
    onTap?(): void;
}
export declare class Hit {
    private stage;
    readonly el: HTMLElement;
    private shown;
    private attrs;
    private name;
    private level;
    private at;
    options: HitOptions;
    constructor(stage: Stage, options: HitOptions);
    aria(values: Record<string, string | number | boolean>): void;
    label(text: string): void;
    stack(z: number): void;
    hide(): boolean;
    place(x: number, y: number, w: number, h: number, r: number, visible?: boolean): void;
    dispose(): void;
}
export interface StageOptions {
    host?: HTMLElement;
    tilt?: boolean;
    restored?(): void;
    unit?(width: number, height: number): number;
    layout?(width: number, height: number): void;
    frame(p: Painter, dt: number, now: number): boolean;
}
export declare class Stage {
    readonly canvas: HTMLCanvasElement;
    readonly overlay: HTMLElement;
    private options;
    renderer: Renderer;
    atlas: Atlas;
    painter: Painter;
    readonly dark: Spring;
    style: GlassStyle;
    tuning: Tuning;
    width: number;
    height: number;
    unit: number;
    frames: number;
    speed: number;
    paused: boolean;
    cost: number;
    private raf;
    private last;
    private awake;
    private light;
    private touch;
    private timer;
    private due;
    private probed;
    private inked;
    private lost;
    private off;
    private watcher?;
    epoch: number;
    constructor(canvas: HTMLCanvasElement, overlay: HTMLElement, options: StageOptions);
    private build;
    private revive;
    private follow;
    dispose(): void;
    setDark(on: boolean): void;
    setTypeface(face: Typeface): void;
    setTouch(x: number, y: number, on: boolean): void;
    resize(): void;
    wake(): void;
    stir(): void;
    later(ms: number): void;
    private run;
    advance(ms: number, step?: number): void;
    private tick;
    private render;
}
export {};
