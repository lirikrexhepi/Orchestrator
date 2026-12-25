import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { LegendList, type LegendListRef } from '@legendapp/list/react';
import { AgentStreamBlock } from './types';
import { UserChatBubble } from './UserChatBubble';
import { UserTurnMenu } from './UserTurnMenu';
import { ThinkingBlock } from './ThinkingBlock';
import { BashTool } from './BashTool';
import { SearchTool } from './SearchTool';
import { ToolGroup } from './ToolGroup';
import { EditTool } from './EditTool';
import { TodoTool } from './TodoTool';
import { PlanTool } from './PlanTool';
import { QuestionTool } from './QuestionTool';
import { ApprovalCard } from './ApprovalCard';
import { McpAppCard } from './McpAppCard';
import { SecretRequestCard } from './SecretRequestCard';
import { MediaBlock } from './MediaBlock';
import { FileLocatorContext, MarkdownText } from './MarkdownText';
import { locateFile } from './filePaths';
import { midTaskReplyIds } from './midTask';
import { SubagentFeedRow } from './WorkspacePanel';
import { NoticeDivider } from './NoticeDivider';
import { MessageTimestamp } from './MessageTimestamp';
import { MaterialIcon } from '../common/icons';
import { ArtifactContextMenu, ArtifactContextState, getAppArtifactActions } from '../common/ArtifactContextMenu';
import { openArtifact } from '../overlay/artifactStore';
import { RespondToApproval, RespondToQuestion } from '../../../wailsjs/go/main/App';
import { buildFeedSegments, FeedSegment } from './feedTurns';
import { ChangesCard, WorkedFor, WorkingHeader } from './TurnParts';
import { PlainSegment, ROW_DOT_Y, TEXT_DOT_Y, TimelineAnimateContext, TimelineNode, TimelineSegment } from './Timeline';

const CARD_TYPES = new Set<AgentStreamBlock['type']>(['text', 'tool_question', 'approval_request', 'secret_request', 'tool_plan', 'tool_todo', 'mcp_app', 'browser_screenshot', 'media']);

const isTimelineSegment = (segment: FeedSegment) =>
  segment.kind === 'run' ||
  segment.kind === 'worked' ||
  segment.kind === 'working' ||
  (segment.kind === 'block' && segment.block.type !== 'user' && segment.block.type !== 'notice');

const segmentDotY = (segment: FeedSegment) =>
  segment.kind === 'block' ? TEXT_DOT_Y : ROW_DOT_Y;

export interface VirtualFeedOptions {
  className?: string;
  style?: React.CSSProperties;
  itemClassName?: string;
  footer?: React.ReactNode;
  onScrollElement?: (element: HTMLElement | null) => void;
}

export interface AgentSessionFeedProps {
  blocks: AgentStreamBlock[];
  virtual?: VirtualFeedOptions;
  threadId?: string;
  workspaceCwd?: string;
  className?: string;
  modelId?: string;
  driver?: string;
  onApprovePlan?: (blockId: string) => void;
  onAnswerQuestion?: (blockId: string, answers: string[]) => void;
  onSkipQuestion?: (blockId: string) => void;
  onDeleteTurn?: (turnId: string) => Promise<void> | void;
  onRespondApproval?: (requestId: string, decision: string) => void;
  onFileClick?: (path: string) => void;
  isActive?: boolean;
  isWorking?: boolean;
  onLoadEarlier?: () => void;
  onOpenSubagent?: (id: string) => void;
  hasEarlier?: boolean;
  loadingEarlier?: boolean;
}

type Handlers = Omit<AgentSessionFeedProps, 'blocks' | 'className' | 'isActive' | 'isWorking'>;

interface FeedBlockProps {
  block: AgentStreamBlock;
  isLatestText: boolean;
  isReply: boolean;
  isActive: boolean;
  defaultDriver?: string;
  defaultModel?: string;
  handlers: React.MutableRefObject<Handlers>;
}

