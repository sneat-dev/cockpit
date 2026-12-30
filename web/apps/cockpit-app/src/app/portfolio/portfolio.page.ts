import { downloadReview } from './download';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  Injector,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { IonReorder } from '@ionic/angular/ion-reorder';
import { IonReorderGroup } from '@ionic/angular/ion-reorder-group';
import {
  SpacePortfolio,
  PortfolioContext,
  PortfolioSpace,
  Source,
  Operation,
  readSnapshot,
  repoInput,
} from './space-portfolio';
import { GitHubAppService } from '../github/github-app.service';
import { PortfolioFocus } from './focus';
import { IonContent } from '@ionic/angular/ion-content';
import { DetailPaneDirective } from '../shared/detail-pane.directive';
import { LeaveDialogComponent } from './leave-dialog.component';
import {
  NavigationCancel,
  NavigationCancellationCode,
  NavigationEnd,
  NavigationError,
  NavigationSkipped,
  Router,
  RouterLink,
} from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import {
  actions,
  Decision,
  describeDecision,
  Intent,
  Item,
  kinds,
  Review,
  Role,
} from './inventory';
import { prepare } from './proposal';
import { target } from './decision';
import { picker, scan } from './local-scan';
import { Renewals } from './renewals';

const views = ['Discover', 'Develop', 'Grow', 'Flow', 'Renewals'] as const;
type View = (typeof views)[number];
const filters = [
  'All',
  'Dormant',
  'Ended',
  'Archived',
  'Unlinked',
  'SEO drafts',
  'Drafts',
] as const;
type Filter = (typeof filters)[number];

