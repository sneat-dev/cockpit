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
  kind: 'Idea' | 'Website';
  key: string;
  host?: string;
  expected: string | null;
}
export const recordDir = 'portfolio/websites/$records/';
export function fingerprintText(text: string) {
  return text.replace(/^\uFEFF/, '').replace(/\r\n/g, '\n');
}
export function target(p: Proposal) {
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
          'githubId',
          'kind',
          'key',
          'expected',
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
