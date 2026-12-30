import { DOCUMENT, Injectable, inject } from '@angular/core';
import { DefaultSneatAppApiBaseUrl, SneatApiBaseUrl } from '@sneat/api-public';
import { RepositoryPreviewService } from './repository-preview.service';
import { CockpitAuthService } from '../auth/cockpit-auth.service';

export interface GitHubAppInstallation {
  readonly installation_id: number;
  readonly account_login: string;
  readonly account_id: number;
  readonly account_type: 'User' | 'Organization';
  readonly account_avatar_url?: string;
  readonly repository_selection: string;
  readonly suspended: boolean;
  readonly updated_at: string;
}

export interface GitHubAppInstallationsResult {
  readonly configured: boolean;
  readonly installations: GitHubAppInstallation[];
  /** Identifies the App on GitHub's sign-in page. Missing while linking is off. */
  readonly oauthClientId?: string;
  /** Linked before users had to confirm their access, so not in use. */
  readonly unverifiedInstallationIds?: readonly number[];
}

export interface GitHubAppRepoEventState {
  readonly owner: string;
  readonly repo: string;
  readonly default_branch?: string;
  readonly last_push_sha?: string;
  readonly last_pushed_at?: string;
  readonly last_webhook_event?: string;
  readonly open_pr_count: number;
  readonly failing_check_count: number;
  readonly updated_at: string;
}

export interface GitHubAppRepository {
  readonly id: number;
  readonly name: string;
  readonly full_name: string;
  readonly owner: string;
  readonly owner_type?: string;
  readonly owner_avatar_url?: string;
  readonly private: boolean;
  readonly description?: string;
  readonly html_url: string;
  readonly default_branch: string;
  readonly archived: boolean;
  readonly fork: boolean;
  readonly language?: string;
  readonly pushed_at?: string;
  readonly updated_at?: string;
  readonly stargazers_count: number;
  readonly open_issues_count: number;
  readonly installation_id: number;
  readonly event_state?: GitHubAppRepoEventState;
}

export interface GitHubAppRepositoriesResponse {
  readonly installations: GitHubAppInstallation[];
  readonly repositories: GitHubAppRepository[];
}

export interface GitHubAppBranch {
  readonly name: string;
  readonly commit_sha: string;
  readonly protected: boolean;
}

export interface GitHubAppBranchesResponse {
  readonly owner: string;
  readonly repo: string;
  readonly page: number;
  readonly has_more: boolean;
  readonly branches: GitHubAppBranch[];
}

const pendingLinkKey = 'cockpit:github-app:pending-link';

/** A failed read. It must not look like an App without installations. */
function unavailable(cause: unknown): Error {
  return new Error('Could not check the Sneat.dev GitHub App.', { cause });
}

@Injectable({ providedIn: 'root' })
export class GitHubAppService {
  private readonly previews = inject(RepositoryPreviewService);
  private readonly auth = inject(CockpitAuthService);
  private readonly apiBaseUrl =
    inject(SneatApiBaseUrl, { optional: true }) ?? DefaultSneatAppApiBaseUrl;

  private readonly document = inject(DOCUMENT);

  readonly installUrl = 'https://github.com/apps/sneat-dev/installations/new';
  readonly manageUrl = 'https://github.com/settings/installations';

  /** Rejects when the read fails. An empty list means there are none. */
  async listInstallations(
    uid: string,
    signal?: AbortSignal,
  ): Promise<GitHubAppInstallationsResult> {
    const scope = this.previews.scope();
    try {
      const response = await this.authedFetch(
        uid,
        '/cockpit/github/installations',
        { method: 'GET', signal },
      );
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = (await response.json()) as {
        configured?: boolean;
        installations?: GitHubAppInstallation[];
        oauth_client_id?: string;
        unverified_installation_ids?: number[];
      };
      const installations = Array.isArray(data.installations)
        ? data.installations
        : [];
      if (scope && this.previews.scope() === scope && !signal?.aborted) {
        this.previews.checkOwners(installations);
      }
      return {
        configured: data.configured === true,
        installations,
        oauthClientId: data.oauth_client_id,
        unverifiedInstallationIds: data.unverified_installation_ids ?? [],
      };
    } catch (error) {
      throw unavailable(error);
    }
  }

  /**
   * Sends the browser to GitHub, where the user confirms who they are. GitHub
   * then returns them to the setup page with a code for `linkInstallation`.
   */
  async signInToLink(
    uid: string,
    installationId: number,
    signal?: AbortSignal,
  ): Promise<void> {
    const { oauthClientId } = await this.listInstallations(uid, signal).catch(
      () => {
        throw new Error(
          'Could not link the Sneat.dev GitHub App right now. Please try again.',
        );
      },
    );
    if (signal?.aborted) return;
    if (!oauthClientId) {
      throw new Error(
        'Linking the Sneat.dev GitHub App is not configured on this server yet.',
      );
    }
    const state = crypto.randomUUID();
    sessionStorage.setItem(
      pendingLinkKey,
      JSON.stringify({ state, installationId }),
    );
    const { location } = this.document;
    const url = new URL('https://github.com/login/oauth/authorize');
    url.search = new URLSearchParams({
      client_id: oauthClientId,
      redirect_uri: `${location.origin}/github-app/setup`,
      state,
    }).toString();
    location.assign(url.href);
  }

