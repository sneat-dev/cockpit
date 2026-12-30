import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  linkedSignal,
  resource,
  signal,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { GitHubSignInComponent } from '../auth/github-sign-in.component';
import {
  GitHubAccount,
  GitHubAuditService,
} from '../github/github-audit.service';
import { GitHubConnectComponent } from '../github/github-connect.component';
import {
  CodeGrapherPreview,
  CodeGrapherTarget,
  filterCodeGrapherSymbols,
} from './codegrapher-preview';
import { CodeGrapherEgoGraphComponent } from './codegrapher-ego-graph.component';
import { DataTugPreview, DataTugTarget } from './datatug-preview';
import { OnboardingAnalysis } from './onboarding-analyzer';
import {
  OnboardingDiscoveryService,
  ScanProgressUpdate,
} from './onboarding-discovery.service';
import { RehearsePreview, RehearseTarget } from './rehearse-preview';

@Component({
  selector: 'cockpit-onboarding-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonContent,
    GitHubConnectComponent,
    GitHubSignInComponent,
    CodeGrapherEgoGraphComponent,
  ],
  providers: [GitHubAuditService, OnboardingDiscoveryService],
  templateUrl: './onboarding-page.component.html',
  styleUrl: './onboarding-page.component.scss',
})
export class OnboardingPageComponent {
  private readonly auth = inject(CockpitAuthService);
  private readonly github = inject(GitHubAuditService);
  private readonly discovery = inject(OnboardingDiscoveryService);
  private readonly router = inject(Router);

  protected readonly otherSignIn = {
    returnUrl: '/onboarding',
    method: 'other',
  };

  protected readonly status = this.auth.status;
  protected readonly githubId = computed(() => this.auth.user()?.githubId);
  protected readonly includeArchived = signal(false);

  protected readonly self = resource({
    params: this.githubId,
    loader: ({ params, abortSignal }) =>
      this.github.account(params, abortSignal),
  });

  protected readonly login = computed(() =>
    this.self.hasValue() ? this.self.value().login : undefined,
  );

  protected readonly orgs = resource({
    params: this.login,
    loader: ({ params, abortSignal }) =>
      this.github.organizations(params, 1, abortSignal),
  });

  protected readonly selectedAccount = linkedSignal<GitHubAccount | undefined>(
    () => (this.self.hasValue() ? this.self.value() : undefined),
  );

  protected readonly scanProgress = signal<ScanProgressUpdate | null>(null);

  protected readonly analysisResource = resource({
    params: () => {
      const account = this.selectedAccount();
      return account
        ? { account, includeArchived: this.includeArchived() }
        : undefined;
    },
    loader: ({ params, abortSignal }) => {
      this.scanProgress.set(null);
      return this.discovery
        .scanAccount(
          params.account,
          {
            includeArchived: params.includeArchived,
            onProgress: (update) => this.scanProgress.set(update),
          },
          abortSignal,
        )
        .finally(() => this.scanProgress.set(null));
    },
  });

  protected readonly confirmedProjects = signal<ReadonlySet<string>>(new Set());
  protected readonly dismissedProjects = signal<ReadonlySet<string>>(new Set());
  protected readonly confirmedEfforts = signal<ReadonlySet<string>>(new Set());
  protected readonly dismissedEfforts = signal<ReadonlySet<string>>(new Set());
  protected readonly selectedCodeGrapherTarget = signal<
    CodeGrapherTarget | undefined
  >(undefined);
  protected readonly symbolQuery = signal('');
  protected readonly selectedHotspotFile = signal<string | null>(null);
  protected readonly focusedHotspotFile = signal<string | null>(null);
  protected readonly activeHotspotFile = computed(
    () => this.focusedHotspotFile() ?? this.selectedHotspotFile(),
  );
  protected readonly selectedDataTugTarget = signal<DataTugTarget | undefined>(
    undefined,
  );
  protected readonly selectedRehearseTarget = signal<
    RehearseTarget | undefined
  >(undefined);

  protected readonly codegrapherPreviewResource = resource({
    params: this.selectedCodeGrapherTarget,
    loader: ({ params, abortSignal }) =>
      this.discovery.loadCodeGrapherPreview(params, abortSignal),
  });

  protected readonly datatugPreviewResource = resource({
    params: this.selectedDataTugTarget,
    loader: ({ params, abortSignal }) =>
      this.discovery.loadDataTugPreview(params, abortSignal),
  });

  protected readonly rehearsePreviewResource = resource({
    params: this.selectedRehearseTarget,
    loader: ({ params, abortSignal }) =>
      this.discovery.loadRehearsePreview(params, abortSignal),
  });

  protected readonly codegrapherPreview = computed<
    CodeGrapherPreview | undefined
  >(() =>
    this.codegrapherPreviewResource.hasValue()
      ? this.codegrapherPreviewResource.value()
      : undefined,
  );

