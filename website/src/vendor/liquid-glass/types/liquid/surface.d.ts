import { type Flow } from './blob';
import type { Box, RGBA } from './gl/renderer';
import { type GlassKind } from './materials';
import { Spring } from './spring';
import { type Node, type Painter, type Stage } from './stage';
export interface Part {
    x: number;
    y: number;
    w: number;
    h: number;
    r?: number;
    from?: string;
    into?: string;
    delay?: number;
}
export interface Frame {
    x: number;
    y: number;
    w: number;
    h: number;
}
export interface HitSpec extends Frame {
    id: string;
    label: string;
    r?: number;
    role?: string;
    slide?: boolean;
    quiet?: boolean;
    aria?: Record<string, string | number | boolean>;
    onTap?(): void;
    onHold?(): void;
    onDrag?(x: number, y: number, phase: 'start' | 'move' | 'end'): void;
    onKey?(key: string): boolean | void;
}
export interface ViewContext {
    w: number;
    h: number;
    frame: Frame;
    hot: string | null;
    presence: number;
    press: number;
    dark: number;
    place(el: HTMLElement, f: Frame): void;
}
export interface View {
    part: string;
    frame?: Frame;
    delay?: number;
    hits?: HitSpec[];
    draw(p: Painter, v: ViewContext): void;
}
export interface State {
    parts: Record<string, Part>;
    views?: Record<string, View>;
    kind?: GlassKind;
    tint?: RGBA;
    ink?: RGBA;
    spacing?: number;
    goo?: number;
    flow?: Flow;
    elevated?: boolean;
    scrim?: number;
    dismiss?: string;
    flex?: number;
}
export interface SurfaceOptions {
    states: Record<string, (s: Surface) => State>;
    initial: string;
    z?: number;
    children?: Node[];
    adaptive?: boolean;
    follow?: () => Surface;
    live?: boolean;
    onChange?(state: string, previous: string): void;
}
export declare class Surface implements Node {
    readonly stage: Stage;
    private options;
    x: number;
    y: number;
    z: number;
    visible: boolean;
    state: string;
    readonly scheme: Spring;
    private calm;
    readonly children: Node[];
    private parts;
    private views;
    private hits;
    private presses;
    private goo;
    private scrim;
    private blend;
    private spacing;
    private origin?;
    private material?;
    private raised;
    private spec;
    private first;
    private snapNext;
    private turned;
    private hold;
    private stamp;
    private hot;
    private held;
    private dragged;
    private refocus;
    private at;
    private timer;
    private active;
    private veil?;
    private schemeKnown;
    private rest;
    private busy;
    private goal?;
    private px;
    private py;
    private elements;
    constructor(stage: Stage, options: SurfaceOptions);
    private escape;
    define(name: string, state: (s: Surface) => State): this;
    go(state: string): void;
    settle(): void;
    kick(part?: string, strength?: number): void;
    toLocal(x: number, y: number): {
        x: number;
        y: number;
    };
    get level(): number;
    get lifted(): boolean;
    get settled(): boolean;
    box(part: string): Box | undefined;
    private press;
    private nearest;
    private static seed;
    update(dt: number, now: number): boolean;
    private lastParts;
    private pickScheme;
    private quiet;
    draw(p: Painter): void;
    private view;
    hide(): void;
    private minSide;
    private placeElement;
    private placeHit;
    private createHit;
    private rove;
    private find;
    private idOf;
    private down;
    private move;
    private up;
    dispose(): void;
}
export declare const tone: (dark: number, light: RGBA, night: RGBA) => RGBA;
