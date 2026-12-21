import { useEffect } from 'react';
import { GetChatDefaults } from '../../../wailsjs/go/main/App';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { toChatDefaults } from './chatDefaults';
import { useOrchestratorStore } from './useOrchestratorStore';

let latestRequest = 0;

export async function refreshChatDefaults(): Promise<void> {
  const request = ++latestRequest;
  try {
    const raw = await GetChatDefaults();
    if (request !== latestRequest) return;
    useOrchestratorStore.getState().applyChatDefaults(toChatDefaults(raw));
  } catch (cause) {
    console.warn('Failed to load chat defaults', cause);
  }
}

export function useChatDefaults(activeProjectPath: string): void {
  useEffect(() => {
    void refreshChatDefaults();
  }, [activeProjectPath]);

  useEffect(() => {
    const offProjects = EventsOn('projects:changed', () => void refreshChatDefaults());
    const offProviders = EventsOn('providers:changed', () => void refreshChatDefaults());
    return () => {
      offProjects();
      offProviders();
    };
  }, []);
}
