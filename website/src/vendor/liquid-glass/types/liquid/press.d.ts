import type { Box, Glow } from './gl/renderer';
import { Spring } from './spring';
export declare class Press {
    readonly amount: Spring;
    readonly dx: Spring;
    readonly dy: Spring;
    readonly glow: Spring;
    private gx;
    private gy;
    private sx;
    private sy;
    down: boolean;
    private held;
    private reach;
    private tail;
    private lamp;
    begin(x: number, y: number): void;
    move(x: number, y: number): void;
    end(): void;
    private release;
    douse(): void;
    kick(strength?: number): void;
    step(dt: number): boolean;
    get light(): Glow;
    get energy(): number;
    apply(b: Box, limit?: number): {
        box: Box;
        scale: number;
    };
}
