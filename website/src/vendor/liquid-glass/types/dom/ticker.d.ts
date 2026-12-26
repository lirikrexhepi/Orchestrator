type Step = (dt: number) => boolean;
export declare function animate(job: Step): void;
export declare function halt(job: Step): void;
export {};