  /**
   * Returns the installation that this tab went to GitHub for, once. A state
   * that this tab did not create means that someone else made the link.
   */
  takePendingLink(state: string | null): number | null {
    const stored = sessionStorage.getItem(pendingLinkKey);
    if (!state || !stored) return null;
    sessionStorage.removeItem(pendingLinkKey);
    const pending = JSON.parse(stored) as {
      state: string;
      installationId: number;
    };
    return pending.state === state ? pending.installationId : null;
  }

  async linkInstallation(
    uid: string,
    installationId: number,
    code: string,
    signal?: AbortSignal,
  ): Promise<GitHubAppInstallation> {
    if (!Number.isSafeInteger(installationId) || installationId <= 0) {
      throw new Error('Invalid GitHub App installation ID.');
    }
    const response = await this.authedFetch(
      uid,
      '/cockpit/github/installations/link',
      {
        method: 'POST',
        body: JSON.stringify({ installation_id: installationId, code }),
        signal,
      },
    );
    if (!response.ok) {
      if (response.status === 503) {
        throw new Error(
          'The Sneat.dev GitHub App is not configured on this server yet.',
        );
      }
      if (response.status === 403) {
        throw new Error(
          'Your GitHub account cannot access that installation. It may have been uninstalled, or you may be signed in to GitHub with another account.',
        );
      }
      if (response.status === 422) {
        throw new Error('The GitHub sign-in has expired. Please try again.');
      }
      if (response.status === 401) {
        throw new Error('Please sign in again to link this GitHub App.');
      }
      throw new Error(
        'Could not link the Sneat.dev GitHub App right now. Please try again.',
      );
    }
    return (await response.json()) as GitHubAppInstallation;
  }

  /** Rejects when the read fails. An empty list means there are none. */
  async listRepositories(
    uid: string,
    signal?: AbortSignal,
  ): Promise<GitHubAppRepositoriesResponse> {
    const scope = this.previews.scope();
    try {
      const response = await this.authedFetch(
        uid,
        '/cockpit/github/repositories',
        { method: 'GET', signal },
      );
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = (await response.json()) as GitHubAppRepositoriesResponse;
      const result = {
        installations: Array.isArray(data.installations)
          ? data.installations
          : [],
        repositories: Array.isArray(data.repositories) ? data.repositories : [],
      };
      if (scope && this.previews.scope() === scope && !signal?.aborted) {
        this.previews.save(result);
      }
      return result;
    } catch (error) {
      throw unavailable(error);
    }
  }

  async listBranches(
    uid: string,
    owner: string,
    repo: string,
    page = 1,
    signal?: AbortSignal,
  ): Promise<GitHubAppBranchesResponse | null> {
    try {
      const path = `/cockpit/github/repos/${encodeURIComponent(owner)}/${encodeURIComponent(repo)}/branches?page=${Math.max(1, page)}`;
      const response = await this.authedFetch(uid, path, {
        method: 'GET',
        signal,
      });
      if (!response.ok) {
        return null;
      }
      const data = (await response.json()) as GitHubAppBranchesResponse;
      return {
        owner: data.owner ?? owner,
        repo: data.repo ?? repo,
        page: data.page ?? page,
        has_more: data.has_more === true,
        branches: Array.isArray(data.branches) ? data.branches : [],
      };
    } catch {
      return null;
    }
  }

  private async authedFetch(
    uid: string,
    endpoint: string,
    init: { method: 'GET' | 'POST'; body?: string; signal?: AbortSignal },
  ): Promise<Response> {
    const scope = this.previews.scope();
    const token = await this.auth.getAccountToken(uid);
    if (this.auth.user()?.uid !== uid || init.signal?.aborted) {
      throw new Error('Your Cockpit account changed.');
    }
    const base = this.apiBaseUrl.replace(/\/+$/, '');
    const path = endpoint.startsWith('/') ? endpoint : `/${endpoint}`;
    const response = await fetch(`${base}${path}`, {
      method: init.method,
      headers: {
        Authorization: `Bearer ${token}`,
        ...(init.body ? { 'Content-Type': 'application/json' } : {}),
      },
      body: init.body,
      signal: init.signal,
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
    });
    if (
      scope &&
      scope === this.previews.scope() &&
      !init.signal?.aborted &&
      (endpoint === '/cockpit/github/installations' ||
        endpoint === '/cockpit/github/repositories') &&
      [401, 403, 404].includes(response.status)
    ) {
      this.previews.clear();
    }
    return response;
  }
}
