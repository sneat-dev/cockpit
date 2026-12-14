export const websiteActions = [
  'Keep for SEO',
  'Park',
  'End',
  'Revisit',
  'Keep',
] as const;
export const intents = ['Review later', 'Let expire', 'Keep renewing'] as const;
export type Intent = (typeof intents)[number];
export type Action = (typeof websiteActions)[number];
export interface SiteDecision {
  action?: Action;
  reason?: string;
  renewalIntent?: Intent;
}
export interface Proposal extends SiteDecision {
  repository: string;
  githubId: string;
  kind: 'Idea' | 'Website' | 'Focus' | 'Project';
  linkedRepository?: string;
  repositoryId?: string;
  items?: string[];
  key: string;
  host?: string;
  expected: string | null;
}
export const recordDir = 'portfolio/websites/$records/';
export function fingerprintText(text: string) {
  return text.replace(/^\uFEFF/, '').replace(/\r\n/g, '\n');
}
export function focusItems(data: unknown): string[] {
  if (
    !data ||
    typeof data !== 'object' ||
    Object.keys(data).length !== 1 ||
    !('items' in data) ||
    !Array.isArray(data.items) ||
    data.items.length > 100 ||
    new Set(data.items).size !== data.items.length ||
    data.items.some(
      (x) =>
        typeof x !== 'string' ||
        !/^(product|project)\/[a-z0-9][a-z0-9._-]{0,249}$/.test(x),
    )
  )
    throw Error('Use up to 100 unique product or project keys.');
  return [...data.items];
}
export function projectRepository(value: unknown): string {
  if (
    typeof value !== 'string' ||
    !/^[a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?\/[a-z0-9_.-]{1,100}$/i.test(
      value,
    ) ||
    /\/\.{1,2}$|\.git$/i.test(value)
  )
    throw Error('Invalid project repository.');
  return value.toLowerCase();
}
export function projectRepositories(data: Record<string, unknown>) {
  const primary = projectRepository(data['repository']);
  const extra = data['repositories'] === undefined ? [] : data['repositories'];
  if (
    data['path'] !== 'specscore.yaml' ||
    !Array.isArray(extra) ||
    extra.length > 100
  )
    throw Error('Invalid project record.');
  const all = [primary, ...extra.map(projectRepository)];
  if (new Set(all).size !== all.length)
    throw Error('Duplicate project repository.');
  return all;
}
export function target(p: Proposal) {
  if (p.kind === 'Project')
    return 'portfolio/projects/$records/' + p.key + '.yaml';
  if (p.kind === 'Focus') return 'portfolio/focus.yaml';
  return p.kind === 'Idea'
    ? 'spec/ideas/' + p.key + '.md'
    : recordDir + p.key + '.yaml';
}
export function hostName(value: string) {
  const name = value.toLowerCase().trim().replace(/\.$/, '');
  return name.length <= 253 &&
    /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]+$/.test(name)
    ? name
    : '';
}
export function decisionFields(value: unknown): SiteDecision {
  if (
    !value ||
    typeof value !== 'object' ||
    Array.isArray(value) ||
    Object.keys(value).some(
      (k) => !['action', 'reason', 'renewalIntent'].includes(k),
    )
  )
    throw Error('Unsupported website decision');
  const { action, reason, renewalIntent } = value as SiteDecision;
  if (
    (action === undefined
      ? reason !== undefined || renewalIntent === undefined
      : !websiteActions.includes(action) ||
        typeof reason !== 'string' ||
        !reason.trim() ||
        reason.length > 1500 ||
        /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(reason)) ||
    (renewalIntent !== undefined && !intents.includes(renewalIntent))
  )
    throw Error(
      'Choose a decision and use one line of plain text for its reason.',
    );
  return { action, reason, renewalIntent };
}
export function checkProposal(p: Proposal) {
  if (
    !p ||
    typeof p !== 'object' ||
    Object.keys(p).some(
      (k) =>
        ![
          'repository',
          'repositoryId',
          'linkedRepository',
          'githubId',
          'kind',
          'key',
          'expected',
          'items',
          'host',
          'action',
          'reason',
          'renewalIntent',
        ].includes(k),
    ) ||
    typeof p.repository !== 'string' ||
    !/^[a-z0-9][a-z0-9-]{0,38}\/[a-z0-9_.-]{1,100}$/.test(p.repository) ||
    /\/\.{1,2}$|\.git$/.test(p.repository) ||
    typeof p.githubId !== 'string' ||
    !/^[1-9]\d{0,19}$/.test(p.githubId) ||
    typeof p.key !== 'string' ||
    !/^[a-z0-9][a-z0-9._-]{0,252}$/.test(p.key) ||
    (p.expected !== null &&
      (typeof p.expected !== 'string' || !/^[a-f0-9]{64}$/.test(p.expected)))
  )
    throw Error('Check the GitHub account, owner/repository and source file.');
  if (p.kind === 'Project') {
    if (
      projectRepository(p.linkedRepository) !== p.linkedRepository ||
      typeof p.repositoryId !== 'string' ||
      !/^[1-9]\d{0,19}$/.test(p.repositoryId) ||
      p.key.length > 250 ||
      (p.expected === null &&
        p.key !== p.linkedRepository.replace('/', '--')) ||
      Object.keys(p).some(
        (k) =>
          ![
            'repository',
            'repositoryId',
            'linkedRepository',
            'githubId',
            'key',
            'expected',
            'kind',
          ].includes(k),
      )
    )
      throw Error('Invalid project assignment.');
    return;
  }
  if ('linkedRepository' in p || 'repositoryId' in p)
    throw Error('Unexpected project fields.');
  if (p.kind === 'Focus') {
    if (
      p.key !== 'focus' ||
      p.host !== undefined ||
      p.action !== undefined ||
      p.reason !== undefined ||
      p.renewalIntent !== undefined
    )
      throw Error('Unexpected fields in focus list.');
    focusItems({ items: p.items });
    return;
  }
  if (p.items !== undefined)
    throw Error('Items are only valid for a focus list.');
  const { action, reason, renewalIntent } = p;
  decisionFields({ action, reason, renewalIntent });
  if (p.kind === 'Website') {
    if (
      !p.host ||
      typeof p.host !== 'string' ||
      p.host !== hostName(p.host) ||
      (!p.expected && p.key !== p.host) ||
      p.key.length > 250
    )
      throw Error('Invalid website identity.');
  } else if (
    p.kind !== 'Idea' ||
    !p.expected ||
    p.host !== undefined ||
    renewalIntent !== undefined ||
    !action ||
    action === 'Keep for SEO' ||
    !/^[a-z0-9][a-z0-9-]*$/.test(p.key)
  )
    throw Error('Choose an active SpecsCore Idea.');
}
