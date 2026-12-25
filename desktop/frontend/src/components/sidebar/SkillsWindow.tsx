import { Button, IconButton, TextField, Window } from '../../kit';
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
    <Window open={open} onClose={onClose} label="Skills" radius={26} className="w-[min(960px,calc(100vw-96px))] h-[min(640px,calc(100vh-140px))] flex flex-col p-px">
            {/* Header */}
            <div className="px-6 pt-5 pb-3 flex items-center justify-between gap-4">
              <div className="flex items-baseline gap-2.5">
                <h2 className={`text-[15px] font-semibold tracking-tight ${fg}`}>Skills</h2>
                <span className={`text-[12px] tabular-nums ${muted}`}>{filtered.length}</span>
              </div>

              <div className="flex items-center gap-1.5">
                <IconButton
                  onClick={() => void loadSkills()}
                  title="Refresh skills"
                  size={28}
                  radius={8}
                >
                  <MaterialIcon name={loading ? 'hourglass_empty' : 'refresh'} size={15} />
                </IconButton>
                <IconButton
                  onClick={onClose}
                  title="Close"
                  size={28}
                  radius={8}
                >
                  <X size={15} strokeWidth={1.9} />
                </IconButton>
              </div>
            </div>

            {/* Filter & Search Bar */}
            <div className={`px-6 pb-3 flex items-center justify-between gap-4 border-b ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
              <div className="flex items-center gap-4 text-[12.5px]">
                {(['all', 'user', 'project'] as FilterMode[]).map((tab) => {
                  const active = filter === tab;
                  const label = tab === 'all' ? 'All' : tab === 'user' ? 'User' : 'Project';
                  return (
                    <Button
                      key={tab}
                      onClick={() => setFilter(tab)}
                      tone="faint"
                      selected={active}
                      className={`${active ? 'font-medium' : ''}`}
                    >
                      {label}
                    </Button>
                  );
                })}
              </div>

              <div className="relative w-[220px]">
                <MaterialIcon
                  name="search"
                  size={14}
                  className={`absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none ${muted}`}
                />
                <TextField
                  type="text"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filter skills..."
                  className="w-full h-7 pl-8 pr-2.5 rounded-[8px] text-[12px]"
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
                      <Button
                        key={`${sk.source}:${sk.path || sk.name}`}
                        onClick={() => {
                          if (targetFile) {
                            openArtifact({
                              path: targetFile,
                              title: `${sk.name} · SKILL.md`,
                              projectCwd,
                            });
                          }
                        }}
                        variant="soft"
                        className="text-left rounded-[12px] p-3 flex flex-col justify-between gap-2"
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
                      </Button>
                    );
                  })}
                </div>
              )}
            </ScrollArea>
    </Window>
  );
}
