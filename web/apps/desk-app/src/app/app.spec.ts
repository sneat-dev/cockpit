import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { TopMenuService } from '@sneat/core';
import { App } from './app';
import { appRoutes } from './app.routes';
import { deskAuthGuard } from './auth/desk-auth.guard';

describe('App', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideRouter([]), TopMenuService],
    }),
  );

  it('creates the root component and renders ion-app', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    expect(fixture.componentInstance).toBeTruthy();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('ion-app'),
    ).toBeTruthy();
  });

  it('guards the home, machine connection and GitHub audit routes', () => {
    const root = appRoutes.find((r) => r.path === '');
    const connect = appRoutes.find((r) => r.path === 'connect');
    const login = appRoutes.find((r) => r.path === 'login');

    expect(root?.canActivate).toContain(deskAuthGuard);
    expect(appRoutes.find((r) => r.path === 'github')?.canActivate).toContain(deskAuthGuard);
    expect(connect?.canActivate).toContain(deskAuthGuard);
    expect(login?.canActivate).toBeUndefined();
  });
});
