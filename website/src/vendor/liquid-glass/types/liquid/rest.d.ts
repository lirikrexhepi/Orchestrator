import type { Painter, Stage } from './stage';
export declare class Rest {
    private stage;
    private calm;
    private seen;
    private turn;
    private tapes;
    private recorded;
    private recording;
    private pose;
    private next;
    constructor(stage: Stage);
    get fresh(): boolean;
    get asleep(): boolean;
    disturb(): void;
    begin(): void;
    note(active: boolean): void;
    replay(p: Painter, x: number, y: number, on?: boolean): boolean;
    close(p: Painter): void;
}
