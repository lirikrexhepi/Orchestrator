import { useCallback, useEffect, useMemo, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import {
  hasLinkedPeers,
  resolveInitialHostId,
  type DeviceProject,
  type DeviceView,
  type RemoteThreadSummary,
} from './deviceRouting';
import { peerApp } from './peerBindings';
import { useOrchestratorStore } from './useOrchestratorStore';

export interface DevicesState {
  devices: DeviceView[];
  self: DeviceView | null;
  peers: DeviceView[];
  onlinePeers: DeviceView[];
  hasPeers: boolean;
  selectedHostId: string; // "" = this device
  selectedDevice: DeviceView | null;
  remoteProjects: DeviceProject[];
  selectedRemoteProject: DeviceProject | null;
  remoteThreads: RemoteThreadSummary[];
  selectHost: (hostId: string) => void;
  selectRemoteProject: (project: DeviceProject | null) => void;
  refresh: () => Promise<void>;
  refreshRemoteThreads: () => Promise<void>;
  addRemoteProject: (hostId: string, path: string) => Promise<DeviceProject | null>;
}

export function useDevices(): DevicesState {
  const [devices, setDevices] = useState<DeviceView[]>([]);
  const [selectedHostId, setSelectedHostId] = useState<string>('');
  const [remoteProjects, setRemoteProjects] = useState<DeviceProject[]>([]);
  const [selectedRemoteProject, setSelectedRemoteProject] = useState<DeviceProject | null>(null);
  const [remoteThreads, setRemoteThreads] = useState<RemoteThreadSummary[]>([]);
  const setStoreActiveHost = useOrchestratorStore((s) => s.setActiveHost);
  const localProviderCount = useOrchestratorStore((s) => {
    const localCache = s.hostCaches[''];
    return localCache ? localCache.providers.length : s.activeHostId === '' ? s.providers.length : 0;
  });

  const refresh = useCallback(async () => {
    const fn = peerApp().ListDevices;
    if (!fn) return;
    try {
      const list = (await fn()) ?? [];
      setDevices(list);
    } catch {
      // Keep last known view on transient error
    }
  }, []);

  const refreshRemoteThreads = useCallback(async () => {
    const fn = peerApp().ListRemoteThreads;
    if (!fn) return;
    try {
      const list = (await fn('')) ?? [];
      setRemoteThreads(list);
    } catch {
      // Ignore offline errors
    }
  }, []);

  useEffect(() => {
    void refresh();
    const off = EventsOn('devices:changed', () => {
      void refresh();
    });
    return () => {
      if (typeof off === 'function') off();
    };
  }, [refresh]);

  // Auto-select an online peer only on thin laptops with 0 ready local providers.
  useEffect(() => {
    if (!hasLinkedPeers(devices)) {
      if (selectedHostId) {
        setSelectedHostId('');
        void setStoreActiveHost('');
      }
      return;
    }
    const next = resolveInitialHostId(devices, localProviderCount, selectedHostId);
    if (next !== selectedHostId) {
      setSelectedHostId(next);
      void setStoreActiveHost(next);
    }
  }, [devices, localProviderCount, selectedHostId, setStoreActiveHost]);

  // Keep remote project list & remote threads fresh when a peer is selected or comes online.
  useEffect(() => {
    if (!selectedHostId) {
      setRemoteProjects([]);
      setSelectedRemoteProject(null);
      return;
    }
    const fn = peerApp().ListProjectsForHost;
    if (!fn) return;
    let alive = true;
    fn(selectedHostId)
      .then((list) => {
        if (!alive) return;
        const arr = list ?? [];
        setRemoteProjects(arr);
        setSelectedRemoteProject((prev) =>
          prev && arr.some((p) => p.id === prev.id || p.path === prev.path)
            ? arr.find((p) => p.id === prev.id || p.path === prev.path) ?? prev
            : arr[0] ?? null,
        );
      })
      .catch(() => {
        if (alive) setRemoteProjects([]);
      });
    return () => {
      alive = false;
    };
  }, [selectedHostId, devices]);

  useEffect(() => {
    if (!hasLinkedPeers(devices)) {
      setRemoteThreads([]);
      return;
    }
    void refreshRemoteThreads();
  }, [devices, refreshRemoteThreads]);

  const selectHost = useCallback(
    (hostId: string) => {
      if (hostId) {
        const target = devices.find((d) => d.id === hostId);
        // Never allow selecting an offline peer
        if (target && !target.isSelf && !target.online) return;
      }
      setSelectedHostId(hostId);
      setSelectedRemoteProject(null);
      void setStoreActiveHost(hostId);
    },
    [devices, setStoreActiveHost],
  );

  const addRemoteProject = useCallback(async (hostId: string, path: string): Promise<DeviceProject | null> => {
    const fn = peerApp().AddRemoteProject;
    if (!fn) return null;
    try {
      const added = await fn(hostId, path);
      setRemoteProjects((prev) => {
        const exists = prev.some((p) => p.id === added.id || p.path === added.path);
        return exists ? prev : [added, ...prev];
      });
      setSelectedRemoteProject(added);
      return added;
    } catch {
      return null;
    }
  }, []);

  const self = useMemo(() => devices.find((d) => d.isSelf) ?? null, [devices]);
  const peers = useMemo(() => devices.filter((d) => !d.isSelf), [devices]);
  const onlinePeers = useMemo(() => peers.filter((d) => d.online), [peers]);
  const selectedDevice = useMemo(
    () => (selectedHostId ? devices.find((d) => d.id === selectedHostId) ?? null : self),
    [devices, selectedHostId, self],
  );

  return useMemo(
    () => ({
      devices,
      self,
      peers,
      onlinePeers,
      hasPeers: peers.length > 0,
      selectedHostId,
      selectedDevice,
      remoteProjects,
      selectedRemoteProject,
      remoteThreads,
      selectHost,
      selectRemoteProject: setSelectedRemoteProject,
      refresh,
      refreshRemoteThreads,
      addRemoteProject,
    }),
    [
      devices,
      self,
      peers,
      onlinePeers,
      selectedHostId,
      selectedDevice,
      remoteProjects,
      selectedRemoteProject,
      remoteThreads,
      selectHost,
      refresh,
      refreshRemoteThreads,
      addRemoteProject,
    ],
  );
}
