import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { motion, AnimatePresence } from 'motion/react';
import { Check, ChevronLeft, MaterialIcon, Plus, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { useTheme } from '../../themes';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';
import { APP_CATALOG, APP_CATEGORIES, AppCategory, CatalogApp, findMatchingInstalledServers } from './appCatalog';

export interface InstalledMCPServer {
  id: string;
  name: string;
  source: string;
  sourcePath: string;
  transport: string;
  command?: string;
  args?: string[];
  url?: string;
  envKeys?: string[];
  enabled: boolean;
}

interface ConnectAppInput {
  name: string;
  transport: string;
  url?: string;
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  headers?: Record<string, string>;
  targets?: string[];
}

interface ConnectAppResult {
  name: string;
  updatedTargets: string[];
  errors?: string[];
}

interface McpBindings {
  ListInstalledMCPServers?: (projectCwd: string) => Promise<InstalledMCPServer[]>;
  ToggleMCPServer?: (id: string, enabled: boolean) => Promise<void>;
  ListMCPTargets?: () => Promise<string[]>;
  ConnectMCPApp?: (input: ConnectAppInput) => Promise<ConnectAppResult>;
  DisconnectMCPApp?: (name: string, targets: string[]) => Promise<ConnectAppResult>;
}

function getMcpBindings(): McpBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: McpBindings } } })?.go?.main?.App;
}

type SourceFilter = 'all' | 'claude' | 'antigravity' | 'codex' | 'opencode' | 'project';

const SOURCE_TABS: { id: SourceFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'claude', label: 'Claude' },
  { id: 'antigravity', label: 'Antigravity' },
  { id: 'codex', label: 'Codex' },
  { id: 'opencode', label: 'OpenCode' },
  { id: 'project', label: 'Project' },
];

const TARGET_OPTIONS: ReadonlyArray<{ id: string; label: string }> = [
  { id: 'antigravity', label: 'Antigravity' },
  { id: 'claude', label: 'Claude' },
  { id: 'codex', label: 'Codex' },
  { id: 'opencode', label: 'OpenCode' },
];

