import { Button, IconButton, Select } from '../../kit';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { ActiveProject, InstructionSources, ListProjects, OpenPath, RevealPath } from '../../../wailsjs/go/main/App';
import { instructions, projects } from '../../../wailsjs/go/models';
import { ChevronRight, CircleAlert, FolderOpen, RefreshCw, SquareArrowOutUpRight } from '../common/icons';
import { providerIcon } from '../orchestrator/providerIcons';
import { SettingsGroup } from './SettingsParts';

const GLOBAL_ONLY = '__global__';
const GROUP_ORDER = ['Global', 'This project', 'Auto memory', 'Added by this app'];
const GROUP_LABELS: Record<string, string> = {
  Global: 'Global',
  'This project': 'Project',
  'Auto memory': 'Memory',
  'Added by this app': 'Orchestrator',
};

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  return `${(bytes / 1024).toFixed(bytes < 10240 ? 1 : 0)} KB`;
}

function formatAge(modified?: number): string {
  if (!modified) return '';
  const minutes = Math.round((Date.now() - modified) / 60000);
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 48) return `${hours}h ago`;
  return new Date(modified).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

function cleanFileLabel(file: instructions.File): string {
  const raw = file.label.trim();
  if (raw === 'Orchestrator note') return 'Built-in prompt';
  if (raw === 'Orchestrator project memory') return 'Project memory';
  return raw
    .replace(/^Rule:\s*/i, '')
    .replace(/^Imported:\s*/i, '')
    .replace(file.group === 'Global' ? /^Global\s+/i : /^$/, '');
}

function activeCount(source: instructions.Source): number {
  return source.files.filter((file) => file.exists || file.warning).length;
}

