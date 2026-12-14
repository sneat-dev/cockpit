import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  CockpitAuthService,
  CockpitAuthStatus,
  CockpitAuthUser,
} from '../auth/cockpit-auth.service';
import type { GitHubAppRepositoriesResponse } from './github-app.service';
import { RepositoryPreviewService } from './repository-preview.service';

const key = 'sneat.cockpit.repoPreview.v1:u:42';
const day = 86_400_000;
const row = { owner: 'acme', name: 'api' };
const response = {
  installations: [{ account_login: 'acme', suspended: false }],
  repositories: [{ ...row, private: true, description: 'never store this' }],
} as unknown as GitHubAppRepositoriesResponse;
describe('Trusted device repository previews', () => {
  const user = signal<CockpitAuthUser | null>(null);
  const status = signal<CockpitAuthStatus>('authenticated');
  function open() {
    const service = TestBed.inject(RepositoryPreviewService);
    TestBed.tick();
    return service;
  }
  beforeEach(() => {
    localStorage.clear();
    user.set({ uid: 'u', githubId: '42' });
    status.set('authenticated');
    TestBed.configureTestingModule({
      providers: [{ provide: CockpitAuthService, useValue: { user, status } }],
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    localStorage.clear();
  });
  it('bounds names, strips metadata, and ignores a late refresh after opt-out', () => {
    const service = open();
    service.save(response);
    expect(localStorage.length).toBe(0);
    const item = response.repositories[0];
    service.save(
      {
        ...response,
        repositories: [
          { ...item, private: false },
          { ...item, owner: 'removed' },
          { ...item, name: 'a/b' },
          ...Array.from({ length: 101 }, (_, index) => ({
            ...item,
            name: 'r' + index,
          })),
        ],
      },
      true,
    );
    const saved = JSON.parse(localStorage.getItem(key) ?? '{}');
    expect(saved.rows).toHaveLength(100);
    expect(saved.rows[0]).toEqual({ owner: 'acme', name: 'r0' });
    expect(saved.rows[99].name).toBe('r99');
    service.save(response);
    expect(service.current()?.rows).toEqual([row]);
    localStorage.removeItem(key);
    service.save(response);
    expect(service.current()).toBeUndefined();
    expect(localStorage.length).toBe(0);
  });
  it('restores only after auth resolves and expires without a request', () => {
    vi.useFakeTimers();
    status.set('authenticating');
    localStorage.setItem(
      key,
      JSON.stringify({ savedAt: Date.now() - day + 100, rows: [row] }),
    );
    const service = open();
    expect(service.current()).toBeUndefined();
    status.set('authenticated');
    TestBed.tick();
    expect(service.current()?.rows).toEqual([row]);
    vi.advanceTimersByTime(101);
    expect(service.current()).toBeUndefined();
    expect(localStorage.getItem(key)).toBeNull();
  });
  it.each([
    'broken',
    JSON.stringify({ savedAt: 1, rows: [row] }),
    JSON.stringify({ savedAt: Date.now(), rows: [{ ...row, token: 'extra' }] }),
  ])('deletes an expired or invalid entry %s', (raw) => {
    localStorage.setItem(key, raw);
    expect(open().current()).toBeUndefined();
    expect(localStorage.getItem(key)).toBeNull();
  });
  it('clears on lost access, identity changes and logout anywhere in Cockpit', () => {
    const service = open();
    service.save(response, true);
    service.checkOwners([{ ...response.installations[0], suspended: true }]);
    expect(localStorage.length).toBe(0);
    service.save(response, true);
    user.set({ uid: 'u', githubId: '43' });
    expect(service.current()).toBeUndefined();
    TestBed.tick();
    expect(localStorage.length).toBe(0);
    service.save(response, true);
    user.set({ uid: 'another', githubId: '43' });
    TestBed.tick();
    expect(localStorage.length).toBe(0);
    service.save(response, true);
    status.set('notAuthenticated');
    user.set(null);
    TestBed.tick();
    expect(localStorage.length).toBe(0);
  });
  it('keeps browsing usable without storage', () => {
    const service = open();
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('quota');
    });
    service.save(response, true);
    expect(service.current()).toBeUndefined();
    expect(service.failed()).toBe(true);
  });
});
