import type { Box, Material, RGBA } from '../liquid/gl/renderer';
import { type GlassKind, type Tuning } from '../liquid/materials';
import { Stage } from '../liquid/stage';
export interface Backdrop {
    image?: string | null;
    color: RGBA;
    strength?: number | [top: number, bottom: number];
}
export interface PaneOptions {
    radius?: number;
    kind?: GlassKind;
    tint?: RGBA;
    tone?: Partial<Material>;
    opacity?: number;
    group?: string;
    blend?: number;
}
export interface LayerOptions {
    dark?: boolean;
    backdrop: Backdrop;
    tilt?: boolean;
    tuning?: Partial<Tuning>;
}
interface Seat {
    box: Box;
    alpha: number;
}
export declare class Pane {
    private layer;
    readonly el: HTMLElement;
    options: PaneOptions;
    seat: Seat;
    chain: HTMLElement[];
    constructor(layer: GlassLayer, el: HTMLElement, options: PaneOptions);
    update(options: PaneOptions): void;
    remove(): void;
}
export declare class GlassLayer {
    readonly host: HTMLElement;
    readonly stage: Stage;
    readonly canvas: HTMLCanvasElement;
    private panes;
    private backdrop;
    private image;
    private wanted;
    private until;
    private quiet;
    private born;
    private shown;
    private origin;
    private off;
    private sizes;
    private styles;
    private gone;
    private tones;
    private owned;
    private unwatch;
    onReady?: () => void;
    constructor(host: HTMLElement, options: LayerOptions);
    setDark(on: boolean): void;
    setBackdrop(backdrop: Backdrop): void;
    private load;
    private reload;
    add(el: HTMLElement, options: PaneOptions): Pane;
    drop(pane: Pane): void;
    private observe;
    follow(ms?: number): void;
    private sit;
    private material;
    private paint;
    private frame;
    private slab;
    dispose(): void;
}
export {};
