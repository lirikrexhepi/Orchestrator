import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { motion, AnimatePresence } from 'motion/react';
import { MaterialIcon, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { useTheme } from '../../themes';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';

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

interface McpBindings {
  ListInstalledMCPServers?: (projectCwd: string) => Promise<InstalledMCPServer[]>;
  ToggleMCPServer?: (id: string, enabled: boolean) => Promise<void>;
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

export default function McpServersWindow({
  open,
  onClose,
  projectCwd = '',
}: {
  open: boolean;
  onClose: () => void;
  projectCwd?: string;
}) {
  const { currentTheme } = useTheme();
  useSuppressNativeBrowser(open);
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const isGlass = currentTheme.id === 'glass';

  const [servers, setServers] = useState<InstalledMCPServer[]>([]);
  const [loading, setLoading] = useState(false);
  const [filter, setFilter] = useState<SourceFilter>('all');
  const [query, setQuery] = useState('');

  const loadServers = useCallback(async () => {
    const fn = getMcpBindings()?.ListInstalledMCPServers;
    if (!fn) {
      setServers([]);
      return;
    }
    setLoading(true);
    try {
      const list = await fn(projectCwd);
      setServers(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error('Failed to list MCP servers:', err);
      setServers([]);
    } finally {
      setLoading(false);
    }
  }, [projectCwd]);

  useEffect(() => {
    if (!open) return;
    void loadServers();
  }, [open, loadServers]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [open, onClose]);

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

  const filtered = useMemo(() => {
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

  const fg = isLight ? 'text-black/90' : 'text-white';
  const muted = isLight ? 'text-black/45' : 'text-white/45';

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
          style={{ backgroundColor: isLight ? 'rgba(255,255,255,0.18)' : 'rgba(0,0,0,0.42)' }}
        >
          <motion.div
            initial={{ scale: 0.94, y: 14, opacity: 0 }}
            animate={{ scale: 1, y: 0, opacity: 1 }}
            exit={{ scale: 0.96, y: 8, opacity: 0, transition: { duration: 0.14 } }}
            transition={{ type: 'spring', stiffness: 380, damping: 32, mass: 0.9 }}
            className={`w-[min(960px,calc(100vw-96px))] h-[min(640px,calc(100vh-140px))] rounded-[26px] overflow-hidden flex flex-col font-(family-name:--app-font) select-none border ${
              isLight ? 'border-black/10' : 'border-white/[0.08]'
            }`}
            style={{
              backgroundColor: isLight
                ? 'rgba(255,255,255,0.95)'
                : isGlass
                  ? 'rgba(10,14,26,0.74)'
                  : 'rgba(11,11,13,0.96)',
              boxShadow: isLight
                ? '0 30px 80px rgba(0,0,0,0.18), 0 6px 20px rgba(0,0,0,0.08)'
                : '0 30px 90px rgba(0,0,0,0.78), 0 6px 24px rgba(0,0,0,0.5)',
              backdropFilter: 'blur(20px) saturate(145%)',
            }}
          >
            {/* Header */}
            <div className="px-6 pt-5 pb-3 flex items-center justify-between gap-4">
              <div className="flex items-baseline gap-2.5 min-w-0">
                <h2 className={`text-[15px] font-semibold tracking-tight ${fg}`}>MCP Servers</h2>
                <span className={`text-[12px] tabular-nums ${muted}`}>{filtered.length}</span>
                <span className={`hidden sm:inline text-[11px] truncate ${isLight ? 'text-black/35' : 'text-white/30'}`}>
                  Secrets redacted · Toggle overrides saved for Orchestrator
                </span>
              </div>

              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => void loadServers()}
                  title="Refresh MCP servers"
                  className={`w-7 h-7 rounded-[8px] flex items-center justify-center transition-colors cursor-pointer ${
                    isLight ? 'text-black/45 hover:text-black hover:bg-black/[0.05]' : 'text-white/45 hover:text-white hover:bg-white/[0.07]'
                  }`}
                >
                  <MaterialIcon name={loading ? 'hourglass_empty' : 'refresh'} size={15} />
                </button>
                <button
                  type="button"
                  onClick={onClose}
                  title="Close"
                  className={`w-7 h-7 rounded-[8px] flex items-center justify-center transition-colors cursor-pointer ${
                    isLight ? 'text-black/45 hover:text-black hover:bg-black/[0.05]' : 'text-white/45 hover:text-white hover:bg-white/[0.07]'
                  }`}
                >
                  <X size={15} strokeWidth={1.9} />
                </button>
              </div>
            </div>

            {/* Filter & Search Bar */}
            <div className={`px-6 pb-3 flex items-center justify-between gap-4 border-b ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
              <div className="flex items-center gap-4 text-[12.5px] overflow-x-auto no-scrollbar">
                {SOURCE_TABS.map((tab) => {
                  const active = filter === tab.id;
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setFilter(tab.id)}
                      className={`shrink-0 transition-colors cursor-pointer ${
                        active
                          ? isLight
                            ? 'text-black font-medium'
                            : 'text-white font-medium'
                          : isLight
                            ? 'text-black/40 hover:text-black/70'
                            : 'text-white/40 hover:text-white/70'
                      }`}
                    >
                      {tab.label}
                    </button>
                  );
                })}
              </div>

              <div className="relative w-[220px] shrink-0">
                <MaterialIcon
                  name="search"
                  size={14}
                  className={`absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none ${muted}`}
                />
                <input
                  type="text"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filter servers..."
                  className={`w-full h-7 pl-8 pr-2.5 rounded-[8px] text-[12px] focus:outline-none transition-colors ${
                    isLight
                      ? 'bg-black/[0.04] text-black placeholder:text-black/35 focus:bg-black/[0.06]'
                      : 'bg-white/[0.05] text-white placeholder:text-white/30 focus:bg-white/[0.08]'
                  }`}
                />
              </div>
            </div>

            {/* Grid Body */}
            <ScrollArea className="flex-1 px-6 py-4">
              {loading && servers.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>Scanning installed MCP configs...</div>
              ) : filtered.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>
                  {servers.length === 0 ? 'No external MCP servers configured.' : 'No servers match this filter.'}
                </div>
              ) : (
                <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-4 gap-2.5">
                  {filtered.map((srv) => {
                    const summaryTarget = srv.url || [srv.command, ...(srv.args || [])].filter(Boolean).join(' ');
                    return (
                      <div
                        key={srv.id}
                        className={`rounded-[12px] p-3 flex flex-col justify-between gap-2 transition-opacity ${
                          srv.enabled ? 'opacity-100' : 'opacity-55'
                        } ${
                          isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]'
                        }`}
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

                          <div className={`text-[10.5px] flex items-center gap-1.5 ${muted}`}>
                            <span className="capitalize">{srv.source}</span>
                            <span>·</span>
                            <span className="uppercase">{srv.transport}</span>
                          </div>

                          {summaryTarget && (
                            <p
                              title={summaryTarget}
                              className={`text-[10.5px] font-mono truncate mt-0.5 ${isLight ? 'text-black/50' : 'text-white/45'}`}
                            >
                              {summaryTarget}
                            </p>
                          )}
                        </div>

                        {srv.envKeys && srv.envKeys.length > 0 && (
                          <div
                            title={`Configured env/header keys: ${srv.envKeys.join(', ')}`}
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
