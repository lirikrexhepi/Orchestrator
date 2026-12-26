import type { RGBA } from './gl/renderer';
import { type ColorName, type GlassKind } from './materials';
import type { Painter, Stage } from './stage';
import { type SelectorItem } from './controls';
import { Surface } from './surface';
export type Dynamic<T> = T | (() => T);
export interface ButtonOptions {
    label: string;
    title?: Dynamic<string>;
    icon?: Dynamic<string>;
    width?: Dynamic<number>;
    height?: number;
    kind?: GlassKind;
    tint?: Dynamic<RGBA | undefined>;
    ink?: Dynamic<RGBA | undefined>;
    iconSize?: number;
    weight?: number;
    size?: number;
    z?: number;
    pressed?: () => boolean;
    follow?: () => Surface;
    onTap(): void;
}
export declare function label(p: Painter, x: number, y: number, o: {
    title?: string;
    icon?: string;
    iconSize?: number;
    size?: number;
    weight?: number;
    color?: RGBA;
    gap?: number;
}): void;
export declare function button(stage: Stage, o: ButtonOptions): Surface;
export interface ToolItem {
    id: string;
    label: string;
    icon: Dynamic<string>;
    active?: () => boolean;
    color?: ColorName;
    onTap(): void;
}
export declare function toolbar(stage: Stage, items: ToolItem[], o?: {
    z?: number;
    kind?: GlassKind;
    cell?: number;
    height?: number;
}): Surface;
export interface MenuItem {
    id: string;
    title: string;
    icon?: string;
    checked?: boolean;
    destructive?: boolean;
    section?: boolean;
    onTap(): void;
}
export interface MenuOptions {
    label: string;
    icon?: Dynamic<string>;
    title?: string;
    width?: number;
    height?: number;
    menuWidth?: number;
    anchor?: 'left' | 'right' | 'center';
    grow?: 'down' | 'up';
    items: () => MenuItem[];
    z?: number;
}
export declare function menu(stage: Stage, o: MenuOptions): Surface;
export interface ActionItem {
    id: string;
    label: string;
    icon: Dynamic<string>;
    onTap(): void;
    stay?: boolean;
}
export declare function actions(stage: Stage, o: {
    label: string;
    icon?: string;
    items: ActionItem[];
    size?: number;
    gap?: number;
    direction?: 'up' | 'down' | 'left' | 'right';
    centered?: boolean;
    z?: number;
}): Surface;
export declare function quantity(stage: Stage, o: {
    title: string;
    icon?: string;
    value: () => number;
    onChange(v: number): void;
    max?: number;
    z?: number;
}): Surface;
export interface ConfirmOptions {
    label: string;
    title?: string;
    icon?: string;
    width?: number;
    height?: number;
    heading: string;
    message: string[];
    confirm: string;
    destructive?: boolean;
    onConfirm(): void;
    z?: number;
}
export declare function confirm(stage: Stage, o: ConfirmOptions): Surface;
export interface SheetAction {
    id: string;
    title: string;
    destructive?: boolean;
    onTap(): void;
}
export interface SheetOptions {
    label: string;
    icon?: string;
    title?: string;
    width?: number;
    height?: number;
    message: string[];
    actions: SheetAction[];
    sheetWidth?: number;
    anchor?: 'left' | 'right' | 'center';
    z?: number;
}
export declare function actionSheet(stage: Stage, o: SheetOptions): Surface;
export declare function download(stage: Stage, o?: {
    z?: number;
    seconds?: number;
    onOpen?(): void;
}): Surface;
export interface Level {
    value: () => number;
    onChange(v: number): void;
}
export declare function volume(stage: Stage, o: Level & {
    z?: number;
    label?: string;
    icon?: (v: number) => string;
    width?: number;
}): Surface;
export interface Track {
    title: string;
    artist: string;
    duration: number;
    art: () => WebGLTexture | undefined;
    uv: [number, number, number, number];
}
export interface Playback {
    playing: boolean;
    time: number;
    index: number;
}
export declare function player(stage: Stage, o: {
    tracks: Track[];
    state: Playback;
    z?: number;
    width?: () => number;
    grow?: 'up' | 'down' | 'center';
    style?: 'bar' | 'module';
    size?: number;
    onToggle?(): void;
}): Surface;
export interface SearchResult {
    id: string;
    title: string;
    subtitle: string;
    icon: string;
    onTap(): void;
}
export declare function tabs(stage: Stage, o: {
    items: SelectorItem[];
    value: () => string;
    onChange(id: string): void;
    search(query: string): SearchResult[];
    z?: number;
}): Surface;
