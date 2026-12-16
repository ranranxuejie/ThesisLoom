// 组件间共享的 props 契约。AppShell 与各子组件必须严格按此实现。
import type {
  BoardTask,
  ConsoleTab,
  ContextMetrics,
  EpisodicEntry,
  HarnessStats,
  InboxMessage,
  InboxMode,
  MemoryRule,
  PaperMode,
  PlanStep,
  ProjectSummary,
  RuntimeModelSettings,
  SectionHandoff,
  StudioEvent,
  StudioView,
  StudioWorkspacePayload,
  SubagentState,
  ToolCallRecord,
  TracesPayload,
} from "./types";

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
}

export interface StudioActions {
  refresh: (targetProject?: string) => Promise<void>;
  /** mode: steer=下一步生效 / queue=下一轮 / interrupt=立即打断；空闲时忽略该参数 */
  sendChat: (text: string, mode?: InboxMode) => Promise<void>;
  retryLast: () => Promise<void>;
  cancel: () => void;
  switchProject: (name: string) => Promise<void>;
  createProject: (name: string) => Promise<void>;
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
}

export interface StudioModel {
  state: StudioDerived;
  actions: StudioActions;
  runtime: RuntimeModelSettings;
  theme: "mono-light" | "mono-dark";
  onToggleTheme: () => void;
  onOpenSettings: () => void;
  onOpenProfile: () => void;
  onOpenMaterials: () => void;
  desktopShell: boolean;
}

// ---------- 子组件 props ----------

export interface LeftSidebarProps {
  model: StudioModel;
  projects: ProjectSummary[];
  collapsed: boolean;
  onToggleCollapse: () => void;
  onOpenPalette: () => void;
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
  onOpenSettings: () => void;
  onOpenProfile: () => void;
  onToggleTheme: () => void;
  onNewProject: () => void;
  onRefresh: () => void;
  onRetryLast: () => void;
}
