// 组件间共享的 props 契约。AppShell 与各子组件必须严格按此实现。
import type {
  AppSettings,
  Attachment,
  BoardTask,
  ConsoleTab,
  ContextMetrics,
  DocumentPayload,
  EpisodicEntry,
  HarnessStats,
  InboxMessage,
  InboxMode,
  MemoryRule,
  PaperMode,
  PlanStep,
  ProjectPreset,
  ProjectSummary,
  RuntimeModelSettings,
  SectionHandoff,
  Standard,
  StudioEvent,
  StudioView,
  StudioWorkspacePayload,
  SubagentState,
  ThemePreference,
  ToolCallRecord,
  TracesPayload,
} from "./types";
import type { Readiness } from "./readiness";

export interface StreamingState {
  /** 当前正在流式输出的 assistant 文本 */
  text: string;
  /** 当前正在流式输出的思考内容 */
  thinking: string;
  /** 一行活动描述，例如「正在调用 run_deep_research」 */
  activity: string;
  /** 本轮用户输入（用于乐观展示） */
  pendingUser?: string;
  startedAt?: number;
  /** 最近一次收到流式/工具/状态事件的时间戳（用于判断模型是否仍在活跃输出） */
  lastEventAt?: number;
}

export interface StudioDerived {
  ws: StudioWorkspacePayload | null;
  project: string;
  running: boolean;
  streaming: StreamingState;
  /** 本轮已发生的工具调用（实时，按 id upsert） */
  liveToolCalls: ToolCallRecord[];
  plan: PlanStep[];
  subagents: SubagentState[];
  context: ContextMetrics;
  harness: HarnessStats;
  memory: MemoryRule[];
  episodic: EpisodicEntry[];
  board: BoardTask[];
  inbox: InboxMessage[];
  handoffs: Record<string, SectionHandoff>;
  traces: TracesPayload | null;
  events: StudioEvent[];
  activeView: StudioView;
  consoleTab: ConsoleTab;
  error: string;
  /** v4：全局设置 / 附件 / 文档树 / 写作规范 */
  settings: AppSettings;
  attachments: Attachment[];
  activeAttachments: string[];
  document: DocumentPayload | null;
  standards: Standard[];
  uploading: string[];
  uploadProgress?: Record<string, number>;
  busyProject?: { action: "open" | "create" | "copy" | "delete"; name: string } | null;
  loadingWorkspace?: boolean;
}

export interface StudioActions {
  refresh: (targetProject?: string) => Promise<void>;
  refreshAnnotations: () => Promise<void>;
  /** mode: steer=下一步生效 / queue=下一轮 / interrupt=立即打断；空闲时忽略该参数 */
  sendChat: (text: string, mode?: InboxMode, attachmentIds?: string[]) => Promise<void>;
  retryLast: () => Promise<void>;
  cancel: () => void;
  switchProject: (name: string) => Promise<void>;
  createProject: (name: string, preset?: ProjectPreset) => Promise<void>;
  copyDemoProject: (name: string) => Promise<boolean>;
  deleteProject: (name: string) => Promise<void>;
  setMode: (mode: PaperMode) => Promise<void>;
  decidePatch: (patchId: string, decision: "accept" | "reject") => Promise<void>;
  runAction: (
    action: "deep_research" | "draft_all" | "peer_review" | "audit" | "figure",
    params?: Record<string, unknown>,
  ) => Promise<void>;
  saveRule: (ruleText: string, category: string, topicKey: string) => Promise<void>;
  removeRule: (ruleId: string) => Promise<void>;
  loadTraces: (traceId?: string) => Promise<void>;
  setView: (view: StudioView) => void;
  setConsoleTab: (tab: ConsoleTab) => void;
  toast: (msg: string) => void;
  // v4
  saveSettings: (patch: Partial<AppSettings>) => Promise<void>;
  uploadFiles: (files: File[]) => Promise<void>;
  describeAttachment: (id: string) => Promise<void>;
  deleteAttachment: (id: string) => Promise<void>;
  toggleActiveAttachment: (id: string) => Promise<void>;
  loadStandards: () => Promise<void>;
  saveStandard: (input: { id?: string; name: string; category: string; content: string; enabled?: boolean }) => Promise<void>;
  toggleStandard: (id: string, enabled: boolean) => Promise<void>;
  deleteStandard: (id: string) => Promise<void>;
  importStandard: (name: string, category: string, content: string) => Promise<void>;
  saveBlock: (blockId: string, content: string) => Promise<void>;
  saveSectionContent: (sectionId: string, title: string, content: string) => Promise<void>;
  insertHeading: (afterBlockId: string, title: string, level?: number) => Promise<void>;
  addSection: (title: string) => Promise<void>;
  deleteBlock: (blockId: string) => Promise<void>;
  detectStructure: (apply: boolean) => Promise<{ ok: boolean; sections: Array<{ title: string; intent: string }>; message?: string }>;
  writeDocument: (goal: string, targets?: string[]) => Promise<void>;
}

export interface StudioModel {
  state: StudioDerived;
  actions: StudioActions;
  runtime: RuntimeModelSettings;
  theme: "mono-light" | "mono-dark";
  themePref?: ThemePreference;
  onToggleTheme: () => void;
  onSetThemePref?: (pref: ThemePreference) => void;
  onOpenMaterials: () => void;
  desktopShell: boolean;
  settings: AppSettings;
  authUser?: string;
  publicMode?: boolean;
  isAdmin?: boolean;
  readiness: Readiness;
  onLogout?: () => void;
  onUpdateRuntime?: (patch: Partial<RuntimeModelSettings>) => void;
}

// ---------- 子组件 props ----------

export interface LeftSidebarProps {
  model: StudioModel;
  projects: ProjectSummary[];
  collapsed: boolean;
  onToggleCollapse: () => void;
  onNewProject?: () => void;
}

export interface ChatCenterProps {
  model: StudioModel;
  /** 中栏当前子视图为 chat 时渲染 */
  onOpenView: (view: StudioView) => void;
}

export interface RunConsoleProps {
  model: StudioModel;
  collapsed: boolean;
  onToggleCollapse: () => void;
}

export interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  projects: ProjectSummary[];
  currentProject: string;
  onOpenProject: (name: string) => void;
  onOpenView: (view: StudioView) => void;
  onToggleTheme: () => void;
  onNewProject: () => void;
  onRefresh: () => void;
  onRetryLast: () => void;
  onUpload: () => void;
}
