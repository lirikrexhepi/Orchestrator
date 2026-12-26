import type { Box } from './gl/renderer';
import { Spring } from './spring';
export interface Flow {
    response: number;
    damping: number;
    size?: {
        response: number;
        damping: number;
    };
    height?: {
        response: number;
        damping: number;
    };
}
export declare class Blob {
    readonly x: Spring;
    readonly y: Spring;
    readonly w: Spring;
    readonly h: Spring;
    readonly radius: Spring;
    readonly swell: Spring;
    readonly springs: readonly Spring[];
    private goal;
    dying: boolean;
    fresh: boolean;
    mate?: Blob;
    private charge;
    flexed?: {
        box: Box;
        scale: number;
    };
    delay: number;
    energy: number;
    constructor(b: Box);
    snap(b: Box): void;
    flow(b: Box, f: Flow): void;
    pulse(strength?: number): void;
    carry(dt: number, share: number): void;
    step(dt: number): boolean;
    get moving(): boolean;
    get speed(): number;
    get target(): Box;
    get box(): Box;
}
