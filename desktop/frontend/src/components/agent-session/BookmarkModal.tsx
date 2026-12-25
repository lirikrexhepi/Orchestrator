import { Button, IconButton, TextField } from '../../kit';
import React, { useState, useRef, useEffect } from 'react';
import { X, Trash2, Check, Globe } from '../common/icons';
import { GlassSquircle } from '../../ui/glass/GlassSquircle';
import { useTheme } from '../../themes';
import { getDomain, getFaviconUrl } from './useWebBookmarks';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';

export interface BookmarkModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSave: (data: { title: string; url: string; project?: string | null }) => void;
  onDelete?: () => void;
  initialData?: {
    id?: string;
    title?: string;
    url?: string;
    project?: string | null;
  };
  currentProjectName?: string | null;
  availableProjects?: string[];
  isEditing?: boolean;
}

export const BookmarkModal: React.FC<BookmarkModalProps> = ({
  isOpen,
  onClose,
  onSave,
  onDelete,
  initialData,
  currentProjectName,
  availableProjects = [],
  isEditing = false,
}) => {
  const { currentTheme } = useTheme();
  useSuppressNativeBrowser(isOpen);
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';

  const [url, setUrl] = useState(() => initialData?.url || 'https://');
  const [title, setTitle] = useState(() => initialData?.title || '');
  const [scopeType, setScopeType] = useState<'universal' | 'project'>(() =>
    initialData?.project ? 'project' : 'universal',
  );
  const [selectedProject, setSelectedProject] = useState<string>(
    () => initialData?.project || currentProjectName || availableProjects[0] || '',
  );

  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const timer = setTimeout(() => {
      if (inputRef.current) {
        inputRef.current.focus();
        inputRef.current.select();
      }
    }, 50);
    return () => clearTimeout(timer);
  }, []);

  if (!isOpen) return null;

  const handleSubmit = (e?: React.FormEvent) => {
    if (e) {
      e.preventDefault();
      e.stopPropagation();
    }
    const cleanUrl = url.trim();
    if (!cleanUrl || cleanUrl === 'https://' || cleanUrl === 'http://') return;

    const cleanTitle = title.trim() || getDomain(cleanUrl) || cleanUrl;
    const finalProject =
      scopeType === 'project' ? (selectedProject.trim() || currentProjectName || null) : null;

    onSave({
      title: cleanTitle,
      url: cleanUrl,
      project: finalProject,
    });
    onClose();
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    e.stopPropagation();
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      handleSubmit();
    }
  };

  const favicon = url && url !== 'https://' && url !== 'http://' ? getFaviconUrl(url) : null;
  const projectName = currentProjectName || selectedProject || 'Project';

  return (
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center p-4 bg-black/60 backdrop-blur-md animate-in fade-in duration-150"
      onClick={onClose}
      onKeyDown={handleKeyDown}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        onKeyDown={(e) => e.stopPropagation()}
        className="w-full max-w-[340px]"
      >
        <GlassSquircle
          radius={22}
          fill={isLight ? 'rgba(255, 255, 255, 0.94)' : 'linear-gradient(135deg, #0B0A09 0%, #191616 100%)'}
          frost={20}
          border={{
            strokeWidth: 1,
            align: 'inside',
            gradient: isLight
              ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.22) 0%, rgba(0, 0, 0, 0.05) 25%, rgba(0, 0, 0, 0) 45%, rgba(0, 0, 0, 0) 55%, rgba(0, 0, 0, 0.04) 75%, rgba(0, 0, 0, 0.16) 100%)'
              : 'linear-gradient(135deg, rgba(255, 255, 255, 0.40) 0%, rgba(255, 255, 255, 0.08) 25%, rgba(255, 255, 255, 0) 45%, rgba(255, 255, 255, 0) 55%, rgba(255, 255, 255, 0.06) 75%, rgba(255, 255, 255, 0.28) 100%)',
          }}
          style={{
            borderRadius: 22,
            padding: '16px 18px',
            boxShadow: isLight
              ? '0 16px 40px rgba(0, 0, 0, 0.12)'
              : '0 20px 48px rgba(0, 0, 0, 0.7)',
          }}
          className="flex flex-col gap-3.5 select-none font-(family-name:--app-font)"
        >
          {/* Header Bar */}
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <div className="w-5 h-5 rounded-[6px] flex items-center justify-center bg-white/10 overflow-hidden shrink-0">
                {favicon ? (
                  <img
                    src={favicon}
                    alt=""
                    className="w-3.5 h-3.5 object-contain"
                    onError={(e) => {
                      (e.currentTarget as HTMLElement).style.display = 'none';
                    }}
                  />
                ) : (
                  <Globe size={13} strokeWidth={1.8} className="text-white/60" />
                )}
              </div>
              <span className={`text-[13px] font-semibold tracking-tight ${isLight ? 'text-black/90' : 'text-white/90'}`}>
                {isEditing ? 'Edit Bookmark' : 'Add Bookmark'}
              </span>
            </div>

            <div className="flex items-center gap-1">
              {isEditing && onDelete && (
                <IconButton
                  onClick={() => {
                    onDelete();
                    onClose();
                  }}
                  title="Delete bookmark"
                  size={24}
                  tone="inherit"
                  className="text-rose-400/70"
                >
                  <Trash2 size={13} strokeWidth={1.8} />
                </IconButton>
              )}
              <IconButton
                onClick={onClose}
                title="Close"
                size={24}
                tone="faint"
              >
                <X size={14} strokeWidth={2} />
              </IconButton>
            </div>
          </div>

          {/* Clean Glass Input Fields */}
          <div className="flex flex-col gap-2">
            {/* URL Input */}
            <div className="relative flex items-center">
              <TextField
                ref={inputRef}
                type="text"
                value={url}
                placeholder="https://..."
                onChange={(e) => {
                  setUrl(e.target.value);
                  if (!title) {
                    const d = getDomain(e.target.value);
                    if (d && d !== 'https://' && d !== 'http://') {
                      setTitle(d);
                    }
                  }
                }}
                onKeyDown={handleKeyDown}
                className="w-full h-[34px] px-3 rounded-[11px] text-[12.5px] font-mono tracking-tight select-text"
              />
            </div>

            {/* Title / Name Input */}
            <div className="relative flex items-center">
              <TextField
                type="text"
                value={title}
                placeholder="Name (optional)"
                onChange={(e) => setTitle(e.target.value)}
                onKeyDown={handleKeyDown}
                className="w-full h-[34px] px-3 rounded-[11px] text-[12.5px] font-medium tracking-tight select-text"
              />
            </div>
          </div>

          {/* Minimal 2-Way Scope Pill */}
          <div
            className={`grid grid-cols-2 p-0.5 rounded-[10px] border ${
              isLight ? 'bg-black/[0.04] border-black/[0.06]' : 'bg-white/[0.04] border-white/[0.06]'
            }`}
          >
            <Button
              onClick={() => setScopeType('universal')}
              variant="ghost"
              tone="muted"
              selected={scopeType === 'universal'}
              className="py-1 rounded-[8px] text-[11px] font-medium text-center"
            >
              Universal
            </Button>
            <Button
              onClick={() => setScopeType('project')}
              variant="ghost"
              tone="muted"
              selected={scopeType === 'project'}
              className="py-1 rounded-[8px] text-[11px] font-medium text-center truncate px-2"
            >
              {projectName}
            </Button>
          </div>

          {/* Submit Action */}
          <Button
            onClick={() => handleSubmit()}
            variant="solid"
            className="w-full h-[34px] rounded-[11px] flex items-center justify-center gap-1.5 text-[12.5px] font-semibold"
          >
            <Check size={14} strokeWidth={2.5} />
            <span>{isEditing ? 'Save' : 'Add'}</span>
          </Button>
        </GlassSquircle>
      </div>
    </div>
  );
};
