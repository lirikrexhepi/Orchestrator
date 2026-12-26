import type { Renderer } from './gl/renderer';
export interface Glyph {
    uv: [number, number, number, number];
    w: number;
    h: number;
    cx: number;
    cy: number;
    advance: number;
}
export interface Typeface {
    id: string;
    name: string;
    text: string;
    display: string;
    tracking(size: number): number;
}
export declare const typefaces: Typeface[];
export interface CustomIcon {
    path: string;
    stroke?: number;
}
export declare const customIcons: Record<string, CustomIcon>;
export declare class Atlas {
    private renderer;
    texture?: WebGLTexture;
    version: number;
    private size;
    private scale;
    private x;
    private y;
    private row;
    private glyphs;
    private faces;
    private canvas;
    private ctx;
    private dirty;
    private caps;
    face: Typeface;
    constructor(renderer: Renderer);
    reset(scale: number): void;
    private shelf;
    private store;
    get cap(): number;
    font(size: number, weight: number, italic?: boolean, px?: number): string;
    private raster;
    text(str: string, size: number, weight: number, italic?: boolean): Glyph;
    private place;
    icon(name: string, size: number, weight?: number): Glyph;
    commit(): void;
}
