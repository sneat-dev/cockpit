import {
  Directive,
  ElementRef,
  OnDestroy,
  inject,
  input,
  effect,
  output,
} from '@angular/core';
import { Router, NavigationStart } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

// Keep the selection and unsaved form data in the owning page. A mobile drill-in
// gets one same-URL history entry, containing no repository or session data.
@Directive({
  selector: '[cockpitDetail]',
  host: { tabindex: '-1', '(document:keydown.escape)': 'escape($event)' },
})
export class DetailPaneDirective implements OnDestroy {
  readonly dismiss = output<void>();
  private readonly element =
    inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly router = inject(Router);
  private readonly previous = document.activeElement;
  readonly paneKey = input<unknown>();
  private readonly mobile = matchMedia('(max-width: 899px)');
  private readonly key = crypto.randomUUID();
  private readonly url = location.href;
  private readonly siblings: HTMLElement[] = [];
  private popped = false;
  private readonly pop = () => {
    if (!this.ownsEntry() && !this.element.closest('.ion-page-hidden')) {
      this.popped = true;
      this.dismiss.emit();
    }
  };
  private readonly resize = () => {
    this.restore();
    if (!this.mobile.matches) return;
    // Ionic pages establish their own containing blocks. The top layer keeps
    // this sheet viewport-sized even when its host is scrolled or transformed.
    if (this.element.showPopover) {
      this.element.popover = 'manual';
      this.element.showPopover();
    }
    if (!this.ownsEntry()) {
      history.pushState(
        { ...history.state, cockpitPane: this.key },
        '',
        location.href,
      );
      window.addEventListener('popstate', this.pop);
    }
    for (
      let node: HTMLElement | null = this.element;
      node?.parentElement && node.tagName !== 'ION-APP';
      node = node.parentElement
    ) {
      for (const sibling of Array.from(node.parentElement.children)) {
        if (
          sibling !== node &&
          sibling instanceof HTMLElement &&
          !sibling.inert
        ) {
          sibling.inert = true;
          this.siblings.push(sibling);
        }
      }
    }
  };
  constructor() {
    effect(() => {
      this.paneKey();
      this.element.scrollTop = 0;
    });
    this.router.events.pipe(takeUntilDestroyed()).subscribe((event) => {
      if (
        event instanceof NavigationStart &&
        this.ownsEntry() &&
        event.url !== this.router.url
      ) {
        // The destination takes the sheet's slot. The next Back goes straight
        // to the original list, with no second copy of the list behind it.
        const navigation = this.router.currentNavigation();
        if (navigation?.trigger === 'imperative')
          navigation.extras.replaceUrl = true;
        this.dismiss.emit();
      }
    });
    this.mobile.addEventListener('change', this.resize);
    queueMicrotask(() => {
      if (!this.element.isConnected) return;
      this.resize();
      this.element.focus({ preventScroll: true });
    });
  }
  private restore() {
    if (this.element.hidePopover && this.element.matches(':popover-open'))
      this.element.hidePopover();
    this.element.removeAttribute('popover');
    for (const sibling of this.siblings.splice(0)) sibling.inert = false;
  }
  private ownsEntry() {
    return history.state?.cockpitPane === this.key;
  }
  protected escape(event: Event) {
    if (!event.defaultPrevented && !this.element.closest('.ion-page-hidden'))
      this.dismiss.emit();
  }
  ngOnDestroy() {
    this.restore();
    this.mobile.removeEventListener('change', this.resize);
    window.removeEventListener('popstate', this.pop);
    if (this.router.currentNavigation() || this.url !== location.href) return;
    if (!this.popped && this.ownsEntry()) history.back();
    if (this.previous instanceof HTMLElement && this.previous.isConnected)
      this.previous.focus({ preventScroll: true });
  }
}