export default function McpServersWindow({
  open,
  onClose,
  projectCwd = '',
  initialTab = 'apps',
}: {
  open: boolean;
  onClose: () => void;
  projectCwd?: string;
  initialTab?: 'apps' | 'installed';
}) {
  const { currentTheme } = useTheme();
  useSuppressNativeBrowser(open);
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const isGlass = currentTheme.id === 'glass';

  const [servers, setServers] = useState<InstalledMCPServer[]>([]);
  const [detectedTargets, setDetectedTargets] = useState<string[]>(['antigravity', 'claude']);
  const [loading, setLoading] = useState(false);
  const [viewTab, setViewTab] = useState<'apps' | 'installed'>(initialTab);
  const [category, setCategory] = useState<AppCategory>('all');
  const [filter, setFilter] = useState<SourceFilter>('all');
  const [query, setQuery] = useState('');

  // Configure / connect panel state
  const [selectedApp, setSelectedApp] = useState<CatalogApp | null>(null);
  const [customMode, setCustomMode] = useState(false);
  const [selectedTargets, setSelectedTargets] = useState<string[]>(['antigravity', 'claude']);
  const [fieldValues, setFieldValues] = useState<Record<string, string>>({});
  const [customName, setCustomName] = useState('');
  const [customTransport, setCustomTransport] = useState<'http' | 'sse' | 'stdio'>('http');
  const [customUrl, setCustomUrl] = useState('');
  const [customCommand, setCustomCommand] = useState('');
  const [customArgs, setCustomArgs] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const loadServers = useCallback(async () => {
    const api = getMcpBindings();
    if (!api?.ListInstalledMCPServers) {
      setServers([]);
      return;
    }
    setLoading(true);
    try {
      const [list, targets] = await Promise.all([
        api.ListInstalledMCPServers(projectCwd),
        api.ListMCPTargets ? api.ListMCPTargets() : Promise.resolve(['antigravity', 'claude']),
      ]);
      setServers(Array.isArray(list) ? list : []);
      if (Array.isArray(targets) && targets.length > 0) {
        setDetectedTargets(targets);
      }
    } catch (err) {
      console.error('Failed to list MCP servers:', err);
      setServers([]);
    } finally {
      setLoading(false);
    }
  }, [projectCwd]);

  useEffect(() => {
    if (!open) return;
    setViewTab(initialTab);
    setSelectedApp(null);
    setCustomMode(false);
    setFormError(null);
    void loadServers();
  }, [open, initialTab, loadServers]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        if (selectedApp || customMode) {
          setSelectedApp(null);
          setCustomMode(false);
          setFormError(null);
        } else {
          onClose();
        }
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [open, onClose, selectedApp, customMode]);

  const handleToggle = async (srv: InstalledMCPServer) => {
    const nextEnabled = !srv.enabled;
    setServers((prev) => prev.map((s) => (s.id === srv.id ? { ...s, enabled: nextEnabled } : s)));
    try {
      const fn = getMcpBindings()?.ToggleMCPServer;
      if (!fn) throw new Error('ToggleMCPServer unavailable');
      await fn(srv.id, nextEnabled);
    } catch (err) {
      console.error('Failed to toggle MCP server:', err);
      setServers((prev) => prev.map((s) => (s.id === srv.id ? { ...s, enabled: srv.enabled } : s)));
    }
  };

  const handleRemoveServer = async (srv: InstalledMCPServer) => {
    const fn = getMcpBindings()?.DisconnectMCPApp;
    if (!fn || srv.id === 'orchestrator:orchestrator-bots') return;
    try {
      const targets = TARGET_OPTIONS.some((t) => t.id === srv.source.toLowerCase()) ? [srv.source.toLowerCase()] : [];
      await fn(srv.name, targets);
      await loadServers();
    } catch (err) {
      console.error('Failed to disconnect MCP server:', err);
    }
  };

  const openAppForm = (app: CatalogApp) => {
    setSelectedApp(app);
    setCustomMode(false);
    setFormError(null);
    setFieldValues({});
    const matched = findMatchingInstalledServers(app, servers);
    const matchedTargets = matched
      .map((s) => s.source.toLowerCase())
      .filter((s) => TARGET_OPTIONS.some((t) => t.id === s));
    setSelectedTargets(
      matchedTargets.length > 0 ? Array.from(new Set([...detectedTargets, ...matchedTargets])) : [...detectedTargets],
    );
  };

  const openCustomForm = () => {
    setSelectedApp(null);
    setCustomMode(true);
    setFormError(null);
    setCustomName('');
    setCustomTransport('http');
    setCustomUrl('');
    setCustomCommand('');
    setCustomArgs('');
    setSelectedTargets([...detectedTargets]);
  };

  const toggleTarget = (targetId: string) => {
    setSelectedTargets((prev) =>
      prev.includes(targetId) ? prev.filter((id) => id !== targetId) : [...prev, targetId],
    );
  };

  const handleConnectSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const fn = getMcpBindings()?.ConnectMCPApp;
    if (!fn) {
      setFormError('ConnectMCPApp unavailable');
      return;
    }
    if (selectedTargets.length === 0) {
      setFormError('Select at least one CLI');
      return;
    }

    let payload: ConnectAppInput;
    if (selectedApp) {
      const env: Record<string, string> = {};
      const headers: Record<string, string> = {};
      const extraArgs: string[] = [];

      for (const field of selectedApp.fields || []) {
        const raw = (fieldValues[field.key] || '').trim();
        if (field.required && !raw) {
          setFormError(`${field.label} is required`);
          return;
        }
        if (!raw) continue;
        const val = field.valuePrefix && !raw.startsWith(field.valuePrefix) ? `${field.valuePrefix}${raw}` : raw;
        if (field.kind === 'env') env[field.key] = val;
        if (field.kind === 'header') headers[field.key] = val;
        if (field.kind === 'arg') extraArgs.push(val);
      }

      payload = {
        name: selectedApp.serverKey,
        transport: selectedApp.transport,
        url: selectedApp.url,
        command: selectedApp.command,
        args: [...(selectedApp.args || []), ...extraArgs],
        env: Object.keys(env).length > 0 ? env : undefined,
        headers: Object.keys(headers).length > 0 ? headers : undefined,
        targets: selectedTargets,
      };
    } else {
      const cleanName = customName.trim();
      if (!cleanName) {
        setFormError('Name is required');
        return;
      }
      if (customTransport === 'stdio') {
        if (!customCommand.trim()) {
          setFormError('Command is required');
          return;
        }
        payload = {
          name: cleanName,
          transport: 'stdio',
          command: customCommand.trim(),
          args: customArgs.trim() ? customArgs.trim().split(/\s+/) : undefined,
          targets: selectedTargets,
        };
      } else {
        if (!customUrl.trim()) {
          setFormError('URL is required');
          return;
        }
        payload = {
          name: cleanName,
          transport: customTransport,
          url: customUrl.trim(),
          targets: selectedTargets,
        };
      }
    }

    setSubmitting(true);
    setFormError(null);
    try {
      const res = await fn(payload);
      if (res.errors && res.errors.length > 0 && (!res.updatedTargets || res.updatedTargets.length === 0)) {
        setFormError(res.errors.join('; '));
        return;
      }
      await loadServers();
      setSelectedApp(null);
      setCustomMode(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleDisconnectApp = async () => {
    if (!selectedApp) return;
    const fn = getMcpBindings()?.DisconnectMCPApp;
    if (!fn) return;
    const matched = findMatchingInstalledServers(selectedApp, servers);
    const sources = Array.from(
      new Set(
        matched
          .map((s) => s.source.toLowerCase())
          .filter((s) => TARGET_OPTIONS.some((t) => t.id === s)),
      ),
    );
    setSubmitting(true);
    setFormError(null);
    try {
      await fn(selectedApp.serverKey, sources);
      await loadServers();
      setSelectedApp(null);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const connectedAppCount = useMemo(
    () => APP_CATALOG.filter((app) => findMatchingInstalledServers(app, servers).length > 0).length,
    [servers],
  );

  const filteredApps = useMemo(() => {
    const q = query.trim().toLowerCase();
    return APP_CATALOG.filter((app) => {
      if (category !== 'all' && app.category !== category) return false;
      if (!q) return true;
      return (
        app.name.toLowerCase().includes(q) ||
        app.description.toLowerCase().includes(q) ||
        app.category.toLowerCase().includes(q)
      );
    });
  }, [category, query]);

  const filteredInstalled = useMemo(() => {
    const q = query.trim().toLowerCase();
    return servers.filter((srv) => {
      if (filter !== 'all' && srv.source.toLowerCase() !== filter) return false;
      if (!q) return true;
      return (
        srv.name.toLowerCase().includes(q) ||
        srv.source.toLowerCase().includes(q) ||
        (srv.command || '').toLowerCase().includes(q) ||
        (srv.url || '').toLowerCase().includes(q)
      );
    });
  }, [servers, filter, query]);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const inputBg = isLight
    ? 'bg-black/[0.04] text-black placeholder:text-black/35 focus:bg-black/[0.06]'
    : 'bg-white/[0.05] text-white/90 placeholder:text-white/30 focus:bg-white/[0.08]';
  const tabClass = (active: boolean) =>
    `shrink-0 transition-colors cursor-pointer ${
      active
        ? isLight
          ? 'text-black font-medium'
          : 'text-white font-medium'
        : isLight
          ? 'text-black/40 hover:text-black/70'
          : 'text-white/40 hover:text-white/70'
    }`;

  const inForm = Boolean(selectedApp) || customMode;
  const matchedForSelected = selectedApp ? findMatchingInstalledServers(selectedApp, servers) : [];

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="mcp-servers-window"
          className="fixed inset-0 z-[60] flex items-center justify-center pointer-events-auto"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.16 } }}
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) onClose();
          }}
          style={{ backgroundColor: isLight ? 'rgba(255,255,255,0.18)' : 'rgba(0,0,0,0.45)' }}
        >
          <motion.div
            initial={{ scale: 0.94, y: 14, opacity: 0 }}
            animate={{ scale: 1, y: 0, opacity: 1 }}
            exit={{ scale: 0.96, y: 8, opacity: 0, transition: { duration: 0.14 } }}
            transition={{ type: 'spring', stiffness: 380, damping: 32, mass: 0.9 }}
            className={`w-[min(860px,calc(100vw-96px))] h-[min(600px,calc(100vh-140px))] rounded-[24px] overflow-hidden flex flex-col font-(family-name:--app-font) select-none ${
              isLight ? 'ring-1 ring-black/10' : 'ring-1 ring-white/[0.07]'
            }`}
            style={{
              backgroundColor: isLight
                ? 'rgba(255,255,255,0.96)'
                : isGlass
                  ? 'rgba(10,14,26,0.78)'
                  : 'rgba(11,11,13,0.97)',
              boxShadow: isLight
                ? '0 30px 80px rgba(0,0,0,0.18), 0 6px 20px rgba(0,0,0,0.08)'
                : '0 30px 90px rgba(0,0,0,0.78), 0 6px 24px rgba(0,0,0,0.5)',
              backdropFilter: 'blur(20px) saturate(145%)',
            }}
          >
            {/* Header */}
            <div className="px-6 pt-5 pb-3 flex items-center justify-between gap-4">
              <div className="flex items-center gap-3 min-w-0">
                <h2 className={`text-[15px] font-semibold tracking-tight ${fg}`}>Connect apps</h2>
                <button
                  type="button"
                  onClick={() => {
                    setSelectedApp(null);
                    setCustomMode(false);
                    setViewTab('installed');
                  }}
                  className={`text-[12px] tabular-nums cursor-pointer transition-colors ${muted} ${
                    isLight ? 'hover:text-black' : 'hover:text-white'
                  }`}
                >
                  {connectedAppCount} connected
                </button>
              </div>

              <div className="flex items-center gap-2">
                {!inForm && (
                  <button
                    type="button"
                    onClick={openCustomForm}
                    className={`h-7 px-2 rounded-[8px] flex items-center gap-1 text-[12px] transition-colors cursor-pointer ${
                      isLight
                        ? 'text-black/60 hover:text-black hover:bg-black/[0.05]'
                        : 'text-white/55 hover:text-white hover:bg-white/[0.06]'
                    }`}
                  >
                    <Plus size={13} />
                    <span>Custom</span>
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => void loadServers()}
                  title="Refresh"
                  className={`w-7 h-7 rounded-[8px] flex items-center justify-center transition-colors cursor-pointer ${
                    isLight
                      ? 'text-black/45 hover:text-black hover:bg-black/[0.05]'
                      : 'text-white/45 hover:text-white hover:bg-white/[0.07]'
                  }`}
                >
                  <MaterialIcon name={loading ? 'hourglass_empty' : 'refresh'} size={15} />
                </button>
                <button
                  type="button"
                  onClick={onClose}
                  title="Close"
                  className={`w-7 h-7 rounded-[8px] flex items-center justify-center transition-colors cursor-pointer ${
                    isLight
                      ? 'text-black/45 hover:text-black hover:bg-black/[0.05]'
                      : 'text-white/45 hover:text-white hover:bg-white/[0.07]'
                  }`}
                >
                  <X size={15} strokeWidth={1.9} />
                </button>
              </div>
            </div>

            {!inForm && (
              <div
                className={`px-6 pb-3 flex items-center justify-between gap-4 border-b ${
                  isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'
                }`}
              >
                <div className="flex items-center gap-4 text-[12.5px] overflow-x-auto no-scrollbar">
                  <button type="button" onClick={() => setViewTab('apps')} className={tabClass(viewTab === 'apps')}>
                    Apps
                  </button>
                  <button
                    type="button"
                    onClick={() => setViewTab('installed')}
                    className={tabClass(viewTab === 'installed')}
                  >
                    Installed <span className="tabular-nums opacity-60">{servers.length}</span>
                  </button>
                  <span className={`w-px h-3 shrink-0 ${isLight ? 'bg-black/10' : 'bg-white/10'}`} />
                  {viewTab === 'apps'
                    ? APP_CATEGORIES.map((cat) => (
                        <button
                          key={cat.id}
                          type="button"
                          onClick={() => setCategory(cat.id)}
                          className={tabClass(category === cat.id)}
                        >
                          {cat.label}
                        </button>
                      ))
                    : SOURCE_TABS.map((tab) => (
                        <button
                          key={tab.id}
                          type="button"
                          onClick={() => setFilter(tab.id)}
                          className={tabClass(filter === tab.id)}
                        >
                          {tab.label}
                        </button>
                      ))}
                </div>

                <div className="relative w-[190px] shrink-0">
                  <MaterialIcon
                    name="search"
                    size={13}
                    className={`absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none ${muted}`}
                  />
                  <input
                    type="text"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Search apps & servers..."
                    className={`w-full h-7 pl-7 pr-2.5 rounded-[8px] text-[12px] focus:outline-none transition-colors ${inputBg}`}
                  />
                </div>
              </div>
            )}

            <ScrollArea className="flex-1 px-6 py-4">
              {inForm ? (
                <form onSubmit={(e) => void handleConnectSubmit(e)} className="max-w-[460px] space-y-5">
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedApp(null);
                      setCustomMode(false);
                      setFormError(null);
                    }}
                    className={`inline-flex items-center gap-1 text-[12px] cursor-pointer transition-colors ${muted} ${
                      isLight ? 'hover:text-black' : 'hover:text-white'
                    }`}
                  >
                    <ChevronLeft size={14} />
                    <span>Back to apps</span>
                  </button>

                  {selectedApp ? (
                    <div className="flex items-center gap-3">
                      <div
                        className={`w-9 h-9 rounded-[10px] flex items-center justify-center text-[11px] font-semibold tracking-tight shrink-0 ${
                          isLight ? 'bg-black/[0.06] text-black/80' : 'bg-white/[0.07] text-white/85'
                        }`}
                      >
                        {selectedApp.monogram}
                      </div>
                      <div className="min-w-0">
                        <div className={`text-[14px] font-medium ${fg}`}>{selectedApp.name}</div>
                        <div className={`text-[12px] ${muted}`}>{selectedApp.description}</div>
                      </div>
                    </div>
                  ) : (
                    <div className="space-y-3">
                      <div className={`text-[14px] font-medium ${fg}`}>Custom server</div>
                      <div className="grid grid-cols-2 gap-3">
                        <div>
                          <label className={`block mb-1 text-[11px] ${muted}`}>Name</label>
                          <input
                            type="text"
                            value={customName}
                            onChange={(e) => setCustomName(e.target.value)}
                            placeholder="my-server"
                            className={`w-full h-8 px-2.5 rounded-[8px] text-[12px] outline-none ${inputBg}`}
                          />
                        </div>
                        <div>
                          <label className={`block mb-1 text-[11px] ${muted}`}>Transport</label>
                          <div className="h-8 flex items-center gap-3.5 text-[12px]">
                            {(['http', 'sse', 'stdio'] as const).map((t) => (
                              <button
                                key={t}
                                type="button"
                                onClick={() => setCustomTransport(t)}
                                className={`uppercase ${tabClass(customTransport === t)}`}
                              >
                                {t}
                              </button>
                            ))}
                          </div>
                        </div>
                      </div>

                      {customTransport === 'stdio' ? (
                        <div className="grid grid-cols-[140px_1fr] gap-3">
                          <div>
                            <label className={`block mb-1 text-[11px] ${muted}`}>Command</label>
                            <input
                              type="text"
                              value={customCommand}
                              onChange={(e) => setCustomCommand(e.target.value)}
                              placeholder="npx"
                              className={`w-full h-8 px-2.5 rounded-[8px] font-mono text-[12px] outline-none ${inputBg}`}
                            />
                          </div>
                          <div>
                            <label className={`block mb-1 text-[11px] ${muted}`}>Args</label>
                            <input
                              type="text"
                              value={customArgs}
                              onChange={(e) => setCustomArgs(e.target.value)}
                              placeholder="-y @org/server"
                              className={`w-full h-8 px-2.5 rounded-[8px] font-mono text-[12px] outline-none ${inputBg}`}
                            />
                          </div>
                        </div>
                      ) : (
                        <div>
                          <label className={`block mb-1 text-[11px] ${muted}`}>URL</label>
                          <input
                            type="text"
                            value={customUrl}
                            onChange={(e) => setCustomUrl(e.target.value)}
                            placeholder="https://example.com/mcp"
                            className={`w-full h-8 px-2.5 rounded-[8px] font-mono text-[12px] outline-none ${inputBg}`}
                          />
                        </div>
                      )}
                    </div>
                  )}

                  {selectedApp?.fields && selectedApp.fields.length > 0 && (
                    <div className="space-y-3">
                      {selectedApp.fields.map((field) => (
                        <div key={field.key}>
                          <label className={`block mb-1 text-[11px] ${muted}`}>{field.label}</label>
                          <input
                            type={field.secret ? 'password' : 'text'}
                            value={fieldValues[field.key] || ''}
                            onChange={(e) =>
                              setFieldValues((prev) => ({ ...prev, [field.key]: e.target.value }))
                            }
                            placeholder={field.placeholder}
                            className={`w-full h-8 px-2.5 rounded-[8px] font-mono text-[12px] outline-none ${inputBg}`}
                          />
                        </div>
                      ))}
                    </div>
                  )}

                  <div className="space-y-2">
                    <div className={`text-[11px] ${muted}`}>Add to</div>
                    <div className="flex flex-wrap items-center gap-4">
                      {TARGET_OPTIONS.map((target) => {
                        const checked = selectedTargets.includes(target.id);
                        return (
                          <button
                            key={target.id}
                            type="button"
                            onClick={() => toggleTarget(target.id)}
                            className={`flex items-center gap-1.5 text-[12px] cursor-pointer transition-colors ${
                              checked ? fg : muted
                            }`}
                          >
                            <span
                              className={`w-3.5 h-3.5 rounded-[4px] flex items-center justify-center transition-colors ${
                                checked
                                  ? isLight
                                    ? 'bg-black text-white'
                                    : 'bg-white text-[#0b0b0d]'
                                  : isLight
                                    ? 'bg-black/[0.08] text-transparent'
                                    : 'bg-white/[0.09] text-transparent'
                              }`}
                            >
                              <Check size={10} strokeWidth={2.5} />
                            </span>
                            <span>{target.label}</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  {matchedForSelected.length > 0 && (
                    <div className={`text-[11.5px] ${muted}`}>
                      Connected in:{' '}
                      <span className={subtle}>
                        {Array.from(new Set(matchedForSelected.map((m) => m.source))).join(', ')}
                      </span>
                    </div>
                  )}

                  {formError && (
                    <div className={`text-[12px] px-3 py-2 rounded-[8px] ${isLight ? 'bg-black/[0.06] text-black/80' : 'bg-white/[0.06] text-white/80'}`}>
                      {formError}
                    </div>
                  )}

                  <div className="flex items-center gap-3 pt-1">
                    <button
                      type="submit"
                      disabled={submitting}
                      className={`h-8 px-4 rounded-[9px] text-[12px] font-medium cursor-pointer transition-opacity disabled:opacity-50 ${
                        isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                      }`}
                    >
                      {submitting
                        ? 'Saving...'
                        : matchedForSelected.length > 0
                          ? 'Update'
                          : 'Connect'}
                    </button>
                    {selectedApp && matchedForSelected.length > 0 && (
                      <button
                        type="button"
                        disabled={submitting}
                        onClick={() => void handleDisconnectApp()}
                        className={`h-8 px-3 rounded-[9px] text-[12px] cursor-pointer transition-colors disabled:opacity-40 ${muted} ${
                          isLight ? 'hover:text-black' : 'hover:text-white'
                        }`}
                      >
                        Disconnect
                      </button>
                    )}
                  </div>
                </form>
              ) : viewTab === 'apps' ? (
                filteredApps.length === 0 ? (
                  <div className={`py-16 text-center text-[12.5px] ${muted}`}>No apps match this filter.</div>
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                    {filteredApps.map((app) => {
                      const matched = findMatchingInstalledServers(app, servers);
                      const isConnected = matched.length > 0;
                      return (
                        <div
                          key={app.id}
                          className={`rounded-[12px] px-3 py-2.5 flex items-center justify-between gap-3 transition-colors ${
                            isLight
                              ? 'bg-black/[0.025] hover:bg-black/[0.05]'
                              : 'bg-white/[0.025] hover:bg-white/[0.05]'
                          }`}
                        >
                          <div className="flex items-center gap-3 min-w-0">
                            <div
                              className={`w-7 h-7 rounded-[8px] flex items-center justify-center text-[10.5px] font-semibold tracking-tight shrink-0 ${
                                isLight ? 'bg-black/[0.06] text-black/80' : 'bg-white/[0.06] text-white/80'
                              }`}
                            >
                              {app.monogram}
                            </div>
                            <div className="min-w-0">
                              <div className={`text-[12.5px] font-medium truncate ${fg}`}>{app.name}</div>
                              <div className={`text-[11px] truncate ${muted}`}>{app.description}</div>
                            </div>
                          </div>

                          <button
                            type="button"
                            onClick={() => openAppForm(app)}
                            className={`h-[26px] px-2.5 rounded-[7px] text-[11.5px] shrink-0 cursor-pointer transition-colors ${
                              isConnected
                                ? isLight
                                  ? 'text-black font-medium bg-black/[0.07]'
                                  : 'text-white font-medium bg-white/[0.09]'
                                : isLight
                                  ? 'text-black/70 hover:text-black bg-black/[0.04] hover:bg-black/[0.08]'
                                  : 'text-white/70 hover:text-white bg-white/[0.05] hover:bg-white/[0.1]'
                            }`}
                          >
                            {isConnected ? 'Connected' : 'Connect'}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                )
              ) : loading && servers.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>Scanning installed configs...</div>
              ) : filteredInstalled.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>
                  {servers.length === 0 ? 'No connected servers yet.' : 'No servers match this filter.'}
                </div>
              ) : (
                <div className="grid grid-cols-2 md:grid-cols-3 gap-2.5">
                  {filteredInstalled.map((srv) => {
                    const summaryTarget = srv.url || [srv.command, ...(srv.args || [])].filter(Boolean).join(' ');
                    const canRemove = srv.id !== 'orchestrator:orchestrator-bots';
                    return (
                      <div
                        key={srv.id}
                        className={`group rounded-[12px] p-3 flex flex-col justify-between gap-2 transition-opacity ${
                          srv.enabled ? 'opacity-100' : 'opacity-55'
                        } ${isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]'}`}
                      >
                        <div className="flex flex-col gap-1 min-w-0">
                          <div className="flex items-center justify-between gap-2">
                            <span className={`text-[12.5px] font-medium truncate ${fg}`}>{srv.name}</span>
                            <button
                              type="button"
                              role="switch"
                              aria-checked={srv.enabled}
                              aria-label={`Toggle ${srv.name}`}
                              onClick={() => void handleToggle(srv)}
                              className={`w-7 h-4 rounded-full p-0.5 transition-colors cursor-pointer shrink-0 flex items-center ${
                                srv.enabled
                                  ? isLight
                                    ? 'bg-black/80 justify-end'
                                    : 'bg-white/85 justify-end'
                                  : isLight
                                    ? 'bg-black/15 justify-start'
                                    : 'bg-white/15 justify-start'
                              }`}
                            >
                              <span
                                className={`w-3 h-3 rounded-full block ${
                                  srv.enabled
                                    ? isLight
                                      ? 'bg-white'
                                      : 'bg-[#0B0B0D]'
                                    : isLight
                                      ? 'bg-white'
                                      : 'bg-white/70'
                                }`}
                              />
                            </button>
                          </div>

                          <div className={`text-[10.5px] flex items-center justify-between gap-2 ${muted}`}>
                            <span>
                              <span className="capitalize">{srv.source}</span> ·{' '}
                              <span className="uppercase">{srv.transport}</span>
                            </span>
                            {canRemove && (
                              <button
                                type="button"
                                onClick={() => void handleRemoveServer(srv)}
                                className={`opacity-0 group-hover:opacity-100 transition-opacity cursor-pointer ${
                                  isLight ? 'hover:text-black' : 'hover:text-white'
                                }`}
                              >
                                Remove
                              </button>
                            )}
                          </div>

                          {summaryTarget && (
                            <p
                              title={summaryTarget}
                              className={`text-[10.5px] font-mono truncate mt-0.5 ${
                                isLight ? 'text-black/50' : 'text-white/45'
                              }`}
                            >
                              {summaryTarget}
                            </p>
                          )}
                        </div>

                        {srv.envKeys && srv.envKeys.length > 0 && (
                          <div
                            title={`Configured keys: ${srv.envKeys.join(', ')}`}
                            className={`text-[10px] font-mono truncate ${isLight ? 'text-black/35' : 'text-white/30'}`}
                          >
                            Keys: {srv.envKeys.join(', ')}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </ScrollArea>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
