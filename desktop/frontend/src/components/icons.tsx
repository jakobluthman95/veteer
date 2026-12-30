import type { ComponentType } from "react";
import * as P from "@phosphor-icons/react";

export type IconProps = {
  className?: string;
  bold?: boolean;
  "aria-label"?: string;
};

export type Icon = ComponentType<IconProps>;

function draw(Glyph: P.Icon, weight: P.IconWeight): Icon {
  return function DogumentorIcon({ bold, ...props }: IconProps) {
    return <Glyph size={24} weight={bold ? "bold" : weight} aria-hidden={props["aria-label"] ? undefined : true} {...props} />;
  };
}

const tinted = (glyph: P.Icon) => draw(glyph, "duotone");
const plain = (glyph: P.Icon) => draw(glyph, "regular");

export const DocsIcon = tinted(P.BooksIcon);
export const PlanIcon = tinted(P.ClipboardTextIcon);
export const CodeReviewIcon = plain(P.GitDiffIcon);
export const WhiteboardIcon = tinted(P.ShapesIcon);
export const SetupIcon = plain(P.ListChecksIcon);
export const SettingsIcon = tinted(P.GearSixIcon);
export const HelpIcon = tinted(P.QuestionIcon);
export const SidebarIcon = tinted(P.SidebarSimpleIcon);
export const HideListIcon = plain(P.CaretLineLeftIcon);
export const ShowListIcon = plain(P.CaretLineRightIcon);

export const TicketsIcon = tinted(P.TicketIcon);
export const BranchIcon = plain(P.GitBranchIcon);
export const SignInIcon = plain(P.SignInIcon);
export const SignOutIcon = plain(P.SignOutIcon);

export const DocIcon = tinted(P.FileTextIcon);
export const CodeFileIcon = tinted(P.FileCodeIcon);
export const SetupFileIcon = tinted(P.FileIniIcon);
export const AddToDocIcon = tinted(P.FilePlusIcon);
export const FolderIcon = tinted(P.FolderIcon);
export const FolderOpenIcon = tinted(P.FolderOpenIcon);
export const ProjectIcon = tinted(P.FoldersIcon);
export const PackageIcon = tinted(P.PackageIcon);
export const SnapshotIcon = tinted(P.BookmarkSimpleIcon);
export const TerminalIcon = tinted(P.TerminalWindowIcon);
export const OverviewIcon = tinted(P.SquaresFourIcon);
export const MiniTerminalIcon = tinted(P.PictureInPictureIcon);
export const ChangesPanelIcon = tinted(P.SidebarIcon);
export const PromptsIcon = tinted(P.LightningIcon);
export const TurnsIcon = plain(P.ListDashesIcon);
export const GripIcon = plain(P.DotsSixIcon);
export const FollowIcon = plain(P.CrosshairSimpleIcon);

export const PullRequestIcon = plain(P.GitPullRequestIcon);
export const DraftPullRequestIcon = plain(P.CircleDashedIcon);
export const ImportIcon = tinted(P.TrayArrowDownIcon);
export const SideBySideIcon = tinted(P.ColumnsIcon);
export const InlineIcon = tinted(P.RowsIcon);
export const WatchIcon = tinted(P.BinocularsIcon);

export const CommentIcon = tinted(P.ChatIcon);
export const AddCommentIcon = tinted(P.ChatDotsIcon);
export const ResolveWithCommentIcon = tinted(P.ChatTextIcon);
export const ReviewDocIcon = tinted(P.HighlighterIcon);
export const ChangesRequestedIcon = plain(P.ArrowBendUpLeftIcon);
export const SendIcon = tinted(P.PaperPlaneTiltIcon);

export const AgentIcon = tinted(P.RobotIcon);
export const ConnectIcon = tinted(P.PlugIcon);
export const DisconnectIcon = tinted(P.PlugsIcon);
export const ApprovalIcon = tinted(P.ShieldWarningIcon);
export const InstructionsIcon = tinted(P.NotebookIcon);
export const TemplateIcon = tinted(P.LayoutIcon);
export const SuggestRulesIcon = plain(P.ListPlusIcon);
export const PersonCheckIcon = tinted(P.HandIcon);

export const SuggestionIcon = tinted(P.LightbulbIcon);
export const WhyItMattersIcon = tinted(P.TargetIcon);
export const WhenItFailsIcon = tinted(P.BugIcon);
export const HowToFixIcon = tinted(P.WrenchIcon);
export const SuggestedChangeIcon = plain(P.SwapIcon);
export const ApplyIcon = tinted(P.CheckSquareIcon);

export const PublishIcon = tinted(P.CloudArrowUpIcon);
export const SyncedIcon = tinted(P.CloudCheckIcon);
export const OutOfSyncIcon = tinted(P.CloudWarningIcon);
export const NotionDiffIcon = plain(P.PlusMinusIcon);
export const FirstVersionIcon = tinted(P.FlagIcon);

