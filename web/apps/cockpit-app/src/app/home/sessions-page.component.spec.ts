import { sessionGroup } from './sessions-page.component';

describe('session triage', () => {
  it.each([
    ['live', 'working', true, 'Active'],
    ['live', 'idle', true, 'Active'],
    ['running', undefined, true, 'Active'],
    ['running', 'blocked', true, 'Questions'],
    ['failed', 'blocked', true, 'Died'],
    ['timeout', undefined, false, 'Died'],
    ['abandoned', undefined, true, 'Died'],
    ['live', 'blocked', false, 'Other'],
    ['live', 'working', false, 'Other'],
    ['live', 'done', true, 'Other'],
    ['parked', 'blocked', true, 'Other'],
    ['completed', undefined, true, 'Other'],
  ] as const)(
    'groups %s / %s (online %s) under %s',
    (state, activity, online, group) => {
      expect(sessionGroup(state, activity, online)).toBe(group);
    },
  );
});
