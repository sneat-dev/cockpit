import {
  allowedShareLevels,
  clampShareLevel,
  computeLocalGrantDeadlineMs,
  formatCountdown,
  formatRetryAfter,
  parseHttpDateMs,
  parseRetryAfterSeconds,
  shareLevelRank,
} from './console-connect.models';

describe('console-connect level-cap and formatting logic', () => {
  it('orders share levels strictly from summary to full', () => {
    expect(shareLevelRank('summary')).toBeLessThan(
      shareLevelRank('repositories'),
    );
    expect(shareLevelRank('repositories')).toBeLessThan(shareLevelRank('full'));
  });

  it('caps allowed share levels at the machine detail level', () => {
    expect(allowedShareLevels('repositories')).toEqual([
      'summary',
      'repositories',
    ]);
    expect(allowedShareLevels('full')).toEqual([
      'summary',
      'repositories',
      'full',
    ]);
  });

  it('clamps requested share level to never exceed machine detail level', () => {
    expect(clampShareLevel('full', 'repositories')).toBe('repositories');
    expect(clampShareLevel('repositories', 'repositories')).toBe(
      'repositories',
    );
    expect(clampShareLevel('summary', 'repositories')).toBe('summary');

    expect(clampShareLevel('full', 'full')).toBe('full');
    expect(clampShareLevel('repositories', 'full')).toBe('repositories');
    expect(clampShareLevel('summary', 'full')).toBe('summary');
  });

  it('defaults unknown or missing requested levels to repositories before clamping', () => {
    expect(clampShareLevel(undefined, 'full')).toBe('repositories');
    expect(clampShareLevel('bogus', 'repositories')).toBe('repositories');
  });

  it('formats countdown strings accurately', () => {
    expect(formatCountdown(0)).toBe('Expired');
    expect(formatCountdown(-5000)).toBe('Expired');
    expect(formatCountdown(4_200)).toBe('5s');
    expect(formatCountdown(65_000)).toBe('1m 05s');
    expect(formatCountdown(599_000)).toBe('9m 59s');
  });

  it('parses Retry-After header values in delta-seconds and HTTP-date formats', () => {
    expect(parseRetryAfterSeconds(null)).toBeNull();
    expect(parseRetryAfterSeconds('')).toBeNull();
    expect(parseRetryAfterSeconds('45')).toBe(45);
    expect(parseRetryAfterSeconds('0')).toBe(1);

    const now = Date.parse('2026-11-27T22:00:00Z');
    expect(
      parseRetryAfterSeconds('Fri, 27 Nov 2026 22:01:30 GMT', now),
    ).toBe(90);
    expect(parseRetryAfterSeconds('not-a-date', now)).toBeNull();
  });

  it('formats Retry-After durations in plain English', () => {
    expect(formatRetryAfter(null)).toBe('a moment');
    expect(formatRetryAfter(1)).toBe('1 second');
    expect(formatRetryAfter(45)).toBe('45 seconds');
    expect(formatRetryAfter(120)).toBe('2 minutes');
  });

  it('computes countdown deadlines from server Date header or expires_at - started_at despite browser clock skew', () => {
    const startedAt = '2026-11-27T22:00:00Z';
    const expiresAt = '2026-11-27T22:05:00Z';
    // Browser clock is 2 hours ahead of the server (after expires_at in wall time).
    const skewedBrowserNow = Date.parse('2026-11-27T23:59:00Z');

    // With Date header (1 minute elapsed on server -> 4m remaining)
    const serverDateMs = parseHttpDateMs('Fri, 27 Nov 2026 22:01:00 GMT');
    expect(serverDateMs).toBe(Date.parse('2026-11-27T22:01:00Z'));

    const deadlineFromDate = computeLocalGrantDeadlineMs(
      startedAt,
      expiresAt,
      skewedBrowserNow,
      serverDateMs,
    );
    expect(deadlineFromDate).toBe(skewedBrowserNow + 240_000);
    expect(formatCountdown((deadlineFromDate ?? 0) - skewedBrowserNow)).toBe(
      '4m 00s',
    );

    // Without Date header -> uses expires_at - started_at (5m) from receipt time
    const deadlineFallback = computeLocalGrantDeadlineMs(
      startedAt,
      expiresAt,
      skewedBrowserNow,
      null,
    );
    expect(deadlineFallback).toBe(skewedBrowserNow + 300_000);
    expect(formatCountdown((deadlineFallback ?? 0) - skewedBrowserNow)).toBe(
      '5m 00s',
    );

    // Already expired on server according to Date header -> 0 remaining
    const expiredServerDate = parseHttpDateMs('Fri, 27 Nov 2026 22:06:00 GMT');
    const expiredDeadline = computeLocalGrantDeadlineMs(
      startedAt,
      expiresAt,
      skewedBrowserNow,
      expiredServerDate,
    );
    expect(expiredDeadline).toBe(skewedBrowserNow);
    expect(formatCountdown((expiredDeadline ?? 0) - skewedBrowserNow)).toBe(
      'Expired',
    );
  });
});
