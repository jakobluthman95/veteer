export {
  BoardService,
  BrowserService,
  DocsService,
  HistoryService,
  NotionService,
  CodeReviewService,
  PRService,
  ReviewService,
  SetupService,
  ShareService,
  TerminalService,
  TicketService,
  UpdateService,
} from "../../bindings/github.com/jakobluthman95/veteer/desktop";
export type {
  AgentUse,
  PageServer,
  ServerFolder,
  BoardFile,
  BoardList,
  DiffView,
  Doc,
  DocFile,
  PushPlanView,
  PushResultView,
  SharePlanView,
  SubmitResult,
  ConnectPlanView,
  CLIState,
  DocsFolder,
  PathPlan,
  Locations,
  CodeSession,
  FileVersions,
  PRInfo,
  RepoStatus,
  HelpPage,
  Target,
  Statuses,
  Version,
  UpdateState,
  AgentReviewStart,
  RepoReviewInstructions,
  RequestView,
  Requests as ReviewRequests,
  TerminalOptions,
  TerminalLink,
  TerminalChanges,
  TerminalPlace,
  LinkedDoc,
  ChangedFile,
  FollowedFile,
  Tickets,
  TicketPlaces,
  TicketSent,
  TicketTraces,
  TicketView as TicketDetails,
  FollowedBoard,
} from "../../bindings/github.com/jakobluthman95/veteer/desktop";
export type {
  Applied,
  Coverage,
  Excluded,
  Instruction,
  RepoField,
  Resolution,
  Risk,
  RuleProposal,
  Finding,
  Imported,
  Job as AgentReview,
  Standing,
  StaticFinding,
  StaticNote,
  Step as ReviewStep,
  Suggestion,
  Verdict,
  YourInstructions,
} from "../../bindings/github.com/jakobluthman95/veteer/internal/pr-review";
export type { PRWatch, PRWatchRepo, Snippet } from "../../bindings/github.com/jakobluthman95/veteer/internal/settings";
export type { Info as TerminalInfo, Look as TerminalLook } from "../../bindings/github.com/jakobluthman95/veteer/internal/terminal";
export type { Status as GitHubStatus } from "../../bindings/github.com/jakobluthman95/veteer/internal/ghcli";
export { State as GitHubState } from "../../bindings/github.com/jakobluthman95/veteer/internal/ghcli";
export type { Ticket, Board as JiraBoard, Move as TicketMove } from "../../bindings/github.com/jakobluthman95/veteer/internal/jira";
export type { Sent as TicketRequest, Progress as TicketProgress } from "../../bindings/github.com/jakobluthman95/veteer/internal/tickets";
export { Place as TicketPlace, Task as TicketTask } from "../../bindings/github.com/jakobluthman95/veteer/internal/tickets";
export type { Info as BoardInfo, Link as BoardLink } from "../../bindings/github.com/jakobluthman95/veteer/internal/board";
export type { PageStatus } from "../../bindings/github.com/jakobluthman95/veteer/internal/notion";
export type { Attachment, Comment, Review } from "../../bindings/github.com/jakobluthman95/veteer/internal/review";
export { Decision, Kind, Origin } from "../../bindings/github.com/jakobluthman95/veteer/internal/review";
export type {
  BaseChoice,
  FileChange,
  PR,
  PRFeedback,
  ReviewSummary,
  Rule,
  SnapshotInfo,
  Thread,
  ThreadComment,
} from "../../bindings/github.com/jakobluthman95/veteer/internal/codereview";
export type { Check } from "../../bindings/github.com/jakobluthman95/veteer/internal/setup";
export { CheckState } from "../../bindings/github.com/jakobluthman95/veteer/internal/setup";
export type { Status as AgentStatus, Step as ConnectStep } from "../../bindings/github.com/jakobluthman95/veteer/internal/connect";
export type { Topic as HelpTopic } from "../../bindings/github.com/jakobluthman95/veteer/internal/guide";
export type { Entry as ShareEntry } from "../../bindings/github.com/jakobluthman95/veteer/internal/share";

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "object" && err && "message" in err) return String((err as { message: unknown }).message);
  return String(err);
}

export type { Element as PageElement, Spot as PageSpot } from "../../bindings/github.com/jakobluthman95/veteer/internal/browser";
export type { Command as ServerCommand } from "../../bindings/github.com/jakobluthman95/veteer/internal/devserver";
