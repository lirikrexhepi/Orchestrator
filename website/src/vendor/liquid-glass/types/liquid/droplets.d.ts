import type { Material } from './gl/renderer';
import { type Node, type Painter, type Stage } from './stage';
export interface Droplet {
    id: string;
    label: string;
    x: number;
    y: number;
    w: number;
    h: number;
    r?: number;
}
export declare class Droplets implements Node {
    private stage;
    private options;
    bounds: {
        left: number;
        top: number;
        right: number;
        bottom: number;
    };
    private bodies;
    constructor(stage: Stage, options: {
        smooth: () => number;
        material: () => Material;
        z?: number;
    });
    add(d: Droplet): this;
    scale(k: number): void;
    move(id: string, x: number, y: number, snap?: boolean): void;
    update(dt: number): boolean;
    draw(p: Painter): void;
    hide(): void;
}
