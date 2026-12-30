import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCheckbox } from '@ionic/angular/ion-checkbox';
import { IonContent } from '@ionic/angular/ion-content';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { firstValueFrom } from 'rxjs';
import {
  CockpitAuthService,
  clearFreshSignIn,
  consumeFreshSignIn,
  savePendingReturnUrl,
} from '../auth/cockpit-auth.service';
import {
  AccountProblem,
  CockpitConnectApiService,
  classifyCockpitApiError,
} from './cockpit-connect-api.service';
import {
  DecideGrantRequest,
  DecideGrantResult,
  DecideShare,
  GrantApprovalView,
  ShareLevel,
  allowedShareLevels,
  clampShareLevel,
  computeLocalGrantDeadlineMs,
  detailLevelFallbackDescription,
  formatCountdown,
  formatRetryAfter,
  shareLevelLabel,
} from './cockpit-connect.models';
import {
  formatUserCodeInput,
  normalizeUserCode,
  validateUserCode,
} from './user-code';

export type ConnectPageStatus =
  | 'enter_code'
  | 'loading'
  | 'ready'
  | 'approved'
  | 'denied'
  | 'unknown_code'
  | 'rate_limited'
  | 'rejected'
  | 'account_problem'
  | 'auth_error'
  | 'network_error';

interface SpaceSelectionState {
  readonly selected: boolean;
  readonly level: ShareLevel;
}

type PendingRetryAction =
  | { readonly kind: 'load'; readonly code: string }
  | { readonly kind: 'decide'; readonly approve: boolean };

export const UNKNOWN_OR_EXPIRED_CODE_MESSAGE =
  'This code is invalid, expired, or has already been used.';

export const REJECTED_REQUEST_MESSAGE =
  'Cockpit refused this request; your space membership or the code may have changed.';

export const AUTH_VERIFICATION_ERROR_MESSAGE =
  'Sneat Cockpit could not verify your sign-in.';

export const CONNECT_COMMAND = 'wb cockpit connect';

export const ACCOUNT_PROBLEM_TEXT: Record<
  AccountProblem,
  { readonly heading: string; readonly message: string }
> = {
  account_unavailable: {
    heading: 'Your Sneat account is not ready',
    message:
      'Cockpit found no active Sneat account record for this sign-in. Open Sneat, sign in with the same account to set it up, then try again here.',
  },
  personal_space_required: {
    heading: 'You need a personal space',
    message:
      'A machine belongs to your personal space, and Cockpit cannot create that space for your account. Create your personal space in Sneat, then try again here.',
  },
  personal_space_unavailable: {
    heading: 'Your personal space is unavailable',
    message:
      'Cockpit cannot use your personal space. It may be archived, deleted, or shared with someone else. Check it in Sneat, then try again here.',
  },
};