const BrowserScreenshotPreview = React.memo(function BrowserScreenshotPreview({
  dataUrl,
  url,
  width,
  height,
}: {
  dataUrl: string;
  url?: string;
  width?: number;
  height?: number;
}) {
  const [copied, setCopied] = useState(false);
  const [menu, setMenu] = useState<ArtifactContextState | null>(null);
  const title = url || 'Browser Screenshot';

  const handleCopy = async (e: React.MouseEvent) => {
    e.stopPropagation();
    const fn = getAppArtifactActions()?.CopyImageToClipboard;
    if (!fn) return;
    try {
      await fn(dataUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch (err) {
      console.error('Copy screenshot failed:', err);
    }
  };

  return (
    <>
      <div
        onContextMenu={(e) => {
          e.preventDefault();
          e.stopPropagation();
          setMenu({ x: e.clientX, y: e.clientY, dataUrl, title, isImage: true });
        }}
        className="flex flex-col items-start gap-1 py-0.5 select-none"
      >
        <div
          onClick={() => openArtifact({ dataUrl, title })}
          title="Open in Artifact Viewer"
          className="group relative overflow-hidden rounded-lg border border-white/10 bg-black/25 transition-all duration-150 cursor-pointer"
        >
          <img
            src={dataUrl}
            alt={url ? `Browser screenshot of ${url}` : 'Browser screenshot'}
            draggable={false}
            className="block rounded-lg object-contain transition-all duration-150 max-w-[260px] max-h-[170px] opacity-90 group-hover:opacity-100"
          />
          <div className="absolute top-1.5 right-1.5 flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity duration-150">
            <button
              type="button"
              onClick={handleCopy}
              title={copied ? 'Copied' : 'Copy Image'}
              aria-label="Copy Image"
              className="h-6 px-1.5 rounded-[6px] bg-black/75 hover:bg-black/90 border border-white/15 text-white/85 hover:text-white flex items-center gap-1 text-[10px] font-medium cursor-pointer"
            >
              <MaterialIcon name={copied ? 'check' : 'content_copy'} className="text-[12px]" />
            </button>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                openArtifact({ dataUrl, title });
              }}
              title="Open in Viewer"
              aria-label="Open in Viewer"
              className="w-6 h-6 rounded-[6px] bg-black/75 hover:bg-black/90 border border-white/15 text-white/85 hover:text-white flex items-center justify-center cursor-pointer"
            >
              <MaterialIcon name="open_in_full" className="text-[12px]" />
            </button>
          </div>
        </div>
        {(url || (width && height)) && (
          <span className="text-[11px] font-mono text-white/35 truncate max-w-full">
            {url || ''}
            {width && height ? `${url ? ' · ' : ''}${width}×${height}` : ''}
          </span>
        )}
      </div>
      <ArtifactContextMenu menu={menu} onClose={() => setMenu(null)} />
    </>
  );
});

/**
 * One feed entry. Memoised on the block object itself, so a streaming token
 * re-renders only the block it lands in, not the whole transcript. Callbacks
 * are read through a ref so their identity never defeats the memo.
 */