export const CheckIcon = plain(P.CheckIcon);
export const CrossIcon = plain(P.XIcon);
export const PassedIcon = tinted(P.CheckCircleIcon);
export const FailedIcon = tinted(P.XCircleIcon);
export const OpenIcon = tinted(P.RadioButtonIcon);
export const PendingIcon = tinted(P.CircleIcon);
export const ClosedIcon = tinted(P.ProhibitIcon);
export const AttentionIcon = tinted(P.WarningCircleIcon);
export const WarningIcon = tinted(P.WarningIcon);
export const ErrorIcon = tinted(P.WarningOctagonIcon);
export const InfoIcon = tinted(P.InfoIcon);
export const LoadingIcon = plain(P.CircleNotchIcon);
export const NotificationIcon = tinted(P.BellRingingIcon);
export const AccessibilityIcon = tinted(P.PersonIcon);

export const CopyIcon = tinted(P.CopyIcon);
export const ShareLinkIcon = plain(P.LinkSimpleIcon);
export const StopSharingIcon = plain(P.LinkBreakIcon);
export const OpenExternalIcon = plain(P.ArrowSquareOutIcon);
export const DownloadIcon = plain(P.DownloadSimpleIcon);
export const UpdateAppIcon = plain(P.ArrowLineDownIcon);
export const SaveIcon = tinted(P.FloppyDiskIcon);
export const PreviewIcon = tinted(P.EyeIcon);
export const ReplayIcon = tinted(P.PlayCircleIcon);
export const RecordClicksIcon = tinted(P.CursorClickIcon);
export const StopIcon = draw(P.SquareIcon, "fill");
export const AttachImageIcon = tinted(P.ImageIcon);
export const RefreshIcon = plain(P.ArrowsClockwiseIcon);
export const ResetIcon = plain(P.ArrowCounterClockwiseIcon);
export const UndoIcon = plain(P.ArrowUUpLeftIcon);
export const HistoryIcon = plain(P.ClockCounterClockwiseIcon);
export const EditIcon = tinted(P.PencilSimpleIcon);
export const EditInstructionsIcon = tinted(P.PencilSimpleLineIcon);
export const EditGuideIcon = tinted(P.PencilLineIcon);
export const RenameIcon = plain(P.CursorTextIcon);
export const OpenInEditorIcon = tinted(P.NotePencilIcon);
export const DeleteIcon = tinted(P.TrashIcon);

export const AddIcon = plain(P.PlusIcon);
export const MinusIcon = plain(P.MinusIcon);
export const SearchIcon = tinted(P.MagnifyingGlassIcon);
export const MoreIcon = plain(P.DotsThreeIcon);
export const FitIcon = plain(P.CornersOutIcon);
export const ChevronDownIcon = plain(P.CaretDownIcon);
export const ChevronUpIcon = plain(P.CaretUpIcon);
export const ChevronLeftIcon = plain(P.CaretLeftIcon);
export const ChevronRightIcon = plain(P.CaretRightIcon);
export const ExpandAllIcon = plain(P.CaretUpDownIcon);
export const CollapseAllIcon = plain(P.ArrowsInLineVerticalIcon);
export const ArrowDownIcon = plain(P.ArrowDownIcon);
export const ArrowRightIcon = plain(P.ArrowRightIcon);
export const GeneralIcon = tinted(P.SlidersHorizontalIcon);
export const AppearanceIcon = tinted(P.PaletteIcon);
export const LightIcon = tinted(P.SunIcon);
export const DarkIcon = tinted(P.MoonIcon);
export const SystemIcon = tinted(P.MonitorIcon);

export const ServerIcon = tinted(P.HardDrivesIcon);
export const StartIcon = tinted(P.PlayIcon);

export const BugIcon = tinted(P.BugBeetleIcon);
export const StoryIcon = tinted(P.BookmarkIcon);
export const EpicIcon = tinted(P.MountainsIcon);
export const TaskIcon = tinted(P.CheckSquareOffsetIcon);
export const SubtaskIcon = plain(P.TreeStructureIcon);
export const TagIcon = tinted(P.TagIcon);
export const DueIcon = tinted(P.CalendarBlankIcon);
export const PriorityUrgentIcon = plain(P.CaretDoubleUpIcon);
export const PriorityHighIcon = plain(P.ArrowFatUpIcon);
export const PriorityMediumIcon = plain(P.EqualsIcon);
export const PriorityLowIcon = plain(P.CaretDoubleDownIcon);

export const MergedIcon = plain(P.GitMergeIcon);
export const AssignIcon = plain(P.UserPlusIcon);
export const JiraBoardIcon = tinted(P.KanbanIcon);
export const BacklogIcon = plain(P.StackIcon);
export const PointsIcon = plain(P.HashIcon);
export const BrowserIcon = tinted(P.GlobeIcon);
export const BackIcon = plain(P.ArrowLeftIcon);
export const PickElementIcon = plain(P.CursorIcon);
export const PickAreaIcon = plain(P.SelectionIcon);
