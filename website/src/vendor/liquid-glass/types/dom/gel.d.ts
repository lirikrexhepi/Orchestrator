import { Press } from '../liquid/press';
export interface Pose {
    x: number;
    y: number;
    w: number;
    h: number;
}
export declare const gelOf: (el: HTMLElement) => Gel | undefined;
export declare function onGel(watch: (el: HTMLElement) => void): () => undefined;
export declare class Gel {
    readonly el: HTMLElement;
    readonly press: Press;
    pose: Pose;
    private rest;
    private centre;
    private strength;
    private lit;
    private split;
    private light;
    private drag;
    constructor(el: HTMLElement);
    private measure;
    begin(x: number, y: number): void;
    move(x: number, y: number): void;
    end(): void;
    kick(strength?: number): void;
    private run;
    private place;
    private step;
    private shine;
    halt(): void;
}
export declare function installGels(root?: Document): () => void;