function FileRow({ file, isLight, open, onToggle }: { file: instructions.File; isLight: boolean; open: boolean; onToggle: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const strong = isLight ? 'text-black/90' : 'text-white/90';
  const expandable = file.exists && Boolean(file.content);
  const displayLabel = cleanFileLabel(file);

  const run = async (action: (path: string) => Promise<void>) => {
    if (!file.path) return;
    setError(null);
    try {
      await action(file.path);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  };

  return (
    <div className="flex flex-col" title={file.path || undefined}>
      <Button
        onClick={expandable ? onToggle : undefined}
        variant={expandable ? 'ghost' : 'plain'}
        className="flex items-start gap-2.5 px-3.5 py-2.5 text-left"
      >
        <span className={`mt-[3px] shrink-0 transition-transform duration-150 ${open ? 'rotate-90' : ''} ${expandable ? muted : 'opacity-0'}`}>
          <ChevronRight size={12} strokeWidth={2} />
        </span>
        <div className="flex flex-col min-w-0 flex-1 gap-0.5">
          <div className="flex items-center gap-2 min-w-0">
            {file.warning && (
              <span className="text-amber-400 shrink-0">
                <CircleAlert size={13} strokeWidth={2} />
              </span>
            )}
            <span className={`text-[12.5px] font-medium tracking-tight truncate ${file.exists ? strong : muted}`}>{displayLabel}</span>
            {file.account && <span className={`shrink-0 text-[10.5px] font-normal tracking-tight ${muted}`}>{file.account}</span>}
          </div>
          {file.warning && file.note && (
            <span className={`text-[11px] tracking-tight leading-snug ${isLight ? 'text-amber-700' : 'text-amber-300/90'}`}>{file.note}</span>
          )}
        </div>
        <span className={`shrink-0 text-[11px] tracking-tight tabular-nums mt-[1px] ${muted}`}>
          {file.exists && file.path ? `${formatSize(file.size)}${file.modified ? ` · ${formatAge(file.modified)}` : ''}` : ''}
        </span>
      </Button>
      <AnimatePresence initial={false}>
        {open && expandable && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.18, ease: [0.16, 1, 0.3, 1] }}
            className="overflow-hidden"
          >
            <div className="px-3.5 pb-3 pl-[34px] flex flex-col gap-2">
              <pre
                className={`max-h-[320px] overflow-auto rounded-[10px] px-3 py-2.5 text-[11.5px] leading-[1.55] font-mono whitespace-pre-wrap break-words select-text ${
                  isLight ? 'bg-black/[0.04] text-black/80' : 'bg-black/30 text-white/80'
                }`}
              >
                {file.content}
                {file.truncated && <span className={muted}>{'\n\n'}… truncated, open file to view the rest</span>}
              </pre>
              {file.path && (
                <div className="flex items-center gap-1.5">
                  <Button variant="soft" tone="normal" className="h-[26px] px-2.5 rounded-full flex items-center gap-1.5 text-[11.5px] font-medium tracking-tight" onClick={() => void run(OpenPath)}>
                    <SquareArrowOutUpRight size={12} strokeWidth={2} />
                    Open
                  </Button>
                  <Button variant="soft" tone="normal" className="h-[26px] px-2.5 rounded-full flex items-center gap-1.5 text-[11.5px] font-medium tracking-tight" onClick={() => void run(RevealPath)}>
                    <FolderOpen size={12} strokeWidth={2} />
                    Show in folder
                  </Button>
                  {error && <span className="text-[11px] text-rose-400 truncate">{error}</span>}
                </div>
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

export function InstructionsSection({ isLight }: { isLight: boolean }) {
  const [projectList, setProjectList] = useState<projects.Project[]>([]);
  const [scope, setScope] = useState<string | null>(null);
  const [sources, setSources] = useState<instructions.Source[]>([]);
  const [driver, setDriver] = useState('claude');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    void Promise.all([ListProjects(), ActiveProject()])
      .then(([saved, active]) => {
        if (cancelled) return;
        setProjectList(saved ?? []);
        setScope(active?.path ?? GLOBAL_ONLY);
      })
      .catch(() => {
        if (!cancelled) setScope(GLOBAL_ONLY);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const load = useCallback(async () => {
    if (scope === null) return;
    setLoading(true);
    try {
      setSources((await InstructionSources(scope === GLOBAL_ONLY ? '' : scope)) ?? []);
      setError(null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setLoading(false);
    }
  }, [scope]);

  useEffect(() => {
    void load();
  }, [load]);

  const options = useMemo(
    () => [{ value: GLOBAL_ONLY, label: 'Global' }, ...projectList.map((project) => ({ value: project.path, label: project.name }))],
    [projectList],
  );

  const source = sources.find((item) => item.driver === driver);
  const groups = useMemo(() => {
    const files = (source?.files ?? []).filter((file) => file.exists || file.warning);
    const names = [...GROUP_ORDER, ...files.map((file) => file.group).filter((group) => !GROUP_ORDER.includes(group))];
    return names
      .map((name) => ({ name, title: GROUP_LABELS[name] ?? name, files: files.filter((file) => file.group === name) }))
      .filter((group) => group.files.length > 0);
  }, [source]);

  const warnings = sources.flatMap((item) => item.files.filter((file) => file.warning).map((file) => ({ driver: item.driver, name: item.name, file })));
  const muted = isLight ? 'text-black/45' : 'text-white/40';

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-2">
        <div className="flex-1 min-w-0">
          <Select value={scope ?? GLOBAL_ONLY} options={options} onChange={(value) => setScope(value)} />
        </div>
        <IconButton
          title="Refresh"
          aria-label="Refresh"
          onClick={() => void load()}
          size={34}
          variant="soft"
          tone="normal"
          className="shrink-0"
        >
          <span className={loading ? 'animate-spin' : ''}>
            <RefreshCw size={14} strokeWidth={2} />
          </span>
        </IconButton>
      </div>

      {warnings.length > 0 && (
        <div className={`flex flex-col gap-1 px-3.5 py-2.5 rounded-[12px] ${isLight ? 'bg-amber-500/10' : 'bg-amber-500/10'}`}>
          {warnings.map(({ driver: owner, name, file }) => (
            <Button
              key={file.id}
              variant="plain"
              onClick={() => {
                setDriver(owner);
                setOpenId(file.id);
              }}
              className={`flex items-start gap-2 text-left text-[11.5px] leading-snug ${isLight ? 'text-amber-800' : 'text-amber-200/90'}`}
            >
              <span className="mt-[2px] shrink-0">
                <CircleAlert size={12} strokeWidth={2} />
              </span>
              <span>
                <span className="font-semibold">{name}{file.account ? ` · ${file.account}` : ''}:</span> {file.note}
              </span>
            </Button>
          ))}
        </div>
      )}

      <div className="flex items-center gap-4 px-1 overflow-x-auto">
        {sources.map((item) => {
          const selected = item.driver === driver;
          const icon = providerIcon(item.driver, isLight);
          const count = activeCount(item);
          return (
            <Button
              key={item.driver}
              variant="plain"
              onClick={() => setDriver(item.driver)}
              className={`flex items-center gap-1.5 text-[12px] tracking-tight shrink-0 transition-colors ${
                selected
                  ? isLight
                    ? 'text-black font-medium'
                    : 'text-white font-medium'
                  : isLight
                    ? 'text-black/45 hover:text-black/75'
                    : 'text-white/40 hover:text-white/70'
              }`}
            >
              {icon && (
                <img
                  src={icon}
                  alt=""
                  className={`w-[13px] h-[13px] object-contain ${selected ? 'opacity-100' : 'opacity-60'}`}
                  draggable={false}
                />
              )}
              <span>{item.name}</span>
              {count > 0 && <span className={`tabular-nums text-[10.5px] ${muted}`}>{count}</span>}
            </Button>
          );
        })}
      </div>

      {error && <span className="text-[11.5px] text-rose-400">{error}</span>}

      {groups.map((group) => (
        <SettingsGroup key={group.name} title={group.title} isLight={isLight}>
          {group.files.map((file) => (
            <FileRow
              key={file.id}
              file={file}
              isLight={isLight}
              open={openId === file.id}
              onToggle={() => setOpenId((current) => (current === file.id ? null : file.id))}
            />
          ))}
        </SettingsGroup>
      ))}

      {source && groups.length === 0 && !loading && (
        <span className={`px-1 text-[12px] ${muted}`}>No instruction files for {source.name}.</span>
      )}
    </div>
  );
}
