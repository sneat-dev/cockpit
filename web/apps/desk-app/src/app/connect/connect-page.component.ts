import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  inject,
  signal,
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
import { DeskHeaderComponent } from '../shared/desk-header.component';
import {
  DeskConnectApiService,
  classifyDeskApiError,
} from './desk-connect-api.service';
import {
  DecideGrantRequest,
  DecideGrantResult,
  DecideShare,
  GrantApprovalView,
  ShareLevel,
  allowedShareLevels,
  clampShareLevel,
  detailLevelFallbackDescription,
  formatCountdown,
  formatRetryAfter,
  shareLevelLabel,
} from './desk-connect.models';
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

@Component({
  selector: 'desk-connect-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    RouterLink,
    DeskHeaderComponent,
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
  private readonly api = inject(DeskConnectApiService);
  private readonly destroyRef = inject(DestroyRef);

  protected readonly unknownCodeMessage = UNKNOWN_OR_EXPIRED_CODE_MESSAGE;

  protected readonly status = signal<ConnectPageStatus>('enter_code');
  protected readonly activeCode = signal<string>('');
  protected readonly codeInput = signal<string>('');
  protected readonly codeTouched = signal<boolean>(false);

  protected readonly grant = signal<GrantApprovalView | null>(null);
  protected readonly decideResult = signal<DecideGrantResult | null>(null);
  protected readonly submitting = signal<'approve' | 'deny' | null>(null);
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
    const g = this.grant();
    if (!g) return 0;
    const expiresMs = Date.parse(g.expires_at);
    if (Number.isNaN(expiresMs)) return 0;
    return Math.max(0, expiresMs - this.nowMs());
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
          this.activeCode.set(rawCode);
          this.grant.set(null);
          this.status.set('unknown_code');
          return;
        }
        this.codeInput.set(normalized);
        void this.loadGrant(normalized);
      });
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
      this.stopCountdown();
      this.decideResult.set(result);
      this.pendingRetry = null;
      this.status.set(result.status === 'approved' ? 'approved' : 'denied');
    } catch (err) {
      this.handleApiError(err);
    } finally {
      this.submitting.set(null);
    }
  }

  protected retryLastAction(): void {
    const action = this.pendingRetry;
    if (!action) {
      const code = this.activeCode();
      if (code) {
        void this.loadGrant(code);
      } else {
        this.resetToCodeEntry();
      }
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
    this.decideResult.set(null);
    this.submitting.set(null);
    this.retryAfterSeconds.set(null);
    this.pendingRetry = { kind: 'load', code: userCode };
    this.status.set('loading');

    try {
      const view = await firstValueFrom(this.api.getGrant(userCode));
      if (seq !== this.lookupSeq) return;
      this.nowMs.set(Date.now());
      this.grant.set(view);
      this.spaceSelections.set(this.buildInitialSelections(view));
      this.pendingRetry = null;
      this.status.set('ready');
      this.startCountdown();
    } catch (err) {
      if (seq !== this.lookupSeq) return;
      this.handleApiError(err);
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

  private handleApiError(err: unknown): void {
    const classified = classifyDeskApiError(err);
    switch (classified.kind) {
      case 'unknown_code':
        this.stopCountdown();
        this.status.set('unknown_code');
        break;
      case 'rate_limited':
        this.retryAfterSeconds.set(classified.retryAfterSeconds);
        this.status.set('rate_limited');
        break;
      case 'unauthorized': {
        const code = this.activeCode();
        const returnUrl = code ? `/connect?code=${code}` : '/connect';
        void this.router.navigate(['/login'], {
          queryParams: { returnUrl },
          replaceUrl: true,
        });
        break;
      }
      case 'network':
        this.status.set('network_error');
        break;
    }
  }

  private resetToCodeEntry(): void {
    this.stopCountdown();
    this.lookupSeq++;
    this.activeCode.set('');
    this.codeInput.set('');
    this.codeTouched.set(false);
    this.grant.set(null);
    this.decideResult.set(null);
    this.submitting.set(null);
    this.retryAfterSeconds.set(null);
    this.pendingRetry = null;
    this.status.set('enter_code');
  }

  private startCountdown(): void {
    this.stopCountdown();
    this.nowMs.set(Date.now());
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
