import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { SneatApiBaseUrl } from '@sneat/api-public';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CockpitAuthService, type CockpitAuthUser } from '../auth/cockpit-auth.service';
import {
  CockpitThemeAccountStore,
  CockpitThemeService,
  type ThemeChoice,
} from './cockpit-theme.service';

const user = signal<CockpitAuthUser | null>(null);
const request = vi.fn<CockpitThemeAccountStore['request']>();
const scheme = document.documentElement.dataset;
let service: CockpitThemeService;

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { resolve, promise };
}

function create() {
  TestBed.configureTestingModule({
    providers: [
      { provide: CockpitAuthService, useValue: { user } },
      { provide: CockpitThemeAccountStore, useValue: { request } },
    ],
  });
  service = TestBed.inject(CockpitThemeService);
  TestBed.tick();
}

describe('Cockpit browser and account themes', () => {
  beforeEach(() => {
    localStorage.clear();
    user.set(null);
    request.mockReset();
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.unstubAllGlobals();
    document.documentElement.classList.remove('ion-palette-dark');
    delete scheme['theme'];
  });
  it('defaults to light appearance until explicitly overridden and persists signed-out choices locally', () => {
    const media = Object.assign(new EventTarget(), { matches: true });
    vi.stubGlobal('matchMedia', () => media);
    create();
    expect(service.choice()).toBe('light');
    expect(scheme['theme']).toBe('light');
    expect(
      document.documentElement.classList.contains('ion-palette-dark'),
    ).toBe(false);
    service.set('dark');
    expect(scheme['theme']).toBe('dark');
    expect(
      document.documentElement.classList.contains('ion-palette-dark'),
    ).toBe(true);
    media.dispatchEvent(new Event('change'));
    expect(scheme['theme']).toBe('dark');
    expect(localStorage.getItem('sneat.cockpit.theme')).toBe('dark');
    TestBed.resetTestingModule();
    create();
    expect(service.choice()).toBe('dark');
    service.set('system');
    media.matches = false;
    media.dispatchEvent(new Event('change'));
    expect(scheme['theme']).toBe('light');
    media.matches = true;
    media.dispatchEvent(new Event('change'));
    expect(scheme['theme']).toBe('dark');
    expect(request).not.toHaveBeenCalled();
  });

  it('ignores a stale account read after a local selection or an account switch', async () => {
    const aliceRead = deferred<ThemeChoice>();
    const bobRead = deferred<ThemeChoice>();
    request.mockImplementation((uid, _signal, theme) =>
      theme
        ? Promise.resolve(theme)
        : uid === 'alice'
          ? aliceRead.promise
          : bobRead.promise,
    );
    create();
    service.set('light');
    user.set({ uid: 'alice' });
    TestBed.tick();
    service.set('dark');
    await vi.waitFor(() => expect(service.state()).toBe('idle'));
    aliceRead.resolve('system');
    await Promise.resolve();
    expect(service.choice()).toBe('dark');
    user.set({ uid: 'bob' });
    TestBed.tick();
    expect(service.choice()).toBe('light');
    user.set(null);
    TestBed.tick();
    bobRead.resolve('dark');
    await Promise.resolve();
    expect(service.choice()).toBe('light');
  });

  it('serializes multiple in-flight writes and reports failed persistence until retry succeeds', async () => {
    const first = deferred<ThemeChoice>();
    request
      .mockResolvedValueOnce('system')
      .mockImplementationOnce(() => first.promise)
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce('light');
    user.set({ uid: 'alice' });
    create();
    await vi.waitFor(() => expect(service.state()).toBe('idle'));
    service.set('dark');
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
    service.set('light');
    expect(request).toHaveBeenCalledTimes(2);
    first.resolve('dark');
    await vi.waitFor(() => expect(service.state()).toBe('write-error'));
    expect(service.choice()).toBe('light');
    expect(
      JSON.parse(localStorage.getItem('sneat.cockpit.theme:alice') ?? '{}'),
    ).toEqual({ theme: 'light', pending: true });
    service.retry();
    await vi.waitFor(() => expect(service.state()).toBe('idle'));
    expect(
      JSON.parse(localStorage.getItem('sneat.cockpit.theme:alice') ?? '{}')
        .pending,
    ).toBe(false);
    expect(localStorage.getItem('sneat.cockpit.theme')).toBeNull();
  });

  it('uses scoped fallback when an account read fails and loads the remote choice on retry', async () => {
    localStorage.setItem(
      'sneat.cockpit.theme:alice',
      JSON.stringify({ theme: 'dark', pending: false }),
    );
    request
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce('system');
    user.set({ uid: 'alice' });
    create();
    await vi.waitFor(() => expect(service.state()).toBe('read-error'));
    expect(service.choice()).toBe('dark');
    service.retry();
    await vi.waitFor(() => expect(service.state()).toBe('idle'));
    expect(service.choice()).toBe('system');
  });

  it('does not send a bearer when the account changes while its token is resolving', async () => {
    const token = deferred<string>();
    const fetcher = vi.fn();
    vi.stubGlobal('fetch', fetcher);
    user.set({ uid: 'alice' });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: CockpitAuthService,
          useValue: { user, getAccountToken: () => token.promise },
        },
      ],
    });
    const pending = TestBed.inject(CockpitThemeAccountStore).request(
      'alice',
      new AbortController().signal,
      'dark',
    );
    user.set({ uid: 'bob' });
    token.resolve('test-only');
    await expect(pending).rejects.toThrow('account changed');
    expect(fetcher).not.toHaveBeenCalled();
  });

  it('requests theme preferences from https://api.sneat.cloud/v0/cockpit/preferences/theme by default and honors SneatApiBaseUrl', async () => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ theme: 'dark' }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetcher);
    user.set({ uid: 'alice' });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: CockpitAuthService,
          useValue: { user, getAccountToken: async () => 'token-alice' },
        },
      ],
    });
    const theme = await TestBed.inject(CockpitThemeAccountStore).request(
      'alice',
      new AbortController().signal,
      'dark',
    );
    expect(theme).toBe('dark');
    expect(fetcher).toHaveBeenCalledWith(
      'https://api.sneat.cloud/v0/cockpit/preferences/theme',
      expect.objectContaining({
        method: 'PUT',
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
        headers: {
          Authorization: 'Bearer token-alice',
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ theme: 'dark' }),
      }),
    );

    TestBed.resetTestingModule();
    fetcher.mockClear().mockResolvedValue(
      new Response(JSON.stringify({ theme: 'light' }), { status: 200 }),
    );
    TestBed.configureTestingModule({
      providers: [
        { provide: SneatApiBaseUrl, useValue: '/v0/' },
        {
          provide: CockpitAuthService,
          useValue: { user, getAccountToken: async () => 'token-alice' },
        },
      ],
    });
    await TestBed.inject(CockpitThemeAccountStore).request(
      'alice',
      new AbortController().signal,
    );
    expect(fetcher).toHaveBeenCalledWith(
      '/v0/cockpit/preferences/theme',
      expect.objectContaining({ method: 'GET' }),
    );
  });
});
