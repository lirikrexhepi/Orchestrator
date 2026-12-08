import { create } from 'zustand';

export interface ArtifactViewerTarget {
  path?: string;
  dataUrl?: string;
  title?: string;
  projectCwd?: string;
}

interface ArtifactViewerState {
  target: ArtifactViewerTarget | null;
  openArtifact: (target: ArtifactViewerTarget) => void;
  closeArtifact: () => void;
}

export const useArtifactViewerStore = create<ArtifactViewerState>((set) => ({
  target: null,
  openArtifact: (target) => set({ target }),
  closeArtifact: () => set({ target: null }),
}));

export function openArtifact(target: ArtifactViewerTarget): void {
  useArtifactViewerStore.getState().openArtifact(target);
}
