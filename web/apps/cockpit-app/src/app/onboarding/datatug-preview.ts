export interface DataTugTarget {
  readonly fullName: string;
  readonly sha: string;
  readonly projectPath: string;
}

export interface DataTugDbModelSummary {
  readonly id: string;
  readonly schemas: number;
  readonly tables: number;
  readonly views: number;
}

export interface DataTugBindingSummary {
  readonly environment: string;
  readonly catalog: string;
  readonly reference: string;
}

export interface DataTugDatabaseSummary {
  readonly id: string;
  readonly title: string;
}

export interface DataTugPreview {
  readonly repository: string;
  readonly projectPath: string;
  readonly available: boolean;
  readonly projectId: string;
  readonly title: string;
  readonly access: string;
  readonly environments: readonly string[];
  readonly dbModels: readonly DataTugDbModelSummary[];
  readonly catalogBindings: readonly DataTugBindingSummary[];
  readonly databases: readonly DataTugDatabaseSummary[];
  readonly maskedFieldCount: number;
  readonly securityBoundaryNote: string;
}

const SENSITIVE_KEY_PATTERN =
  /pass(word|phrase)?|secret|token|api[-_]?key|credential|dsn|connection[-_]?string|auth|private[-_]?key|ssn|email/i;

const SECUREREAD_BOUNDARY_NOTE =
  'Read-only metadata projection (secureread & labelguard): protected PII/secret fields are masked and never synced. Policy-enforced reads apply to SQLite/inGitDB; native SQL is refused on labeled sources.';

/**
 * Deterministically locates a repository's DataTug project descriptor
 * (`datatug-project.json`, `datatug.json`, `datatug-proj.json`, or `*.datatug.json`).
 */
export function findDataTugProjectFile(
  treePaths: readonly string[],
): string | undefined {
  const normalized = treePaths
    .map((p) => p.replace(/^\/+/, ''))
    .sort((a, b) => a.localeCompare(b));

  const exactPreferred = [
    'datatug-project.json',
    'datatug.json',
    'datatug-proj.json',
  ];
  const topLevel = exactPreferred.find((p) => normalized.includes(p));
  if (topLevel) return topLevel;

  return normalized.find(
    (p) =>
      p.endsWith('/datatug-project.json') ||
      p.endsWith('/datatug.json') ||
      p.endsWith('/datatug-proj.json') ||
      p.endsWith('.datatug.json'),
  );
}

function countSensitiveFields(value: unknown): number {
  if (!value || typeof value !== 'object') return 0;
  if (Array.isArray(value)) {
    return value.reduce((sum, item) => sum + countSensitiveFields(item), 0);
  }
  let count = 0;
  for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
    if (SENSITIVE_KEY_PATTERN.test(key)) {
      count++;
      continue;
    }
    count += countSensitiveFields(child);
  }
  return count;
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function asNonNegativeInt(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
    ? Math.trunc(value)
    : 0;
}

/**
 * Parses a DataTug project JSON descriptor into a strictly read-only,
 * privacy-safe summary. Sensitive/credential/PII keys are never projected and
 * are counted in `maskedFieldCount` (Effort 008 / IG-3).
 */
export function buildDataTugPreview(
  repository: string,
  projectPath: string,
  rawJson?: string,
): DataTugPreview {
  const empty: DataTugPreview = {
    repository,
    projectPath,
    available: false,
    projectId: '',
    title: '',
    access: '',
    environments: [],
    dbModels: [],
    catalogBindings: [],
    databases: [],
    maskedFieldCount: 0,
    securityBoundaryNote: SECUREREAD_BOUNDARY_NOTE,
  };
  if (!rawJson?.trim()) return empty;

  let parsed: unknown;
  try {
    parsed = JSON.parse(rawJson);
  } catch {
    return empty;
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return empty;
  }

  const root = parsed as Record<string, unknown>;
  const projectId = asString(root['id']);
  const title = asString(root['title']) || projectId;
  const access = asString(root['access']) || 'private';

  const environments: string[] = [];
  if (Array.isArray(root['environments'])) {
    for (const entry of root['environments']) {
      if (typeof entry === 'string' && entry.trim()) {
        environments.push(entry.trim());
      } else if (entry && typeof entry === 'object') {
        const id = asString((entry as Record<string, unknown>)['id']);
        if (id) environments.push(id);
      }
    }
  }

  const dbModels: DataTugDbModelSummary[] = [];
  if (Array.isArray(root['dbModels'])) {
    for (const entry of root['dbModels']) {
      if (!entry || typeof entry !== 'object') continue;
      const obj = entry as Record<string, unknown>;
      const id = asString(obj['id']);
      if (!id) continue;
      const counts =
        obj['numberOf'] && typeof obj['numberOf'] === 'object'
          ? (obj['numberOf'] as Record<string, unknown>)
          : {};
      dbModels.push({
        id,
        schemas: asNonNegativeInt(counts['schemas']),
        tables: asNonNegativeInt(counts['tables']),
        views: asNonNegativeInt(counts['views']),
      });
    }
  }

  const catalogBindings: DataTugBindingSummary[] = [];
  const dataModels =
    root['dataModels'] && typeof root['dataModels'] === 'object'
      ? (root['dataModels'] as Record<string, unknown>)
      : undefined;
  if (Array.isArray(dataModels?.['catalogBindings'])) {
    for (const entry of dataModels['catalogBindings']) {
      if (!entry || typeof entry !== 'object') continue;
      const obj = entry as Record<string, unknown>;
      const environment = asString(obj['environment']);
      const catalog = asString(obj['catalog']);
      const reference = asString(obj['reference']);
      if (environment || catalog) {
        catalogBindings.push({ environment, catalog, reference });
      }
    }
  }

  const databases: DataTugDatabaseSummary[] = [];
  if (Array.isArray(root['databases'])) {
    for (const entry of root['databases']) {
      if (!entry || typeof entry !== 'object') continue;
      const obj = entry as Record<string, unknown>;
      const id = asString(obj['id']);
      if (!id) continue;
      const dbTitle = asString(obj['title']) || id;
      databases.push({ id, title: dbTitle });
    }
  }

  const available =
    Boolean(projectId || title) ||
    environments.length > 0 ||
    dbModels.length > 0 ||
    databases.length > 0;

  return {
    repository,
    projectPath,
    available,
    projectId,
    title,
    access,
    environments: [...new Set(environments)].sort((a, b) => a.localeCompare(b)),
    dbModels,
    catalogBindings,
    databases,
    maskedFieldCount: countSensitiveFields(root),
    securityBoundaryNote: SECUREREAD_BOUNDARY_NOTE,
  };
}