const FeedBlock = React.memo(function FeedBlock({
  block,
  isLatestText,
  isReply,
  isActive,
  defaultDriver,
  defaultModel,
  handlers,
}: FeedBlockProps) {
  const h = handlers.current;
  switch (block.type) {
    case 'user':
      return (
        <UserTurnMenu turnId={block.pending ? undefined : block.turnId} getDelete={() => handlers.current.onDeleteTurn}>
          <UserChatBubble message={block.content} timestamp={block.timestamp} files={block.files} />
        </UserTurnMenu>
      );

    case 'notice':
      return <NoticeDivider label={block.label} icon={block.icon} />;

    case 'text': {
      const tone = block.variant === 'error' ? 'text-rose-300' : 'text-current';
      const cursor = block.isStreaming && (
        <span className="inline-block w-1.5 h-3 bg-current ml-1 animate-pulse align-middle opacity-70" />
      );
      const blockDriver = block.driver || defaultDriver;
      const blockModel = block.model || defaultModel;
      const stamp = (
        <MessageTimestamp
          timestamp={block.timestamp}
          content={block.content}
          driver={blockDriver}
          model={blockModel}
          isStreaming={block.isStreaming}
        />
      );
      return (
        <div className={`text-[12.5px] font-normal font-(family-name:--app-font) ${tone} leading-relaxed pl-0.5 select-text`}>
          {isReply ? (
            <div className="w-fit max-w-full rounded-[18px] rounded-bl-[6px] bg-current/[0.09] px-4 py-1.5 mb-1">
              <MarkdownText content={block.content} />
              {cursor}
            </div>
          ) : (
            <>
              <MarkdownText content={block.content} />
              {cursor}
            </>
          )}
          {stamp}
        </div>
      );
    }

    case 'thinking':
      return (
        <ThinkingBlock
          isThinking={block.isThinking}
          thoughtText={block.thoughtText}
          durationSeconds={block.durationSeconds}
        />
      );

    case 'tool_group':
      return (
        <ToolGroup
          title={block.title}
          summary={block.summary}
          items={block.items}
          driver={block.driver || defaultDriver}
        />
      );

    case 'tool_bash':
      return (
        <BashTool
          command={block.command}
          summary={block.summary}
          output={block.output}
          status={block.status}
          exitCode={block.exitCode}
        />
      );

    case 'tool_search':
      return (
        <SearchTool
          files={block.files}
          query={block.query}
          summary={block.summary}
          isSearching={block.isSearching}
          onFileClick={(path) => handlers.current.onFileClick?.(path)}
        />
      );

    case 'tool_edit':
      return (
        <EditTool
          filePath={block.filePath}
          additions={block.additions}
          deletions={block.deletions}
          diffLines={block.diffLines}
          toolName={block.toolName}
          status={block.status}
        />
      );

    case 'tool_todo':
      return <TodoTool title={block.title} todos={block.todos} />;

    case 'tool_plan':
      return (
        <PlanTool
          planFile={block.planFile}
          title={block.title}
          summary={block.summary}
          approved={block.approved}
          blockId={block.id}
          onApproveBlock={(id) => handlers.current.onApprovePlan?.(id)}
        />
      );

    case 'tool_question':
      return (
        <QuestionTool
          questionNumber={block.questionNumber}
          totalQuestions={block.totalQuestions}
          question={block.question}
          options={block.options}
          items={block.items}
          answered={block.answered}
          selectedAnswer={block.selectedAnswer}
          blockId={block.id}
          onAnswerBlock={async (blockId, answers) => {
            const { onAnswerQuestion, threadId } = handlers.current;
            if (onAnswerQuestion) {
              onAnswerQuestion(blockId, answers);
            } else if (threadId) {
              try {
                await RespondToQuestion(threadId, blockId.replace(/^question-/, ''), answers);
              } catch (err) {
                console.error('Failed to respond to question:', err);
              }
            }
          }}
          onSkipBlock={async (blockId) => {
            const { onSkipQuestion, threadId } = handlers.current;
            if (onSkipQuestion) {
              onSkipQuestion(blockId);
            } else if (threadId) {
              try {
                await RespondToQuestion(threadId, blockId.replace(/^question-/, ''), []);
              } catch (err) {
                console.error('Failed to skip question:', err);
              }
            }
          }}
        />
      );

    case 'approval_request':
      return (
        <ApprovalCard
          requestID={block.requestID}
          title={block.title}
          detail={block.detail}
          options={block.options}
          status={block.status}
          decision={block.decision}
          onRespond={async (decision) => {
            const { onRespondApproval, threadId } = handlers.current;
            if (onRespondApproval) {
              await onRespondApproval(block.requestID, decision);
            } else if (threadId) {
              try {
                await RespondToApproval(threadId, block.requestID, decision);
              } catch (err) {
                console.error('Failed to respond to approval:', err);
                throw err;
              }
            }
          }}
        />
      );

    case 'secret_request':
      return (
        <SecretRequestCard
          requestId={block.requestId}
          name={block.name}
          description={block.description}
          placeholder={block.placeholder}
          envVar={block.envVar}
          status={block.status}
        />
      );

    case 'subagent':
      return (
        <SubagentFeedRow
          agent={block}
          driver={block.driver || defaultDriver}
          modelId={block.model || defaultModel}
          onOpen={(agentId) => handlers.current.onOpenSubagent?.(agentId)}
        />
      );

    case 'mcp_app':
      return (
        <McpAppCard
          resourceUri={block.resourceUri}
          htmlContent={block.htmlContent}
          toolName={block.toolName}
          rawOutput={block.rawOutput}
          driver={block.driver || defaultDriver}
        />
      );

    case 'browser_screenshot':
      return (
        <BrowserScreenshotPreview
          dataUrl={block.dataUrl}
          url={block.url}
          width={block.width}
          height={block.height}
        />
      );

    case 'media':
      return (
        <MediaBlock
          threadId={handlers.current.threadId}
          items={block.items}
          caption={block.caption}
        />
      );

    default:
      return null;
  }
});

/**
 * AgentSessionFeed Component
 * Dynamic dispatcher that renders a stream of CLI / AI SDK events into their respective glass UI components.
 */
