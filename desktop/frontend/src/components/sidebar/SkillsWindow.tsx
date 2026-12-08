import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { motion, AnimatePresence } from 'motion/react';
import { MaterialIcon, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { useTheme } from '../../themes';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';
import { openArtifact } from '../overlay/artifactStore';

export interface InstalledSkill {
  name: string;
  description: string;
  source: string;
  path: string;
  filePath?: string;
}

interface ExtensionBindings {
  ListInstalledSkills?: (projectCwd: string) => Promise<InstalledSkill[]>;
}

function getExtensionBindings(): ExtensionBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: ExtensionBindings } } })?.go?.main?.App;
}

type FilterMode = 'all' | 'user' | 'project';

function sourceLabel(src: string): string {
  const s = (src || '').toLowerCase();
  if (s === 'project') return 'Project';
  if (s === 'user') return 'User';
  return src || 'User';
}

function shortenPath(p: string): string {
  if (!p) return '';
  const norm = p.replace(/\\/g, '/');
  const idx = norm.indexOf('/.');
  if (idx >= 0) return '~' + norm.slice(idx);
  const parts = norm.split('/').filter(Boolean);
  if (parts.length <= 3) return norm;
  return '.../' + parts.slice(-3).join('/');
}

export default function SkillsWindow({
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

  const [skills, setSkills] = useState<InstalledSkill[]>([]);
  const [loading, setLoading] = useState(false);
  const [filter, setFilter] = useState<FilterMode>('all');
  const [query, setQuery] = useState('');

  const loadSkills = useCallback(async () => {
    const fn = getExtensionBindings()?.ListInstalledSkills;
    if (!fn) {
      setSkills([]);
      return;
    }
    setLoading(true);
    try {
      const list = await fn(projectCwd);
      setSkills(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error('Failed to list skills:', err);
      setSkills([]);
    } finally {
      setLoading(false);
    }
  }, [projectCwd]);

  useEffect(() => {
    if (!open) return;
    void loadSkills();
  }, [open, loadSkills]);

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

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return skills.filter((sk) => {
      const src = (sk.source || 'user').toLowerCase();
      if (filter === 'user' && src === 'project') return false;
      if (filter === 'project' && src !== 'project') return false;
      if (!q) return true;
      return (
        sk.name.toLowerCase().includes(q) ||
        (sk.description || '').toLowerCase().includes(q) ||
        (sk.path || '').toLowerCase().includes(q)
      );
    });
  }, [skills, filter, query]);

  const fg = isLight ? 'text-black/90' : 'text-white';
  const muted = isLight ? 'text-black/45' : 'text-white/45';

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="skills-window"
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
              <div className="flex items-baseline gap-2.5">
                <h2 className={`text-[15px] font-semibold tracking-tight ${fg}`}>Skills</h2>
                <span className={`text-[12px] tabular-nums ${muted}`}>{filtered.length}</span>
              </div>

              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => void loadSkills()}
                  title="Refresh skills"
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
              <div className="flex items-center gap-4 text-[12.5px]">
                {(['all', 'user', 'project'] as FilterMode[]).map((tab) => {
                  const active = filter === tab;
                  const label = tab === 'all' ? 'All' : tab === 'user' ? 'User' : 'Project';
                  return (
                    <button
                      key={tab}
                      type="button"
                      onClick={() => setFilter(tab)}
                      className={`transition-colors cursor-pointer ${
                        active
                          ? isLight
                            ? 'text-black font-medium'
                            : 'text-white font-medium'
                          : isLight
                            ? 'text-black/40 hover:text-black/70'
                            : 'text-white/40 hover:text-white/70'
                      }`}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>

              <div className="relative w-[220px]">
                <MaterialIcon
                  name="search"
                  size={14}
                  className={`absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none ${muted}`}
                />
                <input
                  type="text"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filter skills..."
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
              {loading && skills.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>Scanning installed skills...</div>
              ) : filtered.length === 0 ? (
                <div className={`py-16 text-center text-[12.5px] ${muted}`}>
                  {skills.length === 0 ? 'No SKILL.md entries found.' : 'No skills match this filter.'}
                </div>
              ) : (
                <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-4 gap-2.5">
                  {filtered.map((sk) => {
                    const targetFile = sk.filePath || (sk.path ? `${sk.path.replace(/[\\/]+$/, '')}/SKILL.md` : '');
                    return (
                      <button
                        key={`${sk.source}:${sk.path || sk.name}`}
                        type="button"
                        onClick={() => {
                          if (targetFile) {
                            openArtifact({
                              path: targetFile,
                              title: `${sk.name} · SKILL.md`,
                              projectCwd,
                            });
                          }
                        }}
                        className={`text-left rounded-[12px] p-3 flex flex-col justify-between gap-2 transition-colors cursor-pointer ${
                          isLight
                            ? 'bg-black/[0.03] hover:bg-black/[0.06]'
                            : 'bg-white/[0.03] hover:bg-white/[0.07]'
                        }`}
                      >
                        <div className="flex flex-col gap-1 min-w-0">
                          <div className="flex items-center justify-between gap-2">
                            <span className={`text-[12.5px] font-medium truncate ${fg}`}>{sk.name}</span>
                            <span className={`text-[10px] shrink-0 ${muted}`}>{sourceLabel(sk.source)}</span>
                          </div>
                          <p className={`text-[11px] leading-snug line-clamp-2 ${muted}`}>
                            {sk.description || 'No description'}
                          </p>
                        </div>
                        <span className={`text-[10px] font-mono truncate ${isLight ? 'text-black/30' : 'text-white/30'}`}>
                          {shortenPath(sk.path)}
                        </span>
                      </button>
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
