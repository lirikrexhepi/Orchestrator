import { type ButtonHTMLAttributes, type CSSProperties, type ElementType, type HTMLAttributes, type ReactNode, type RefObject } from 'react';
import { GlassLayer, squircle, type Backdrop, type PaneOptions, type Tuning } from '../dom/index';
interface Glassy {
    layer: GlassLayer | null;
    dark: boolean;
}
export { squircle };
export declare const useGlass: () => Glassy;
export interface GlassProviderProps {
    dark?: boolean;
    backdrop: Backdrop;
    tuning?: Partial<Tuning>;
    disabled?: boolean;
    className?: string;
    style?: CSSProperties;
    children?: ReactNode;
}
export declare function GlassProvider({ dark, backdrop, tuning, disabled, className, style, children }: GlassProviderProps): import("react").JSX.Element;
export declare function usePane(ref: RefObject<HTMLElement | null>, options: PaneOptions | null): boolean;
export interface GlassProps extends HTMLAttributes<HTMLElement>, PaneOptions {
    as?: ElementType;
    surface?: 'lens' | 'frost';
    size?: 'small' | 'large';
    type?: ButtonHTMLAttributes<HTMLButtonElement>['type'];
    disabled?: boolean;
    href?: string;
    target?: string;
    rel?: string;
}
export declare const Glass: import("react").ForwardRefExoticComponent<GlassProps & import("react").RefAttributes<HTMLElement>>;
export interface GlassSwitchProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'onChange' | 'value'> {
    checked: boolean;
    onChange(checked: boolean): void;
    width?: number;
    height?: number;
    inset?: number;
    color?: string;
}
export declare const GlassSwitch: import("react").ForwardRefExoticComponent<GlassSwitchProps & import("react").RefAttributes<HTMLButtonElement>>;
export interface GlassSegmentsProps extends HTMLAttributes<HTMLDivElement> {
    active: string | number | null;
    axis?: 'x' | 'y';
    onPick?(value: string): void;
    thumbClassName?: string;
    thumbStyle?: CSSProperties;
}
export declare const GlassSegments: import("react").ForwardRefExoticComponent<GlassSegmentsProps & import("react").RefAttributes<HTMLDivElement>>;
export interface GlassMorphProps extends HTMLAttributes<HTMLDivElement> {
    open: boolean;
    radius: number;
    trigger?: RefObject<HTMLElement | null>;
    origin?: [x: number, y: number];
    keepTrigger?: boolean;
    size?: 'small' | 'large';
    bodyClassName?: string;
    bodyStyle?: CSSProperties;
    onClosed?(): void;
}
export declare const GlassMorph: import("react").ForwardRefExoticComponent<GlassMorphProps & import("react").RefAttributes<HTMLDivElement>>;