const AgentSessionFeedImpl: React.FC<AgentSessionFeedProps> = ({
  blocks,
  className = '',
  isActive = true,
  isWorking,
  modelId,
  driver,
  virtual,
  onLoadEarlier,
  hasEarlier,
  loadingEarlier,
  ...handlerProps
}) => {
  const handlers = React.useRef<Handlers>(handlerProps);
  handlers.current = handlerProps;

  const lastTextId = React.useMemo(() => {
    if (isWorking) return null;
    for (let i = blocks.length - 1; i >= 0; i--) {
      if (blocks[i].type === 'text') return blocks[i].id;
    }
    return null;
  }, [blocks, isWorking]);

  const replyIds = React.useMemo(() => midTaskReplyIds(blocks), [blocks]);
  const blocksRef = React.useRef(blocks);
  blocksRef.current = blocks;
  const locate = useCallback((file: string) => locateFile(blocksRef.current, file), []);

  const segments = React.useMemo(
    () => buildFeedSegments(blocks, isWorking),
    [blocks, isWorking]
  );

  const renderBlock = (block: AgentStreamBlock) => {
    const node = (
      <FeedBlock
        key={block.id}
        block={block}
        isLatestText={block.id === lastTextId}
        isReply={replyIds.has(block.id)}
        isActive={isActive}
        defaultDriver={driver}
        defaultModel={modelId}
        handlers={handlers}
      />
    );
    return CARD_TYPES.has(block.type) ? <TimelineNode key={block.id}>{node}</TimelineNode> : node;
  };

  const renderSequence = (items: AgentStreamBlock[]) => {
    const out: React.ReactNode[] = [];
    let run: AgentStreamBlock[] = [];
    const flush = () => {
      if (run.length === 0) return;
      out.push(
        <div key={`run-${run[0].id}`} className="flex flex-col">
          {run.map(renderBlock)}
        </div>,
      );
      run = [];
    };
    for (const block of items) {
      if (block.type === 'text' || block.type === 'tool_question' || block.type === 'approval_request') {
        flush();
        out.push(renderBlock(block));
      } else {
        run.push(block);
      }
    }
    flush();
    return out;
  };

  const [drawLines, setDrawLines] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setDrawLines(true), 900);
    return () => window.clearTimeout(timer);
  }, []);

  const renderSegment = (segment: FeedSegment) => {
        switch (segment.kind) {
          case 'block':
            return <React.Fragment key={segment.key}>{renderBlock(segment.block)}</React.Fragment>;
          case 'run':
            return (
              <div key={segment.key} className="flex flex-col">
                {segment.blocks.map(renderBlock)}
              </div>
            );
          case 'working':
            return (
              <TimelineNode key={segment.key} y={ROW_DOT_Y} tone="running">
                <WorkingHeader startedAt={segment.startedAt} />
              </TimelineNode>
            );
          case 'worked':
            return (
              <TimelineNode key={segment.key} y={ROW_DOT_Y}>
                <WorkedFor seconds={segment.seconds}>{renderSequence(segment.blocks)}</WorkedFor>
              </TimelineNode>
            );
          case 'changes':
            return <ChangesCard key={segment.key} edits={segment.edits} workspaceCwd={handlers.current.workspaceCwd} />;
          default:
            return null;
        }
  };

  const renderRow = (segment: FeedSegment, index: number, list: FeedSegment[], segmentClass: string) => {
    const body = <div className="w-full flex flex-col">{renderSegment(segment)}</div>;
    if (!isTimelineSegment(segment)) return (
        <PlainSegment key={segment.key} className={segmentClass}>
          {body}
        </PlainSegment>
      );
    return (
      <TimelineSegment
        key={segment.key}
        className={segmentClass}
        connectUp={index > 0 && isTimelineSegment(list[index - 1])}
        connectDown={index < list.length - 1 && isTimelineSegment(list[index + 1])}
        dotY={segmentDotY(segment)}
      >
        {body}
      </TimelineSegment>
    );
  };

  const listRef = useRef<LegendListRef | null>(null);
  const onScrollElement = virtual?.onScrollElement;
  useLayoutEffect(() => {
    if (!onScrollElement) return;
    onScrollElement(listRef.current?.getScrollableNode() ?? null);
    return () => onScrollElement(null);
  }, [onScrollElement]);

  const lastStartReachedRef = useRef(0);
  useEffect(() => {
    lastStartReachedRef.current = 0;
  }, [handlerProps.threadId]);

  const handleStartReached = useCallback(() => {
    if (!hasEarlier || loadingEarlier || !onLoadEarlier) return;
    const now = Date.now();
    if (now - lastStartReachedRef.current < 500) return;
    lastStartReachedRef.current = now;
    onLoadEarlier();
  }, [hasEarlier, loadingEarlier, onLoadEarlier]);

  const prevBlocksMetaRef = useRef<{ firstId?: string; len: number }>({
    firstId: blocks[0]?.id,
    len: blocks.length,
  });
  const preCommitScrollRef = useRef<{ scrollTop: number; scrollHeight: number; isPrepend: boolean } | null>(null);

  if (virtual) {
    const prevMeta = prevBlocksMetaRef.current;
    const currFirstId = blocks[0]?.id;
    const isPrepend =
      Boolean(prevMeta.firstId) &&
      blocks.length > prevMeta.len &&
      currFirstId !== prevMeta.firstId &&
      blocks.some((b) => b.id === prevMeta.firstId);
    const el = listRef.current?.getScrollableNode();
    if (isPrepend && el) {
      preCommitScrollRef.current = {
        scrollTop: el.scrollTop,
        scrollHeight: el.scrollHeight,
        isPrepend: true,
      };
    } else {
      preCommitScrollRef.current = null;
    }
  }

  useLayoutEffect(() => {
    prevBlocksMetaRef.current = {
      firstId: blocks[0]?.id,
      len: blocks.length,
    };
    const snap = preCommitScrollRef.current;
    preCommitScrollRef.current = null;
    if (!snap?.isPrepend) return;
    const el = listRef.current?.getScrollableNode();
    if (!el) return;
    const delta = el.scrollHeight - snap.scrollHeight;
    // Fallback only if LegendList MVCP has not already adjusted scrollTop for the prepend.
    if (delta > 1 && snap.scrollTop > 0 && Math.abs(el.scrollTop - snap.scrollTop) <= 1) {
      el.scrollTop = snap.scrollTop + delta;
    }
  }, [blocks]);

  const itemClassName = virtual?.itemClassName;
  const workspaceCwd = handlerProps.workspaceCwd;
  const extraData = useMemo(
    () => ({ segments, replyIds, lastTextId, drawLines, isActive, driver, modelId, itemClassName, workspaceCwd }),
    [segments, replyIds, lastTextId, drawLines, isActive, driver, modelId, itemClassName, workspaceCwd],
  );

  if (virtual) {
    return (
      <FileLocatorContext.Provider value={locate}>
      <TimelineAnimateContext.Provider value={drawLines}>
        <LegendList
          ref={listRef}
          className={virtual.className}
          style={virtual.style}
          data={segments}
          keyExtractor={(segment) => segment.key}
          renderItem={({ item, index }) => (
            <div className={virtual.itemClassName}>{renderRow(item, index, segments, 'w-full')}</div>
          )}
          extraData={extraData}
          estimatedItemSize={140}
          drawDistance={1200}
          recycleItems={false}
          initialScrollAtEnd
          maintainVisibleContentPosition={{ data: true, size: true }}
          onStartReached={hasEarlier && !loadingEarlier && onLoadEarlier ? handleStartReached : undefined}
          onStartReachedThreshold={0.1}
          ListHeaderComponent={
            loadingEarlier ? (
              <div className={virtual.itemClassName}>
                <NoticeDivider label="Loading earlier messages" />
              </div>
            ) : hasEarlier && onLoadEarlier ? (
              <div className={`${virtual.itemClassName || ''} flex justify-center py-2`}>
                <button
                  type="button"
                  onClick={onLoadEarlier}
                  className="px-3 py-1 rounded-full text-[11px] font-medium font-(family-name:--app-font) bg-current/[0.06] hover:bg-current/[0.12] text-current/60 hover:text-current/90 transition-colors cursor-pointer"
                >
                  Load earlier messages
                </button>
              </div>
            ) : undefined
          }
          ListFooterComponent={
            <div className={virtual.itemClassName}>
              {virtual.footer}
              <div className="h-[200px] shrink-0 pointer-events-none" aria-hidden="true" />
            </div>
          }
        />
      </TimelineAnimateContext.Provider>
      </FileLocatorContext.Provider>
    );
  }

  return (
    <FileLocatorContext.Provider value={locate}>
      <TimelineAnimateContext.Provider value={drawLines}>
    <div className={`flex flex-col ${className}`}>
      {segments.map((segment, index) => renderRow(segment, index, segments, 'feed-segment w-full'))}
      <div className="h-[200px] shrink-0 pointer-events-none" aria-hidden="true" />
    </div>
    </TimelineAnimateContext.Provider>
      </FileLocatorContext.Provider>
  );
};

export const AgentSessionFeed = React.memo(AgentSessionFeedImpl);
AgentSessionFeed.displayName = 'AgentSessionFeed';
