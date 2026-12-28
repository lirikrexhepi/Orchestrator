export type ShowcaseBackgroundId =
  | 'night-dune'
  | 'dune'
  | 'silk'
  | 'twilight'
  | 'canyon'
  | 'sierra'
  | 'studio'
  | 'obsidian'
  | 'light';

export type ShowcaseFrameStyle = 'macos' | 'macos-light' | 'minimal' | 'none';

export type ShowcaseQuality = 'compact' | 'balanced' | 'high';

export interface ShowcaseOptions {
  background: ShowcaseBackgroundId;
  frame: ShowcaseFrameStyle;
  zoom: boolean;
  zoomScale: number;
  cursor: boolean;
  trimDeadTime: boolean;
  fps: number;
  width: number;
  height: number;
  quality?: ShowcaseQuality;
  title?: string;
  subtitle?: string;
  captions?: boolean;
}

export interface RecordedFrame {
  index: number;
  file: string;
  timeMs: number;
  url: string;
  title?: string;
  width: number;
  height: number;
}

export interface RecordedAction {
  kind: string;
  timeMs: number;
  x?: number;
  y?: number;
  toX?: number;
  toY?: number;
  width?: number;
  height?: number;
  button?: string;
  label?: string;
  url?: string;
  durationMs?: number;
}

export interface ShowcaseManifest {
  jobId: string;
  recordingId: string;
  tabId: string;
  frameBaseUrl: string;
  options: ShowcaseOptions;
  rawDurationMs: number;
  frames: RecordedFrame[];
  actions: RecordedAction[];
}

export interface TimeSegment {
  rawStartMs: number;
  rawEndMs: number;
  outStartMs: number;
  outEndMs: number;
  speed: number;
}

export interface ZoomKeyframe {
  contentMs: number;
  scale: number;
  focusX: number;
  focusY: number;
}

export interface ZoomRegion {
  startMs: number;
  endMs: number;
  enterMs: number;
  exitMs: number;
  keyframes: ZoomKeyframe[];
}

export interface CameraState {
  scale: number;
  focusX: number;
  focusY: number;
}

export interface CursorWaypoint {
  contentMs: number;
  x: number;
  y: number;
  pressed: boolean;
  clickStartMs?: number;
  drag?: boolean;
}

export interface ClickRipple {
  x: number;
  y: number;
  progress: number;
  opacity: number;
}

export interface CursorState {
  visible: boolean;
  x: number;
  y: number;
  scale: number;
  opacity: number;
  tiltRad: number;
  ripples: ClickRipple[];
}

export interface UrlChangeEvent {
  contentMs: number;
  url: string;
}

export interface UrlChangeState {
  url: string;
  opacity: number;
  slideY: number;
  highlight: number;
}

export interface CaptionState {
  text: string;
  opacity: number;
}

export interface ShowcaseSampleState {
  outMs: number;
  contentMs: number;
  inIntro: boolean;
  introOpacity: number;
  introScale: number;
  contentOpacity: number;
  frame: RecordedFrame;
  camera: CameraState;
  cursor: CursorState;
  caption: CaptionState | null;
  urlChange: UrlChangeState | null;
}

export interface ShowcaseRenderRequest {
  jobId: string;
  manifestUrl: string;
  resultUrl: string;
  errorUrl: string;
}