@Component({
  selector: 'cockpit-portfolio',
  imports: [
    DetailPaneDirective,
    LeaveDialogComponent,
    IonReorder,
    IonReorderGroup,
    IonContent,
    FormsModule,
    RouterLink,
  ],
  providers: [Renewals],
  templateUrl: './portfolio.page.html',
  styleUrl: './portfolio.page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PortfolioPage {
  private readonly auth = inject(CockpitAuthService);
  private readonly renewals = inject(Renewals);
  protected readonly signedIn = computed(
    () => this.auth.status() === 'authenticated',
  );
  protected readonly githubId = computed(() =>
    this.signedIn() ? this.auth.user()?.githubId : undefined,
  );
  protected readonly destination = signal('');
  protected readonly chosen = signal('');
  protected readonly confirmedCheckout = signal(false);
  protected readonly target = target;
  protected readonly eligible = computed(() =>
    this.items().filter((i) => {
      const r = this.reviews().get(i.id);
      return (
        (i.kind === 'Idea' || i.kind === 'Website') &&
        (r?.decision || r?.intent)
      );
    }),
  );
  protected readonly proposal = computed(() => {
    const item = this.eligible().find((i) => i.id === this.chosen());
    const githubId = this.githubId();
    const review = item && this.reviews().get(item.id);
    if (!item || !githubId || !review) return {};
    try {
      return {
        change: prepare(
          item,
          review,
          githubId,
          this.destination(),
          this.confirmedCheckout(),
        ),
      };
    } catch (e) {
      return { error: e instanceof Error ? e.message : 'Check this decision.' };
    }
  });
  protected download(focus = false) {
    const change = focus
      ? this.focus.proposal().change
      : this.proposal().change;
    if (
      !change ||
      (!focus && !this.report()) ||
      change.githubId !== this.githubId()
    )
      return;
    downloadReview(change);
  }
  protected readonly supportsPicker = !!picker();
  protected readonly views = views;
  protected readonly filters = filters;
  protected readonly kinds = kinds;
  protected readonly actions = actions;
  protected readonly items = signal<Item[]>([]);
  protected readonly focus = new PortfolioFocus(this.items, this.githubId);
  protected readonly services = signal<Item[]>([]);
  protected readonly reviews = signal(new Map<string, Review>());
  protected readonly view = signal<View>('Discover');
  protected readonly phase = signal<Filter>('All');
  protected readonly kind = signal('All');
  protected readonly role = signal('All');
  protected readonly search = signal('');
  protected readonly selected = signal<Item | null>(null);
  protected readonly notice = signal('');
  protected readonly renewalNotice = signal('');
  protected readonly busy = signal(false);
  protected readonly loading = signal(false);
  protected readonly count = signal(50);
  protected readonly report = signal(false);
  protected readonly action = signal<Decision['action'] | ''>('');
  protected readonly reason = signal('');
  protected readonly intent = signal<Intent | ''>('');
  protected readonly responsibility = signal<Role>('Unconfirmed');
  private active?: AbortController;
  private renewalRead?: AbortController;
  private expiry?: ReturnType<typeof setTimeout>;
  protected readonly snapshotDate = signal('');
  protected readonly fromDate = signal('');
  protected readonly signingIn = signal(false);
  protected readonly spaces = signal<PortfolioSpace[]>([]);
  protected readonly space = signal<PortfolioSpace | undefined>(undefined);
  protected readonly source = signal<Source | undefined>(undefined);
  protected readonly repo = signal('');
  protected readonly editing = signal(false);
  protected readonly local = signal(false);
  protected readonly syncing = signal(false);
  protected readonly problem = signal('');
  protected readonly canEdit = computed(() =>
    ['owner', 'admin'].includes(this.space()?.role ?? ''),
  );
  protected readonly validRepo = computed(() => !!repoInput(this.repo()));
  private readonly visible = signal(true);
  private readonly cloud = inject(SpacePortfolio);
  private readonly context = inject(PortfolioContext);
  private pendingCloud?: AbortController;

  private readonly injector = inject(Injector);
  protected readonly creating = signal(false);
  protected readonly branch = signal('main');
  protected readonly options = signal<string[] | null>(null);
  protected readonly listing = signal(false);
  private listingRequest?: AbortController;
  protected readonly starter = computed(() => {
    const r = repoInput(this.repo());
    return r &&
      /^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,199}$/.test(this.branch()) &&
      this.branch()
        .split('/')
        .every(
          (part) => part && !part.startsWith('.') && !part.endsWith('.lock'),
        ) &&
      !this.branch().includes('..')
      ? 'https://github.com/' +
          r.org +
          '/' +
          r.repo +
          '/new/' +
          encodeURIComponent(this.branch()) +
          '?filename=portfolio%2Ffocus.yaml&value=items%3A%20%5B%5D%0A'
      : '';
  });
  private resetOptions() {
    this.listingRequest?.abort();
    this.listing.set(false);
    this.options.set(null);
    this.creating.set(false);
  }
  protected toggleEditor() {
    this.resetOptions();
    this.editing.update((v) => !v);
    this.repo.set('');
  }
  protected beginCreate() {
    const next = !this.creating();
    this.resetOptions();
    this.creating.set(next);
    if (next) {
      this.repo.set('');
      this.branch.set('main');
    }
  }
  protected async browse() {
    const uid = this.auth.user()?.uid;
    if (!uid || !this.canEdit()) return;
    this.resetOptions();
    const c = new AbortController();
    this.listingRequest = c;
    this.listing.set(true);
    try {
      const data = await this.injector
        .get(GitHubAppService)
        .listRepositories(uid, c.signal);
      if (!c.signal.aborted)
        this.options.set(
          [
            ...new Set(
              (data?.repositories ?? [])
                .map((r) => r.full_name)
                .filter((name) => typeof name === 'string' && repoInput(name)),
            ),
          ].sort(),
        );
    } catch {
      if (!c.signal.aborted) this.options.set([]);
    } finally {
      if (!c.signal.aborted) this.listing.set(false);
    }
  }
  private cancelCloud() {
    this.resetOptions();
    this.pendingCloud?.abort();
    this.pendingCloud = undefined;
    this.syncing.set(false);
    this.problem.set('');
    this.editing.set(false);
    this.repo.set('');
  }
  private resetCloud() {
    this.cancelCloud();
    this.spaces.set([]);
    this.space.set(undefined);
    this.source.set(undefined);
    this.local.set(false);
  }
  protected readonly confirmation = signal<{
    question: string;
    label: string;
    run: () => void;
  } | null>(null);
  protected accept() {
    const action = this.confirmation();
    this.confirmation.set(null);
    action?.run();
  }
  /** What "Stage decision" stores for the open item. */
  private readonly edit = computed<Review | undefined>(() => {
    const role = this.responsibility(),
      action = this.action();
    if (role === 'Unconfirmed') return undefined;
    if (role === 'Excluded') return { role };
    return {
      role,
      decision: action ? { action, reason: this.reason().trim() } : undefined,
      intent: this.intent() || undefined,
    };
  });
  private readonly edited = computed(() => {
    const item = this.selected();
    return (
      !!item &&
      JSON.stringify(this.edit()) !==
        JSON.stringify(this.reviews().get(item.id))
    );
  });
  private readonly unsaved = computed(
    () => this.focus.unsaved() || this.reviews().size > 0 || this.edited(),
  );
  private readonly router = inject(Router);
  private readonly leaveDialog = viewChild(LeaveDialogComponent);
  /** The user agreed to leave, and that navigation has not ended yet. */
  private agreed = false;
  /** Used by the route guard, because leaving clears what is not saved. */
  async canLeave(): Promise<boolean> {
    if (!this.unsaved() || this.agreed) return true;
    const asked = this.router.currentNavigation();
    const leave = !!(await this.leaveDialog()?.ask());
    // The answer can also come from a newer navigation that replaced this one.
    if (asked?.id !== this.router.currentNavigation()?.id) return false;
    this.agreed = leave;
    if (!leave && asked?.trigger === 'popstate') await this.returnToEntry();
    return leave;
  }
  private entry?: string;
  /**
   * The router counts entries to undo a Back. It miscounts when this page took
   * the place of a detail pane, because a pane adds an entry of its own.
   */
  private async returnToEntry() {
    const { navigation } = window;
    if (this.entry && navigation.currentEntry?.key !== this.entry)
      await navigation
        .traverseTo(this.entry)
        // The browser may have dropped the entry. Then the router has its try.
        .finished?.catch(() => undefined);
  }
  private watchNavigation() {
    this.router.events.pipe(takeUntilDestroyed()).subscribe((event) => {
      const ended =
        event instanceof NavigationEnd ||
        event instanceof NavigationError ||
        event instanceof NavigationSkipped ||
        // A redirect, such as to Log in, goes on with the same answer.
        (event instanceof NavigationCancel &&
          event.code !== NavigationCancellationCode.Redirect);
      if (!ended) return;
      this.agreed = false;
      this.leaveDialog()?.answer(false);
    });
  }
  /** A navigation closes the pane before the guard has asked. */
  protected closeDetails() {
    if (!this.router.currentNavigation()) this.resetSelection();
  }
  private withDiscard(run: () => void, disconnect = false) {
    const dirty = this.unsaved();
    if (!dirty && !disconnect) return run();
    this.confirmation.set({
      question:
        (disconnect
          ? 'Disconnect this repository for everyone in this Space? Git files will stay unchanged. '
          : '') + (dirty ? 'Unsaved portfolio changes will be discarded.' : ''),
      label: disconnect ? 'Confirm disconnect' : 'Discard changes',
      run,
    });
  }
  protected changeSpace(event: Event) {
    const el = event.target as HTMLSelectElement;
    const next = this.spaces().find((s) => s.id === el.value);
    el.value = this.space()?.id ?? '';
    if (next)
      this.withDiscard(() => {
        this.context.choose(next.id);
        void this.openCloud(next);
      });
  }
  protected reloadCloud() {
    this.withDiscard(() => void this.openCloud(this.space()));
  }
  protected modify(action: 'select' | 'forget') {
    const space = this.space();
    if (
      !space ||
      !this.canEdit() ||
      this.syncing() ||
      (action === 'select' && !this.validRepo())
    )
      return;
    this.withDiscard(() => {
      if (space === this.space() && this.canEdit() && !this.syncing())
        void this.openCloud(space, action);
    }, action === 'forget');
  }
  private async openCloud(
    selected?: PortfolioSpace,
    action: Operation = 'open',
  ) {
    const input = this.repo();
    const creating = this.creating();
    const current = selected === this.space() ? this.source() : undefined;
    this.clearInventory();
    this.cancelCloud();
    this.local.set(false);
    this.space.set(selected);
    this.source.set(current);
    const request = new AbortController();
    this.pendingCloud = request;
    const signal = request.signal;
    this.syncing.set(true);
    try {
      let space = selected;
      if (!space) {
        const choices = await this.cloud.spaces(signal);
        signal.throwIfAborted();
        this.spaces.set(choices);
        space = this.context.initial(choices);
        this.space.set(space);
      }
      if (!space || (!space.id && action === 'open')) return;
      const result = await this.cloud.request(
        space,
        action,
        current,
        input,
        signal,
      );
      signal.throwIfAborted();
      if (!space.id) {
        const created = { ...space, id: result.spaceId };
        this.spaces.update((options) =>
          options.map((s) => (s === space ? created : s)),
        );
        this.space.set(created);
      }
      this.source.set(result.source);
      if (result.problem) {
        this.problem.set(
          result.problem === 'limit'
            ? 'Portfolio exceeds the online limit. Open a local checkout.'
            : result.problem === 'upstream'
              ? 'GitHub is temporarily unavailable. Try again later.'
              : result.problem === 'invalid'
                ? 'Check the portfolio paths. Links and submodules cannot be read as records.'
                : 'Check your GitHub read access and the app installation. After a rename or transfer, ask an admin to reconnect the repository.',
        );
        return;
      }
      if (!result.source) return;
      const db = await readSnapshot(result, signal);
      signal.throwIfAborted();
      const items = db.items();
      this.items.set(items);
      this.focus.load(db);
      const name = result.source.org + '/' + result.source.repo;
      this.focus.destination.set(name);
      this.notice.set(
        name +
          ' · ' +
          result.revision?.slice(0, 12) +
          ' · ' +
          items.length +
          ' items' +
          (db.skipped ? ' · ' + db.skipped + ' unreadable files' : ''),
      );
    } catch (error) {
      if (signal.aborted) return;
      const status = (error as { status?: number })?.status;
      this.problem.set(
        status === 429
          ? 'Too many portfolio requests. Try again later.'
          : status === 409
            ? 'Another admin changed the repository. Reload before editing.'
            : status === 413
              ? 'Portfolio exceeds the online limit. Open a local checkout.'
              : status === 422
                ? 'Check the Space and repository. It must contain portfolio records or SpecsCore Ideas.'
                : status === 403
                  ? 'Check Space permissions, repository access and the GitHub App.'
                  : 'Could not load the GitHub portfolio. Retry to check the current setting.',
      );
      if (action === 'select') {
        this.creating.set(creating);
        this.repo.set(input);
        this.editing.set(true);
      }
    } finally {
      if (!signal.aborted) this.syncing.set(false);
    }
  }
  constructor() {
    this.watchNavigation();
    let previous: { uid: string; githubId?: string } | null = null;
    effect(() => {
      const current =
        this.signedIn() && this.visible() ? this.auth.user() : null;
      // The first GitHub link can arrive after this user started a scan.
      if (
        previous &&
        (previous.uid !== current?.uid ||
          (previous.githubId !== undefined &&
            previous.githubId !== current?.githubId))
      )
        untracked(() => this.clear());
      if (
        current?.githubId &&
        (previous?.githubId !== current.githubId ||
          previous.uid !== current.uid)
      ) {
        untracked(() => {
          if (
            !this.local() &&
            !this.busy() &&
            !this.items().length &&
            !this.reviews().size &&
            !this.services().length
          )
            void this.openCloud();
        });
      }
      previous = current;
    });
    effect((onCleanup) => {
      if (!this.unsaved()) return;
      const ask = (event: Event) => event.preventDefault();
      window.addEventListener('beforeunload', ask);
      onCleanup(() => window.removeEventListener('beforeunload', ask));
    });
    inject(DestroyRef).onDestroy(() => this.clear());
  }
  protected async signIn() {
    if (this.signingIn()) return;
    this.signingIn.set(true);
    try {
      await this.auth.signInWithGitHub();
      this.renewalNotice.set('');
    } catch {
      this.renewalNotice.set(
        'Sign-in did not finish. You can continue reviewing local items.',
      );
    } finally {
      this.signingIn.set(false);
    }
  }
  ionViewWillEnter() {
    this.visible.set(true);
    // Missing in older browsers. The router alone restores the entry there.
    this.entry = window.navigation?.currentEntry?.key;
  }
  ionViewWillLeave() {
    this.visible.set(false);
    this.clear();
    this.switchView('Discover');
  }
  protected readonly all = computed(() => [
    ...this.items(),
    ...this.services(),
  ]);
  protected readonly reviewText = computed(() =>
    this.all()
      .flatMap((i) => {
        const review = this.reviews().get(i.id);
        return review ? [describeDecision(i, review)] : [];
      })
      .join('\n\n'),
  );
  protected readonly scoped = computed(() => {
    const view = this.view();
    const q = this.search().trim().toLowerCase();
    const kind = this.kind(),
      role = this.role(),
      reviews = this.reviews();
    const result = this.all().filter((i) => {
      const r = reviews.get(i.id);
      if (
        role === 'All'
          ? r?.role === 'Excluded'
          : (r?.role ?? 'Unconfirmed') !== role
      )
        return false;
      if (kind !== 'All' && i.kind !== kind) return false;
      if (view === 'Develop' && !['Project', 'Repository'].includes(i.kind))
        return false;
      if (view === 'Grow' && !['Website', 'Product'].includes(i.kind))
        return false;
      if (
        view === 'Flow' &&
        !r?.decision &&
        !r?.intent &&
        !i.record?.decision &&
        i.phase === 'Other' &&
        !i.archived
      )
        return false;
      if (view === 'Renewals' && i.kind !== 'Renewal' && i.kind !== 'Website')
        return false;
      return (
        !q ||
        [
          i.name,
          i.context,
          i.source,
          i.status,
          i.reason,
          i.record?.decision?.action,
          i.record?.decision?.renewalIntent,
          r?.decision?.reason,
          r?.intent,
        ]
          .join(' ')
          .toLowerCase()
          .includes(q)
      );
    });
    if (view === 'Renewals')
      result.sort((a, b) =>
        (a.date || a.expiry || 'z').localeCompare(b.date || b.expiry || 'z'),
      );
    if (view !== 'Renewals' && this.focus.order().length)
      result.sort((a, b) => this.focus.sortIndex(a) - this.focus.sortIndex(b));
    return result;
  });
  protected matches(i: Item, filter: Filter) {
    const r = this.reviews().get(i.id);
    switch (filter) {
      case 'All':
        return true;
      case 'Drafts':
        return !!r;
      case 'Archived':
        return i.archived;
      case 'Unlinked':
        return i.unlinked;
      case 'SEO drafts':
        return r?.decision?.action === 'Keep for SEO';
      default:
        return i.phase === filter;
    }
  }
  protected readonly totals = computed(() =>
    this.filters.map((f) => ({
      label: f,
      count: this.scoped().filter((i) => this.matches(i, f)).length,
    })),
  );
  protected readonly results = computed(() =>
    this.scoped().filter((i) => this.matches(i, this.phase())),
  );
  protected readonly pending = computed(() =>
    this.results()
      .slice(0, this.count())
      .filter((i) => !this.reviews().has(i.id)),
  );
  protected assign(role: 'Owned' | 'Managed') {
    const rows = this.pending();
    if (!rows.length) return;
    this.confirmation.set({
      question:
        'Mark ' +
        rows.length +
        ' displayed, unconfirmed candidates as ' +
        role.toLowerCase() +
        ' for this session?',
      label: 'Mark as ' + role.toLowerCase(),
      run: () => {
        const updated = new Map(this.reviews());
        for (const row of rows) updated.set(row.id, { role });
        this.reviews.set(updated);
      },
    });
  }
  protected switchView(view: View) {
    this.count.set(50);
    this.view.set(view);
    this.search.set('');
    this.kind.set('All');
    this.role.set('All');
    this.phase.set('All');
    this.resetSelection();
  }
  protected resetSelection() {
    this.confirmation.set(null);
    this.confirmedCheckout.set(false);
    this.chosen.set('');
    this.destination.set('');
    this.selected.set(null);
    this.report.set(false);
    this.reason.set('');
    this.action.set('');
    this.intent.set('');
    this.responsibility.set('Unconfirmed');
  }
  protected select(i: Item) {
    const r = this.reviews().get(i.id);
    this.report.set(false);
    this.selected.set(i);
    this.responsibility.set(r?.role ?? 'Unconfirmed');
    this.action.set(r?.decision?.action ?? '');
    this.reason.set(r?.decision?.reason ?? '');
    this.intent.set(r?.intent ?? '');
  }
  protected save(i: Item) {
    if (this.selected() !== i) return;
    const edit = this.edit();
    if (edit?.decision && !edit.decision.reason) return;
    const next = new Map(this.reviews());
    if (edit) next.set(i.id, edit);
    else next.delete(i.id);
    this.reviews.set(next);
    this.resetSelection();
  }
  protected clear() {
    this.resetCloud();
    this.clearInventory();
    // Nothing is left to ask about, for example after a sign-out.
    this.leaveDialog()?.answer(true);
  }
  private clearInventory() {
    this.active?.abort();
    this.active = undefined;
    this.busy.set(false);
    this.disconnect();
    this.focus.load();
    this.items.set([]);
    this.reviews.set(new Map());
    this.notice.set('');
    this.switchView(this.view());
  }
  protected choose() {
    this.withDiscard(() => void this.openFolder());
  }
  protected clearSession() {
    this.withDiscard(() => this.clear());
  }
  private async openFolder() {
    const open = picker();
    if (!open || this.busy()) return;
    this.clear();
    this.local.set(true);
    const controller = new AbortController();
    this.active = controller;
    this.busy.set(true);
    try {
      const root = await open({ mode: 'read' });
      controller.signal.throwIfAborted();
      const inventory = await scan(root, controller.signal);
      if (controller.signal.aborted) return;
      this.snapshotDate.set(new Date().toISOString().slice(0, 10));
      this.items.set(inventory.items());
      this.focus.load(inventory);
      this.notice.set(
        [
          root.name + ' · ' + this.items().length + ' local candidates',
          this.items().length
            ? 'Local scan · Up to two levels deep. Nested modules and remote-only items may be missing.'
            : 'No recognized metadata here. Choose a checkout or its parent workspace.',
          inventory.partial ? 'Scan limit reached. Try a smaller folder.' : '',
          inventory.skipped
            ? inventory.skipped +
              ' sources skipped. Check access, file sizes and formats.'
            : '',
        ]
          .filter(Boolean)
          .join(' · '),
      );
      this.switchView(this.view());
    } catch (error) {
      if (
        !controller.signal.aborted &&
        !(error instanceof DOMException && error.name === 'AbortError')
      )
        this.notice.set(
          'Cannot read this folder. Choose a local project or workspace.',
        );
    } finally {
      if (!controller.signal.aborted) this.busy.set(false);
    }
  }
  protected disconnect() {
    this.fromDate.set('');
    this.renewalRead?.abort();
    clearTimeout(this.expiry);
    this.loading.set(false);
    this.services.set([]);
    this.renewalNotice.set('');
    this.reviews.update(
      (m) => new Map([...m].filter(([id]) => !id.startsWith('Renewal|'))),
    );
    if (this.selected()?.kind === 'Renewal') this.resetSelection();
    if (this.view() === 'Renewals') this.search.set('');
  }
  protected async load() {
    if (!this.signedIn() || this.loading() || this.space()?.personal === false)
      return;
    const fromDate = this.fromDate();
    this.disconnect();
    const c = new AbortController();
    this.renewalRead = c;
    this.loading.set(true);
    try {
      const result = await this.renewals.read(c.signal, fromDate);
      if (c.signal.aborted) return;
      this.snapshotDate.set(new Date().toISOString().slice(0, 10));
      this.services.set(result.items);
      this.renewalNotice.set(
        result.items.length +
          ' personal records' +
          (fromDate ? ' from ' + fromDate : '') +
          '. ' +
          (result.partial
            ? 'Partial results. Check RenewOn for the full list. '
            : '') +
          (result.skipped
            ? result.skipped + ' invalid entries omitted. '
            : '') +
          'Clears in five minutes.',
      );
      this.expiry = setTimeout(() => {
        this.disconnect();
        this.renewalNotice.set(
          'Personal snapshot cleared. Load again for current dates.',
        );
      }, 300000);
    } catch {
      if (!c.signal.aborted)
        this.renewalNotice.set(
          'Personal renewals unavailable. Check your account or open RenewOn.',
        );
    } finally {
      if (!c.signal.aborted) this.loading.set(false);
    }
  }
}
