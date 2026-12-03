import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PublicGitHubReader } from '../github/github-audit.service';
import { parseGitHubTarget } from './github-target';
import {
  inspectRevision,
  resolveRepository,
  type PublicRepository,
} from './public-inspection';

const reader = new PublicGitHubReader();
const api = vi.fn<typeof fetch>();
const sha = 'a'.repeat(40);
const base = 'b'.repeat(40);
const signal = new AbortController().signal;
const repo: PublicRepository = {
  id: 1265487141,
  name: 'codegrapher',
  owner: { login: 'code-grapher' },
  private: false,
  archived: false,
  fork: false,
  visibility: 'public',
  default_branch: 'main',
  pushed_at: null,
  description: null,
  language: 'Go',
};
const ok = (body: unknown) => new Response(JSON.stringify(body));
const slug = 'code-grapher/codegrapher';
const url = 'https://github.com/' + slug;

describe('Public GitHub repository targets', () => {
  beforeEach(() => {
    api.mockReset();
    vi.stubGlobal('fetch', api);
  });
  afterEach(() => vi.unstubAllGlobals());

  it('accepts repository identifiers, clone URLs and supported revisions', () => {
    const key = { owner: 'code-grapher', repo: 'codegrapher' };
    for (const input of [
      slug,
      url,
      url + '/',
      url + '.git/',
      'github.com/' + slug,
      '  ' + url + '  ',
    ]) {
      expect(parseGitHubTarget(input)).toEqual({
        key,
        revision: { kind: 'repository' },
      });
    }
    expect(parseGitHubTarget('1265487141').key).toEqual({ id: '1265487141' });
    expect(parseGitHubTarget(url + '/tree/feature/topic').revision).toEqual({
      kind: 'branch',
      branch: 'feature/topic',
    });
    expect(parseGitHubTarget(url + '/pull/75#conversation').revision).toEqual({
      kind: 'pull',
      number: '75',
    });
    expect(parseGitHubTarget(url + '/commit/' + sha).revision).toEqual({
      kind: 'commit',
      sha,
    });
  });

  it.each([
    '',
    '0',
    '9007199254740992',
    'https://gitlab.com/o/r',
    'http://github.com/o/r',
    'https://github.com@other.example/o/r',
    'https://other.example@github.com/o/r',
    'https://github.com/o/%2e%2e',
    'https://github.com/o/r%2Fx',
    url + '/blob/main/file',
    url + '/commit/abcd',
    url + '/pull/0',
    url + '/tree/a/../b',
    url + '/tree/%00',
    url + '/tree/%',
  ])('rejects unsupported target %s', (input) => {
    expect(() => parseGitHubTarget(input)).toThrow();
    expect(api).not.toHaveBeenCalled();
  });

  it('resolves a numeric ID through anonymous metadata before any repository reads', async () => {
    api.mockResolvedValueOnce(ok(repo));
    expect(
      await resolveRepository(reader, { id: String(repo.id) }, signal),
    ).toEqual(repo);
    const [address, request] = api.mock.calls[0];
    expect(address).toBe('https://api.github.com/repositories/' + repo.id);
    expect(request).toMatchObject({
      method: 'GET',
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      signal,
    });
    expect(new Headers(request?.headers).has('Authorization')).toBe(false);
  });

  it('refuses private metadata and mismatched repository identities', async () => {
    api
      .mockResolvedValueOnce(ok({ ...repo, private: true }))
      .mockResolvedValueOnce(ok({ ...repo, visibility: 'internal' }))
      .mockResolvedValueOnce(ok({ ...repo, id: 27 }))
      .mockResolvedValueOnce(ok({ ...repo, owner: { login: 'other' } }));
    for (const input of [String(repo.id), slug, String(repo.id), slug])
      await expect(
        resolveRepository(reader, parseGitHubTarget(input).key, signal),
      ).rejects.toThrow();
    expect(
      api.mock.calls.every(([u]) => !String(u).includes('/branches')),
    ).toBe(true);
  });

  it('surfaces anonymous limits, missing repos and empty branches', async () => {
    api
      .mockResolvedValueOnce(
        new Response(null, {
          status: 403,
          headers: { 'x-ratelimit-remaining': '0' },
        }),
      )
      .mockResolvedValueOnce(new Response(null, { status: 404 }))
      .mockResolvedValueOnce(ok([]));
    await expect(
      resolveRepository(reader, { id: '123' }, signal),
    ).rejects.toThrow('rate limit');
    await expect(
      resolveRepository(reader, { id: '123' }, signal),
    ).rejects.toThrow('unavailable');
    expect(
      (await inspectRevision(reader, repo, { kind: 'repository' }, signal))
        .title,
    ).toBe('No branches yet');
    expect(api).toHaveBeenCalledTimes(3);
  });

  it('constructs public branch reads and compares two pinned commits', async () => {
    api
      .mockResolvedValueOnce(ok({ name: 'feature/test', commit: { sha } }))
      .mockResolvedValueOnce(ok({ name: 'main', commit: { sha: base } }))
      .mockResolvedValueOnce(ok({ ahead_by: 2, behind_by: 1 }));
    const result = await inspectRevision(
      reader,
      repo,
      { kind: 'branch', branch: 'feature/test' },
      signal,
    );
    expect(result.summary).toBe('2 ahead · 1 behind main');
    expect(result.source).toBe(url + '/tree/feature/test');
    expect(String(api.mock.calls[0][0])).toContain('/branches/feature%2Ftest');
    expect(String(api.mock.calls[2][0])).toContain(
      '/compare/' + base + '...' + sha,
    );
    for (const [, request] of api.mock.calls)
      expect(new Headers(request?.headers).has('authorization')).toBe(false);
  });

  it('pins commits and prepares pull request review only when its head is public', async () => {
    const pr = {
      number: 75,
      title: 'Compare revisions',
      state: 'closed',
      merged_at: '2026-12-02',
      base: { ref: 'main', repo: { private: false, full_name: slug } },
      head: { ref: 'topic', label: 'author:topic', repo: { private: false } },
    };
    api
      .mockResolvedValueOnce(
        ok({ sha, commit: { message: 'Change trace matching\n\nDetails' } }),
      )
      .mockResolvedValueOnce(ok(pr))
      .mockResolvedValueOnce(ok({ ...pr, head: { ...pr.head, repo: null } }))
      .mockResolvedValueOnce(ok({ ...pr, number: 76 }));
    expect(
      await inspectRevision(reader, repo, { kind: 'commit', sha }, signal),
    ).toMatchObject({
      summary: 'Change trace matching',
      review: { kind: 'commit', sha },
    });
    const choice = { kind: 'pull', number: '75' } as const;
    expect(await inspectRevision(reader, repo, choice, signal)).toMatchObject({
      summary: pr.title,
      source: url + '/pull/75',
      review: choice,
    });
    expect(
      (await inspectRevision(reader, repo, choice, signal)).review,
    ).toBeUndefined();
    await expect(inspectRevision(reader, repo, choice, signal)).rejects.toThrow(
      'different pull request',
    );
  });
});
