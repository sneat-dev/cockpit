export type MachineDetailLevel = 'repositories' | 'full';
export type ShareLevel = 'summary' | 'repositories' | 'full';
export type EligibleSpaceType = 'team' | 'company';
export type ShareState = 'pending' | 'active';

export interface MachineRef {
  readonly id: string;
  readonly name: string;
}

export interface EligibleSpace {
  readonly space_id: string;
  readonly space_type: EligibleSpaceType;
  readonly title: string;
  readonly role: string;
  readonly require_share_confirmation: boolean;
  readonly requested_level: ShareLevel;
  readonly preselected_level: ShareLevel;
  readonly selected: boolean;
}

export interface GrantApprovalView {
  readonly machine: MachineRef;
  readonly wb_version: string;
  readonly os: string;
  readonly arch: string;
  readonly detail: MachineDetailLevel;
  readonly detail_description: string;
  readonly started_at: string;
  readonly expires_at: string;
  readonly personal_space_id?: string;
  readonly eligible_spaces: readonly EligibleSpace[];
}

export interface DecideShare {
  readonly space_id: string;
  readonly level: ShareLevel;
}

export interface DecideGrantRequest {
  readonly user_code: string;
  readonly approve: boolean;
  readonly shares?: readonly DecideShare[];
}

export interface ShareResult {
  readonly space_id: string;
  readonly level: ShareLevel;
  readonly state: ShareState;
}

export interface DecideGrantResult {
  readonly status: 'approved' | 'denied';
  readonly personal_space_id?: string;
  readonly shares?: readonly ShareResult[];
}

export const ALL_SHARE_LEVELS: readonly ShareLevel[] = [
  'summary',
  'repositories',
  'full',
];

export function isShareLevel(value: unknown): value is ShareLevel {
  return value === 'summary' || value === 'repositories' || value === 'full';
}

export function shareLevelRank(level: ShareLevel): number {
  switch (level) {
    case 'summary':
      return 1;
    case 'repositories':
      return 2;
    case 'full':
      return 3;
  }
}

export function machineMaxShareLevel(
  machineLevel: MachineDetailLevel,
): ShareLevel {
  return machineLevel === 'full' ? 'full' : 'repositories';
}

/**
 * Returns the share levels that a space may select for a machine publishing at
 * `machineLevel`. A share level is never allowed to exceed the machine's level.
 */
export function allowedShareLevels(
  machineLevel: MachineDetailLevel,
): readonly ShareLevel[] {
  const maxRank = shareLevelRank(machineMaxShareLevel(machineLevel));
  return ALL_SHARE_LEVELS.filter((level) => shareLevelRank(level) <= maxRank);
}

/**
 * Caps a requested or preselected share level at the machine's detail level.
 * Mirrors backend `facade4cockpit.MinShareLevel`.
 */
export function clampShareLevel(
  requested: ShareLevel | string | undefined,
  machineLevel: MachineDetailLevel,
): ShareLevel {
  const normalized: ShareLevel = isShareLevel(requested)
    ? requested
    : 'repositories';
  const maxLevel = machineMaxShareLevel(machineLevel);
  return shareLevelRank(normalized) <= shareLevelRank(maxLevel)
    ? normalized
    : maxLevel;
}

/**
 * One-sentence plain description of what a machine detail level sends and
 * withholds, matching `facade4cockpit.DetailDescription`.
 */
export function detailLevelFallbackDescription(
  level: MachineDetailLevel,
): string {
  if (level === 'full') {
    return 'Sends repository status, branches, worktrees, pull requests, agents, and task names.';
  }
  return 'Sends repository status and aggregate counts while withholding task names, worktree names, and non-default branch names.';
}

export function shareLevelLabel(level: ShareLevel): string {
  switch (level) {
    case 'summary':
      return 'Summary (counts only)';
    case 'repositories':
      return 'Repositories (no task or branch names)';
    case 'full':
      return 'Full (includes tasks and branches)';
  }
}

/**
 * Parses an HTTP `Date` header into milliseconds since epoch, or `null` when
 * absent or unparseable.
 */
export function parseHttpDateMs(
  headerValue: string | null | undefined,
): number | null {
  if (!headerValue) return null;
  const trimmed = headerValue.trim();
  if (!trimmed) return null;
  const parsed = Date.parse(trimmed);
  return Number.isNaN(parsed) ? null : parsed;
}

/**
 * Computes a local-clock deadline timestamp (in ms since epoch) for a grant
 * without comparing `expires_at` directly to the browser's wall clock:
 * - Prefers the HTTP response `Date` header (`serverDateMs`) so elapsed time
 *   before receipt is accounted for even under arbitrary browser clock skew.
 * - Falls back to `(expires_at - started_at) + receivedAtMs` when the `Date`
 *   header is absent or unparseable.
 */
export function computeLocalGrantDeadlineMs(
  startedAt: string,
  expiresAt: string,
  receivedAtMs: number,
  serverDateMs: number | null = null,
): number | null {
  const expiresMs = Date.parse(expiresAt);
  if (Number.isNaN(expiresMs)) {
    return null;
  }
  if (serverDateMs !== null && !Number.isNaN(serverDateMs)) {
    return receivedAtMs + Math.max(0, expiresMs - serverDateMs);
  }
  const startedMs = Date.parse(startedAt);
  if (Number.isNaN(startedMs)) {
    return null;
  }
  return receivedAtMs + Math.max(0, expiresMs - startedMs);
}

/**
 * Formats remaining milliseconds until grant expiry as a human-readable countdown.
 */
export function formatCountdown(msRemaining: number): string {
  if (msRemaining <= 0) {
    return 'Expired';
  }
  const totalSeconds = Math.ceil(msRemaining / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  if (minutes > 0) {
    return `${minutes}m ${seconds.toString().padStart(2, '0')}s`;
  }
  return `${seconds}s`;
}

/**
 * Parses an HTTP `Retry-After` header (delta-seconds or HTTP-date) into whole
 * positive seconds, or returns `null` when absent or unparseable.
 */
export function parseRetryAfterSeconds(
  headerValue: string | null | undefined,
  nowMs: number = Date.now(),
): number | null {
  if (!headerValue) return null;
  const trimmed = headerValue.trim();
  if (!trimmed) return null;
  if (/^\d+$/.test(trimmed)) {
    const secs = Number.parseInt(trimmed, 10);
    return secs > 0 ? secs : 1;
  }
  const parsedDate = Date.parse(trimmed);
  if (!Number.isNaN(parsedDate)) {
    const diffSecs = Math.ceil((parsedDate - nowMs) / 1000);
    return diffSecs > 0 ? diffSecs : 1;
  }
  return null;
}

/**
 * Formats a Retry-After wait duration in plain English.
 */
export function formatRetryAfter(seconds: number | null): string {
  if (!seconds || seconds <= 0) {
    return 'a moment';
  }
  if (seconds < 60) {
    return `${seconds} second${seconds === 1 ? '' : 's'}`;
  }
  const minutes = Math.ceil(seconds / 60);
  return `${minutes} minute${minutes === 1 ? '' : 's'}`;
}