  protected readonly datatugPreview = computed<DataTugPreview | undefined>(() =>
    this.datatugPreviewResource.hasValue()
      ? this.datatugPreviewResource.value()
      : undefined,
  );

  protected readonly rehearsePreview = computed<RehearsePreview | undefined>(
    () =>
      this.rehearsePreviewResource.hasValue()
        ? this.rehearsePreviewResource.value()
        : undefined,
  );

  protected readonly filteredCodeGrapherSymbols = computed(() => {
    const preview = this.codegrapherPreview();
    if (!preview) return [];
    return filterCodeGrapherSymbols(
      preview.symbols,
      this.symbolQuery(),
      20,
      this.activeHotspotFile(),
    );
  });

  protected readonly analysis = computed<OnboardingAnalysis | undefined>(() => {
    if (this.analysisResource.hasValue()) {
      return this.analysisResource.value();
    }
    return this.scanProgress()?.partial;
  });

  /** The scan ended without one complete read: its totals are unknown, not zero. */
  protected readonly nothingRead = computed(() => {
    const data = this.analysis();
    return (
      !!data &&
      data.stats.scannedRepos === 0 &&
      (data.unreadRepos.length > 0 || !!data.limitMessage)
    );
  });

  /** GitHub's limit left not even a cached repository to name. */
  protected readonly nothingListed = computed(
    () =>
      this.nothingRead() &&
      !this.analysis()?.unreadRepos.length &&
      !this.analysis()?.stats.skippedArchivedRepos,
  );

  protected readonly scanPercent = computed(() => {
    const progress = this.scanProgress();
    if (!progress || progress.total <= 0) return 0;
    return Math.min(100, Math.round((progress.scanned / progress.total) * 100));
  });

  protected readonly visibleProjects = computed(() => {
    const data = this.analysis();
    if (!data) return [];
    const confirmed = this.confirmedProjects();
    const dismissed = this.dismissedProjects();
    return data.projects
      .filter((p) => !dismissed.has(p.id))
      .map((p) => ({ ...p, confirmed: confirmed.has(p.id) }));
  });

  protected readonly visibleEfforts = computed(() => {
    const data = this.analysis();
    if (!data) return [];
    const confirmed = this.confirmedEfforts();
    const dismissed = this.dismissedEfforts();
    return data.efforts
      .filter((e) => !dismissed.has(e.id))
      .map((e) => ({ ...e, confirmed: confirmed.has(e.id) }));
  });

  // The sign-in component asks for this when the GitHub email belongs to an
  // account with another sign-in method. This page has no such methods itself.
  protected openOtherSignIn(requested: boolean): void {
    if (requested) {
      void this.router.navigate(['/login'], { queryParams: this.otherSignIn });
    }
  }

  protected selectAccount(account: GitHubAccount): void {
    this.selectedAccount.set(account);
    this.selectedCodeGrapherTarget.set(undefined);
    this.selectedDataTugTarget.set(undefined);
    this.selectedRehearseTarget.set(undefined);
    this.symbolQuery.set('');
    this.selectedHotspotFile.set(null);
    this.focusedHotspotFile.set(null);
  }

  protected toggleIncludeArchived(): void {
    this.includeArchived.update((v) => !v);
  }

  protected confirmProject(id: string): void {
    this.confirmedProjects.update((prev) => new Set([...prev, id]));
  }

  protected dismissProject(id: string): void {
    this.dismissedProjects.update((prev) => new Set([...prev, id]));
  }

  protected confirmEffort(id: string): void {
    this.confirmedEfforts.update((prev) => new Set([...prev, id]));
  }

  protected dismissEffort(id: string): void {
    this.dismissedEfforts.update((prev) => new Set([...prev, id]));
  }

  protected inspectCodeGrapher(target: CodeGrapherTarget): void {
    this.symbolQuery.set('');
    this.selectedHotspotFile.set(null);
    this.focusedHotspotFile.set(null);
    this.selectedCodeGrapherTarget.set(target);
  }

  protected toggleHotspotFile(filePath: string | null): void {
    this.selectedHotspotFile.set(filePath);
    if (filePath === null) {
      this.focusedHotspotFile.set(null);
    }
  }

  protected focusHotspotFile(filePath: string | null): void {
    this.focusedHotspotFile.set(filePath);
  }

  protected pickEgoGraphSymbol(symbolName: string): void {
    this.symbolQuery.set(symbolName);
  }

  protected inspectDataTug(target: DataTugTarget): void {
    this.selectedDataTugTarget.set(target);
  }

  protected inspectRehearse(target: RehearseTarget): void {
    this.selectedRehearseTarget.set(target);
  }

  protected updateSymbolQuery(event: Event): void {
    const input = event.target as HTMLInputElement | null;
    this.symbolQuery.set(input?.value ?? '');
  }
}
