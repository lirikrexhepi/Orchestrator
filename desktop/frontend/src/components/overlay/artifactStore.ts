import { create } from 'zustand';

export interface ArtifactViewerTarget {
  path?: string;
  dataUrl?: string;
  title?: string;
  projectCwd?: string;
}

interface ArtifactViewerState {
  target: ArtifactViewerTarget | null;
  splitRatio: number;
  openArtifact: (target: ArtifactViewerTarget) => void;
  closeArtifact: () => void;
  setSplitRatio: (ratio: number) => void;
}

export const useArtifactViewerStore = create<ArtifactViewerState>((set) => ({
  target: null,
  splitRatio: 0.48,
  openArtifact: (target) => set({ target }),
  closeArtifact: () => set({ target: null }),
  setSplitRatio: (ratio) => set({ splitRatio: Math.max(0.28, Math.min(0.72, ratio)) }),
}));

export function openArtifact(target: ArtifactViewerTarget): void {
  useArtifactViewerStore.getState().openArtifact(target);
}