@Component({
  selector: 'cockpit-connect-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    RouterLink,
    IonContent,
    IonCard,
    IonCardContent,
    IonItemDivider,
    IonList,
    IonItem,
    IonLabel,
    IonInput,
    IonCheckbox,
    IonSelect,
    IonSelectOption,
    IonButton,
    IonBadge,
    IonIcon,
    IonNote,
    IonSpinner,
    IonText,
  ],
  templateUrl: './connect-page.component.html',
  styleUrl: './connect-page.component.scss',
})
export class ConnectPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly api = inject(CockpitConnectApiService);
  private readonly auth = inject(CockpitAuthService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly resultHeading =
    viewChild<ElementRef<HTMLHeadingElement>>('resultHeading');

  protected readonly connectCommand = CONNECT_COMMAND;
  protected readonly copyMessage = signal('');
  protected readonly accountProblem = signal<AccountProblem | null>(null);
  protected readonly accountProblemText = computed(() => {
    const problem = this.accountProblem();
    return problem && ACCOUNT_PROBLEM_TEXT[problem];
  });

  protected readonly unknownCodeMessage = UNKNOWN_OR_EXPIRED_CODE_MESSAGE;
  protected readonly rejectedRequestMessage = REJECTED_REQUEST_MESSAGE;
  protected readonly authErrorMessage = AUTH_VERIFICATION_ERROR_MESSAGE;

  protected readonly status = signal<ConnectPageStatus>('enter_code');
  protected readonly activeCode = signal<string>('');
  protected readonly codeInput = signal<string>('');
  protected readonly codeTouched = signal<boolean>(false);

  protected readonly grant = signal<GrantApprovalView | null>(null);
  protected readonly grantDeadlineMs = signal<number | null>(null);
  protected readonly decideResult = signal<DecideGrantResult | null>(null);
  protected readonly submitting = signal<'approve' | 'deny' | null>(null);
  protected readonly reauthenticating = signal<boolean>(false);
  protected readonly retryAfterSeconds = signal<number | null>(null);
  protected readonly nowMs = signal<number>(Date.now());
  protected readonly spaceSelections = signal<
    Record<string, SpaceSelectionState>
  >({});

  private pendingRetry: PendingRetryAction | null = null;
  private countdownTimer: ReturnType<typeof setInterval> | null = null;
  private lookupSeq = 0;

  protected readonly codeValidation = computed(() =>
    validateUserCode(this.codeInput()),
  );

  protected readonly showCodeError = computed(
    () => this.codeTouched() && !this.codeValidation().valid,
  );

  protected readonly codeErrorMessage = computed(() => {
    const v = this.codeValidation();
    return v.valid ? '' : v.message;
  });

  protected readonly detailDescription = computed(() => {
    const g = this.grant();
    if (!g) return '';
    return g.detail_description || detailLevelFallbackDescription(g.detail);
  });

  protected readonly shareLevelOptions = computed<readonly ShareLevel[]>(() => {
    const g = this.grant();
    return g ? allowedShareLevels(g.detail) : [];
  });

  protected readonly msRemaining = computed(() => {
    const deadlineMs = this.grantDeadlineMs();
    if (deadlineMs === null) return 0;
    return Math.max(0, deadlineMs - this.nowMs());
  });

  protected readonly isGrantExpired = computed(() => {
    const g = this.grant();
    if (!g) return false;
    return this.msRemaining() <= 0;
  });

  protected readonly countdownText = computed(() =>
    formatCountdown(this.msRemaining()),
  );

  protected readonly retryAfterText = computed(() =>
    formatRetryAfter(this.retryAfterSeconds()),
  );

  protected readonly shareLevelLabel = shareLevelLabel;

  constructor() {
    this.destroyRef.onDestroy(() => this.stopCountdown());

    this.route.queryParamMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((params) => {
        const rawCode = params.get('code') ?? params.get('user_code');
        if (!rawCode) {
          this.resetToCodeEntry();
          return;
        }
        const normalized = normalizeUserCode(rawCode);
        if (!normalized) {
          // Unknown, expired, used, or malformed URL code: show the single
          // uniform message so the page cannot be used to probe codes.
          this.stopCountdown();
          this.lookupSeq++;
          this.activeCode.set(rawCode);
          this.grant.set(null);
          this.grantDeadlineMs.set(null);
          this.status.set('unknown_code');
          return;
        }
        this.codeInput.set(normalized);
        void this.loadGrant(normalized);
      });
  }

  protected async copyCommand(): Promise<void> {
    try {
      await navigator.clipboard.writeText(CONNECT_COMMAND);
      this.copyMessage.set('Command copied.');
    } catch {
      this.copyMessage.set(
        'Your browser did not allow copying. Select the command and copy it.',
      );
    }
  }

  protected onCodeInput(event: Event): void {
    const target = event.target as { value?: string | number | null } | null;
    const raw = String(target?.value ?? '');
    const formatted = formatUserCodeInput(raw);
    this.codeInput.set(formatted);
    if (target && 'value' in target && target.value !== formatted) {
      target.value = formatted;
    }
  }

  protected onCodeBlur(): void {
    this.codeTouched.set(true);
  }

  protected onCodeSubmit(event: Event): void {
    event.preventDefault();
    this.codeTouched.set(true);
    const validation = validateUserCode(this.codeInput());
    if (!validation.valid) {
      return;
    }
    this.codeInput.set(validation.normalized);
    void this.router.navigate(['/connect'], {
      queryParams: { code: validation.normalized },
    });
  }

  protected isSpaceSelected(spaceId: string): boolean {
    return this.spaceSelections()[spaceId]?.selected ?? false;
  }

  protected spaceLevel(spaceId: string): ShareLevel {
    return this.spaceSelections()[spaceId]?.level ?? 'repositories';
  }

  protected onSpaceToggle(spaceId: string, checked: boolean): void {
    this.spaceSelections.update((current) => {
      const existing = current[spaceId];
      return {
        ...current,
        [spaceId]: {
          selected: checked,
          level: existing?.level ?? 'repositories',
        },
      };
    });
  }

  protected onSpaceLevelChange(spaceId: string, rawLevel: unknown): void {
    const g = this.grant();
    if (!g) return;
    const clamped = clampShareLevel(String(rawLevel), g.detail);
    this.spaceSelections.update((current) => {
      const existing = current[spaceId];
      return {
        ...current,
        [spaceId]: {
          selected: existing?.selected ?? true,
          level: clamped,
        },
      };
    });
  }

  protected isCappedByMachine(requested: ShareLevel): boolean {
    const g = this.grant();
    if (!g) return false;
    return clampShareLevel(requested, g.detail) !== requested;
  }

  protected async decide(approve: boolean): Promise<void> {
    if (this.submitting() !== null) {
      return;
    }
    const g = this.grant();
    const code = this.activeCode();
    if (!g || !code) {
      return;
    }
    if (this.isGrantExpired()) {
      this.stopCountdown();
      this.status.set('unknown_code');
      return;
    }

    const seq = this.lookupSeq;
    this.submitting.set(approve ? 'approve' : 'deny');
    this.pendingRetry = { kind: 'decide', approve };

    const shares: DecideShare[] = approve
      ? g.eligible_spaces
          .filter((sp) => this.isSpaceSelected(sp.space_id))
          .map((sp) => ({
            space_id: sp.space_id,
            level: clampShareLevel(this.spaceLevel(sp.space_id), g.detail),
          }))
      : [];

    const request: DecideGrantRequest = approve
      ? { user_code: code, approve: true, shares }
      : { user_code: code, approve: false };

    try {
      const result = await firstValueFrom(this.api.decideGrant(request));
      if (seq !== this.lookupSeq) return;
      clearFreshSignIn();
      this.stopCountdown();
      this.decideResult.set(result);
      this.pendingRetry = null;
      this.status.set(result.status === 'approved' ? 'approved' : 'denied');
      this.focusResultHeading();
    } catch (err) {
      if (seq !== this.lookupSeq) return;
      this.handleApiError(err, seq);
    } finally {
      if (seq === this.lookupSeq) {
        this.submitting.set(null);
      }
    }
  }

  protected retryLastAction(): void {
    const action = this.pendingRetry;
    if (!action) {
      this.reloadGrant();
      return;
    }
    if (action.kind === 'load') {
      void this.loadGrant(action.code);
      return;
    }
    if (this.grant()) {
      void this.decide(action.approve);
    } else if (this.activeCode()) {
      void this.loadGrant(this.activeCode());
    }
  }

  protected reloadGrant(): void {
    const code = this.activeCode();
    if (code) {
      void this.loadGrant(code);
    } else {
      this.resetToCodeEntry();
    }
  }

  protected signInAgain(): void {
    const seq = this.lookupSeq;
    clearFreshSignIn();
    void this.signOutAndRedirectToLogin(seq);
  }

  protected backToApproval(): void {
    if (this.grant() && !this.isGrantExpired()) {
      this.status.set('ready');
      this.startCountdown();
    } else {
      this.enterAnotherCode();
    }
  }

  protected enterAnotherCode(): void {
    this.resetToCodeEntry();
    void this.router.navigate(['/connect'], { replaceUrl: true });
  }

  private async loadGrant(userCode: string): Promise<void> {
    const seq = ++this.lookupSeq;
    this.stopCountdown();
    this.activeCode.set(userCode);
    this.grant.set(null);
    this.grantDeadlineMs.set(null);
    this.decideResult.set(null);
    this.submitting.set(null);
    this.retryAfterSeconds.set(null);
    this.pendingRetry = { kind: 'load', code: userCode };
    this.status.set('loading');

    try {
      const lookup = await firstValueFrom(this.api.getGrant(userCode));
      if (seq !== this.lookupSeq) return;
      clearFreshSignIn();
      const deadlineMs = computeLocalGrantDeadlineMs(
        lookup.grant.started_at,
        lookup.grant.expires_at,
        lookup.receivedAtMs,
        lookup.serverDateMs,
      );
      this.nowMs.set(lookup.receivedAtMs);
      this.grantDeadlineMs.set(deadlineMs);
      this.grant.set(lookup.grant);
      this.spaceSelections.set(this.buildInitialSelections(lookup.grant));
      this.pendingRetry = null;
      this.status.set('ready');
      this.startCountdown(lookup.receivedAtMs);
    } catch (err) {
      if (seq !== this.lookupSeq) return;
      this.handleApiError(err, seq);
    }
  }

  private buildInitialSelections(
    view: GrantApprovalView,
  ): Record<string, SpaceSelectionState> {
    const map: Record<string, SpaceSelectionState> = {};
    for (const sp of view.eligible_spaces) {
      map[sp.space_id] = {
        selected: sp.selected,
        level: clampShareLevel(sp.preselected_level, view.detail),
      };
    }
    return map;
  }

  private handleApiError(err: unknown, seq: number): void {
    const classified = classifyCockpitApiError(err);
    switch (classified.kind) {
      case 'unknown_code':
        clearFreshSignIn();
        this.stopCountdown();
        this.status.set('unknown_code');
        break;
      case 'rate_limited':
        clearFreshSignIn();
        this.retryAfterSeconds.set(classified.retryAfterSeconds);
        this.status.set('rate_limited');
        break;
      case 'rejected':
        clearFreshSignIn();
        this.stopCountdown();
        this.status.set('rejected');
        break;
      case 'account':
        clearFreshSignIn();
        this.accountProblem.set(classified.problem);
        this.status.set('account_problem');
        this.focusResultHeading();
        break;
      case 'unauthorized':
        void this.handleUnauthorized(seq);
        break;
      case 'network':
        this.status.set('network_error');
        break;
    }
  }

  // The new card replaces the one with the focused button. The focus on its
  // heading announces the result and keeps the keyboard position. A new ion-card
  // shows its content some frames after Angular creates it, and a heading that
  // is not shown yet cannot take the focus.
  private focusResultHeading(): void {
    const attempt = (framesLeft: number): void => {
      const heading = this.resultHeading()?.nativeElement;
      if (!heading) return;
      heading.focus();
      if (document.activeElement !== heading && framesLeft > 0) {
        requestAnimationFrame(() => attempt(framesLeft - 1));
      }
    };
    afterNextRender(() => attempt(30), { injector: this.injector });
  }

  private async handleUnauthorized(seq: number): Promise<void> {
    this.stopCountdown();
    if (consumeFreshSignIn()) {
      if (seq !== this.lookupSeq) return;
      this.status.set('auth_error');
      return;
    }
    await this.signOutAndRedirectToLogin(seq);
  }

  private async signOutAndRedirectToLogin(seq: number): Promise<void> {
    if (this.reauthenticating()) return;
    this.reauthenticating.set(true);
    const code = this.activeCode();
    const returnUrl = code ? `/connect?code=${code}` : '/connect';
    savePendingReturnUrl(returnUrl);
    try {
      await this.auth.signOut();
    } catch {
      this.reauthenticating.set(false);
      if (seq === this.lookupSeq) {
        this.status.set('auth_error');
      }
      return;
    }
    this.reauthenticating.set(false);
    if (seq !== this.lookupSeq) return;
    await this.router.navigate(['/login'], {
      queryParams: { returnUrl },
      replaceUrl: true,
    });
  }

  private resetToCodeEntry(): void {
    this.stopCountdown();
    this.lookupSeq++;
    this.activeCode.set('');
    this.codeInput.set('');
    this.codeTouched.set(false);
    this.grant.set(null);
    this.grantDeadlineMs.set(null);
    this.decideResult.set(null);
    this.submitting.set(null);
    this.retryAfterSeconds.set(null);
    this.pendingRetry = null;
    this.copyMessage.set('');
    this.status.set('enter_code');
  }

  private startCountdown(initialNowMs?: number): void {
    this.stopCountdown();
    this.nowMs.set(initialNowMs ?? Date.now());
    if (this.isGrantExpired()) {
      return;
    }
    this.countdownTimer = setInterval(() => {
      this.nowMs.set(Date.now());
      if (this.isGrantExpired()) {
        this.stopCountdown();
      }
    }, 1000);
  }

  private stopCountdown(): void {
    if (this.countdownTimer !== null) {
      clearInterval(this.countdownTimer);
      this.countdownTimer = null;
    }
  }
}
