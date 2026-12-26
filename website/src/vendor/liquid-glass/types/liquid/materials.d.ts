import type { Material, RGBA } from './gl/renderer';
export type GlassStyle = 'clear' | 'regular' | 'tinted';
export type GlassKind = 'regular' | 'clear' | 'panel' | 'lens' | 'prominent';
export interface Tuning {
    refraction: number;
    depth: number;
    frost: number;
    dispersion: number;
    light: number;
    glow: number;
}
export declare const lensMaterial: Material;
export declare function mixColor(a: RGBA, b: RGBA, t: number): RGBA;
export declare function mixMaterial(a: Material, b: Material, t: number): Material;
export declare function resolveMaterial(kind: GlassKind, dark: number, style: GlassStyle, tuning: Tuning, tint?: RGBA): Material;
export declare const colors: {
    blue: [RGBA, RGBA];
    green: [RGBA, RGBA];
    red: [RGBA, RGBA];
    orange: [RGBA, RGBA];
    yellow: [RGBA, RGBA];
    pink: [RGBA, RGBA];
    purple: [RGBA, RGBA];
    indigo: [RGBA, RGBA];
    teal: [RGBA, RGBA];
};
export type ColorName = keyof typeof colors;
export declare const alpha: (c: RGBA, a: number) => RGBA;
export declare const white: RGBA;
export declare const black: RGBA;
