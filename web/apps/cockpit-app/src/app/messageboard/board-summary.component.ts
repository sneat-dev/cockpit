import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { CockpitAuthService } from '../auth/cockpit-auth.service';
import { MessageBoardService, boardError } from './messageboard.service';

@Component({
  selector: 'cockpit-board-summary',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (mode() !== 'history') {
      @if (pending.error(); as error) {
        <p role="alert">{{ errorLabel(error) }}</p>
      } @else if (pending.hasValue()) {
        @if (pending.value().counts; as counts) {
          <p>{{ counts.open }} open · {{ counts.blocking }} blocking</p>
        }
        <ul>
          @for (
            question of pending.value().questions ?? [];
            track question.id
          ) {
            @if (mode() === 'pending' || question.blocking) {
              <li>
                <a
                  routerLink="/messageboard"
                  [queryParams]="{
                    board: selectedSpace(),
                    thread: question.id,
                    view: mode(),
                  }"
                  >{{ question.body }}</a
                >
              </li>
            }
          }
        </ul>
      }
    }
    <a
      routerLink="/messageboard"
      [queryParams]="{ board: selectedSpace(), view: mode() }"
    >
      {{ selectedSpace() ? 'Open MessageBoard' : 'Choose a shared board' }}
    </a>
  `,
  styles: `
    li {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
  `,
})
export class BoardSummaryComponent {
  private readonly board = inject(MessageBoardService);
  private readonly auth = inject(CockpitAuthService);
  readonly mode = input.required<'pending' | 'blockers' | 'history'>();
  protected selectedSpace() {
    const selection = this.board.selected();
    return selection?.uid === this.auth.user()?.uid
      ? selection?.space
      : undefined;
  }
  protected readonly pending = rxResource({
    params: () => {
      const space = this.selectedSpace();
      return this.mode() === 'history' || !space
        ? undefined
        : { space, revision: this.board.revision() };
    },
    stream: ({ params }) => this.board.list(params.space, 'pending'),
  });
  protected readonly errorLabel = boardError;
}
