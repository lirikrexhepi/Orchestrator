import type { Box, Material, RGBA } from './gl/renderer';
import { colors } from './materials';
import { Spring } from './spring';
import { type Node, type Painter, type Stage } from './stage';
export declare class Lens {
    rest: {
        w: number;
        h: number;
    };
    raised: {
        w: number;
        h: number;
    };
    readonly lift: Spring;
    readonly clear: Spring;
    readonly pos: Spring;
    readonly stretch: Spring;
    shift: number;
    bulge: number;
    private last;
    private from;
    private flow;
    constructor(x: number, rest: {
        w: number;
        h: number;
    }, raised: {
        w: number;
        h: number;
    });
    place(x: number): void;
    raise(): void;
    lower(): void;
    track(x: number): void;
    release(x: number, velocity?: number): void;
    flick(x: number, speed: number): void;
    get still(): boolean;
    step(dt: number): boolean;
    strain: number;
    box(y: number): Box;
    material(stage: Stage, shade: RGBA, fill: RGBA): Material;
}
export declare class Toggle implements Node {
    private options;
    x: number;
    y: number;
    readonly width = 64.4;
    readonly height = 28;
    private lens;
    private tint;
    private hit;
    private start;
    private moved;
    private down;
    private side;
    private release;
    private rest;
    constructor(stage: Stage, options: {
        label: string;
        value: () => boolean;
        onChange(v: boolean): void;
        color?: keyof typeof colors;
    });
    private goal;
    update(dt: number): boolean;
    draw(p: Painter, x?: number, y?: number, enabled?: boolean): void;
    hide(): void;
    dispose(): void;
}
export declare class Slider implements Node {
    private options;
    x: number;
    y: number;
    width: number;
    private lens;
    private over;
    private hit;
    private grab;
    private down;
    private rest;
    constructor(stage: Stage, options: {
        label: string;
        value: () => number;
        onChange(v: number): void;
        color?: keyof typeof colors;
        format?: (v: number) => string;
    });
    private get reach();
    private at;
    private drag;
    update(dt: number): boolean;
    draw(p: Painter, x?: number, y?: number, enabled?: boolean): void;
    hide(): void;
    dispose(): void;
}
export interface SelectorItem {
    id: string;
    label: string;
    icon?: string;
}
export declare class Selector implements Node {
    private stage;
    private options;
    x: number;
    y: number;
    w: number;
    h: number;
    pad: number;
    private lens;
    private hits;
    private tracker;
    private down;
    private grab;
    private travelled;
    private startX;
    readonly bar: Spring;
    private rest;
    constructor(stage: Stage, options: {
        label: string;
        items: SelectorItem[];
        value: () => string;
        onChange(id: string): void;
        kind: 'segmented' | 'tabs';
    });
    private get step();
    private at;
    get index(): number;
    get spot(): number;
    layout(w: number, h: number, pad: number): void;
    private choose;
    private begin;
    private limit;
    private move;
    private end;
    update(dt: number): boolean;
    draw(p: Painter, x?: number, y?: number, enabled?: boolean): void;
    hide(): void;
    dispose(): void;
}
export declare class Stepper implements Node {
    private options;
    x: number;
    y: number;
    private flash;
    private hits;
    private timer;
    private rest;
    constructor(stage: Stage, options: {
        label: string;
        value: () => number;
        min: number;
        max: number;
        onChange(v: number): void;
    });
    update(dt: number): boolean;
    draw(p: Painter, x?: number, y?: number, enabled?: boolean): void;
    hide(): void;
    dispose(): void;
}
