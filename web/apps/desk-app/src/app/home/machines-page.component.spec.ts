import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { DeskAuthService, DeskAuthStatus } from '../auth/desk-auth.service';
import { MachinesPageComponent } from './machines-page.component';

describe('Machines guest entry', () => {
  it('waits for the session and then links back to Machines after sign-in', async () => {
    const status = signal<DeskAuthStatus>('authenticating');
    TestBed.configureTestingModule({
      imports: [MachinesPageComponent],
      providers: [
        provideRouter([]),
        { provide: DeskAuthService, useValue: { status } },
      ],
    });
    const fixture = TestBed.createComponent(MachinesPageComponent);
    fixture.detectChanges();
    const host: HTMLElement = fixture.nativeElement;
    expect(host.querySelector('[role=status]')?.textContent).toContain(
      'Checking',
    );
    expect(host.querySelector('desk-my-machines')).toBeNull();
    expect(host.querySelector('a')).toBeNull();
    status.set('notAuthenticated');
    await fixture.whenStable();
    const login = host.querySelector('a');
    if (!login) throw new Error('Missing Log in link');
    expect(new URL(login.href).pathname).toBe('/login');
    expect(new URL(login.href).searchParams.get('returnUrl')).toBe('/machines');
    expect(host.querySelector('desk-my-machines')).toBeNull();
  });
});
