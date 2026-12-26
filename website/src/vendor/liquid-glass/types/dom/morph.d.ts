export interface MorphParts {
    panel: HTMLElement;
    skin: HTMLElement;
    body: HTMLElement;
    trigger?: HTMLElement | null;
}
export interface MorphOptions {
    radius: number;
    origin?: [x: number, y: number];
    keepTrigger?: boolean;
    settled?(open: boolean): void;
}
export declare class Morph {
    private parts;
    private options;
    private progress;
    private x;
    private y;
    private w;
    private h;
    private from;
    private to;
    private round;
    private opened;
    private hid;
    constructor(parts: MorphParts, options: MorphOptions);
    private measure;
    open(): void;
    close(): void;
    resize(): void;
    private snap;
    private step;
    private draw;
    private rest;
    private reveal;
    dispose(): void;
}
