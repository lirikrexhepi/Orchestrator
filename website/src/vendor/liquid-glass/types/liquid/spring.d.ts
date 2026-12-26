export declare const motion: {
    reduced: boolean;
    bounce: number;
    travel: number;
};
export declare class Spring {
    value: number;
    target: number;
    velocity: number;
    response: number;
    damping: number;
    constructor(value?: number, response?: number, damping?: number);
    tune(response: number, damping: number): this;
    to(target: number, velocity?: number): this;
    snap(value: number): this;
    get settled(): boolean;
    step(dt: number): boolean;
}
export declare const lerp: (a: number, b: number, t: number) => number;
export declare const clamp: (v: number, a?: number, b?: number) => number;
export declare const smooth: (a: number, b: number, v: number) => number;
export declare function rubberband(offset: number, dimension: number, c?: number): number;
export declare function project(velocity: number, rate?: number): number;
export declare class VelocityTracker {
    private samples;
    reset(): void;
    add(t: number, x: number, y: number): void;
    get(now: number): [number, number];
}
export declare class Scroll {
    value: number;
    max: number;
    velocity: number;
    dragging: boolean;
    private origin;
    private bounce;
    private bouncing;
    begin(): void;
    drag(delta: number, viewport: number): void;
    end(velocity: number): void;
    wheel(delta: number): void;
    step(dt: number): boolean;
}
