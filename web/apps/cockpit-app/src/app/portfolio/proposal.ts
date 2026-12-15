import { validOwner, validRepo } from '../explore/github-target';
import { checkProposal, Proposal, target } from './decision';
import type { Item, Review } from './inventory';

export function prepare(
  item: Item,
  review: Review,
  githubId: string,
  destination: string,
  confirmedCheckout = false,
) {
  const repository = destination.trim().toLowerCase();
  const [owner, repo, ...extra] = repository.split('/');
  if (!validOwner(owner) || !validRepo(repo) || extra.length)
    throw Error(
      'Enter the GitHub owner and repository, for example acme/portfolio.',
    );
  const { kind, record } = item;
  if (
    (review.role !== 'Managed' && review.role !== 'Owned') ||
    (kind !== 'Idea' && kind !== 'Website')
  )
    throw Error('Only owned or managed Ideas and websites can be saved here.');
  if (record?.invalid)
    throw Error(
      'Fix the invalid website decision in its source before editing.',
    );
  if (item.ambiguous || item.status === 'Conflicting states')
    throw Error(
      'Choose a single authoritative checkout and resolve conflicting records.',
    );
  if (kind === 'Idea' && (!record || item.archived))
    throw Error(
      'Use SpecsCore to review archived Ideas in their original repository.',
    );
  const key = record
    ? record.path
        .slice(record.path.lastIndexOf('/') + 1)
        .replace(/\.(md|yaml)$/, '')
    : item.name;
  const p: Proposal = {
    githubId,
    repository,
    kind,
    key,
    expected: record?.digest ?? null,
    ...(kind === 'Website' ? { host: item.name } : {}),
    action: review.decision?.action,
    reason: review.decision?.reason,
    renewalIntent: review.intent,
  };
  checkProposal(p);
  if (record) {
    const path = target(p);
    const directory = record.path
      .slice(0, -path.length - 1)
      .toLowerCase()
      .split('/');
    if (
      !record.path.endsWith('/' + path) ||
      !record.digest ||
      (!confirmedCheckout &&
        (directory.at(-1) !== repo ||
          (directory.length >= 3 && directory.at(-2) !== owner)))
    )
      throw Error(
        'Select the repository containing the original record or confirm the custom checkout name.',
      );
  }
  if (kind === 'Idea') {
    const parked = item.status.startsWith('Parked · ');
    const status = item.status.replace(/^Parked · /, '');
    if (
      (p.action === 'Revisit' && !parked) ||
      (['End', 'Park'].includes(p.action ?? '') &&
        ['Rejected', 'Stale', 'Implemented'].includes(status)) ||
      (['Revisit', 'Keep'].includes(p.action ?? '') &&
        ['Rejected', 'Stale'].includes(status))
    )
      throw Error(
        'This transition is unavailable. Revisit a parked Idea or record new evidence in a follow-up Idea for terminal work.',
      );
  }
  return p;
}
