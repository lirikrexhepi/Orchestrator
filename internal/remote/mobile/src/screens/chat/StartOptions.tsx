import { ChevronDown, FolderGit2, Zap } from '../../icons'
import { ProjectIcon } from '../../components/ProjectIcon'

interface StartOptionsProps {
  projectName: string
  projectId?: string
  onProject: () => void
  autoApprove: boolean
  onAutoApprove: (next: boolean) => void
}

export function StartOptions({ projectName, projectId, onProject, autoApprove, onAutoApprove }: StartOptionsProps) {
  return (
    <div className="start-chips">
      <button className="start-chip" onClick={onProject} aria-label={`Project: ${projectName}. Change`}>
        <ProjectIcon projectId={projectId} size={17} fallback={<FolderGit2 size={17} strokeWidth={1.75} aria-hidden />} />
        <span>{projectName}</span>
        <ChevronDown size={14} strokeWidth={2} aria-hidden />
      </button>
      <button className="start-chip" role="switch" aria-checked={autoApprove} aria-label="Run without asking" onClick={() => onAutoApprove(!autoApprove)}>
        <Zap size={16} strokeWidth={1.75} aria-hidden />
        <span>{autoApprove ? 'Runs without asking' : 'Asks first'}</span>
      </button>
    </div>
  )
}
