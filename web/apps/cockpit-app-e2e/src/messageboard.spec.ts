import { expect, test, type Page } from '@playwright/test';

for (const width of [1440, 360]) {
  test(`MessageBoard decisions reconcile on a ${width}px viewport`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 860 });
    const submissions = await decisionFixture(page);
    await page.goto('/messageboard?view=blockers');
    await page.getByLabel('Shared board').selectOption('example');
    await expect(page.getByText('1 open · 1 blocking')).toBeVisible();
    await page.getByRole('link', { name: /Keep the alias/ }).click();
    const thread = page.getByRole('region', { name: 'Question thread' });
    await expect(
      thread.getByRole('radio', { name: 'Remove' }),
    ).not.toBeChecked();
    await thread.getByRole('button', { name: 'Dismiss notification' }).click();
    await expect(
      thread.getByRole('button', { name: 'Dismiss notification' }),
    ).toHaveCount(0);
    await expect(page.getByText('1 open · 1 blocking')).toBeVisible();
    await thread.getByRole('radio', { name: 'Keep' }).check();
    await thread.getByRole('button', { name: 'Submit decision' }).click();
    await expect(
      page.getByText('The result is uncertain.', { exact: false }),
    ).toBeVisible();
    await expect(
      thread.getByRole('button', { name: 'Retry original submission' }),
    ).toHaveCount(0);
    await thread.getByRole('button', { name: 'Check the board' }).click();
    await thread
      .getByRole('button', { name: 'Retry original submission' })
      .click();
    await expect(
      page.getByText('The result is uncertain.', { exact: false }),
    ).toBeVisible();
    await thread.getByRole('button', { name: 'Check the board' }).click();
    await thread
      .getByRole('button', { name: 'Retry original submission' })
      .click();
    await expect(page.getByText('0 open · 0 blocking')).toBeVisible();
    await expect(thread.getByRole('heading', { name: 'Answer' })).toBeVisible();
    expect(submissions).toHaveLength(3);
    expect(submissions.map(({ body }) => body)).toEqual([
      'Keep',
      'Keep',
      'Keep',
    ]);
    expect(new Set(submissions.map(({ key }) => key)).size).toBe(1);
    await page
      .getByRole('link', { name: 'Questions from this session' })
      .click();
    await expect(
      page.getByRole('heading', { name: 'Session questions and decisions' }),
    ).toBeVisible();
    await expect(
      page.getByRole('link', { name: /Keep the alias/ }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  });
}

async function decisionFixture(page: Page) {
  const submissions: { key: string; body: string }[] = [];
  let resolved = false;
  let unread = true;
  const at = '2026-12-29T10:00:00Z';
  const pending = {
    id: 'question-7',
    author: 'builder',
    assignee: 'reviewer',
    body: 'Keep the alias?',
    choices: ['Keep', 'Remove'],
    recommended: 'Remove',
    session: 'build-session',
    blocking: true,
    at,
    state: 'pending',
    canAnswer: true,
    canReply: true,
    canCancel: false,
  };
  const question = () =>
    resolved
      ? {
          ...pending,
          state: 'answered',
          answer: 'Keep',
          canAnswer: false,
          canReply: false,
          decidedBy: 'reviewer',
          decidedAt: at,
        }
      : pending;
  await page.route('**/v0/**', async (route) => {
    const path = new URL(route.request().url()).pathname;
    switch (path) {
      case '/v0/cockpit/spaces':
        return route.fulfill({
          json: { spaces: [{ id: 'example', title: 'Pilot space' }] },
        });
      case '/v0/cockpit/messageboard/example/pending':
        return route.fulfill({
          json: {
            questions: resolved ? [] : [question()],
            counts: { open: resolved ? 0 : 1, blocking: resolved ? 0 : 1 },
          },
        });
      case '/v0/cockpit/messageboard/example/history':
        return route.fulfill({ json: { questions: [question()] } });
      case '/v0/cockpit/messageboard/example/threads/question-7':
        return route.fulfill({
          json: {
            question: question(),
            entries: [
              {
                id: 'question-7',
                thread: 'question-7',
                kind: 'question',
                author: 'builder',
                at,
                body: pending.body,
                unread,
              },
            ],
          },
        });
      case '/v0/cockpit/messageboard/example/threads/question-7/read':
        unread = false;
        return route.fulfill({
          json: { question: question(), receipt: { id: 'question-7' } },
        });
      case '/v0/cockpit/messageboard/example/threads/question-7/answer': {
        const submitted = route.request().postDataJSON() as {
          key: string;
          body: string;
        };
        submissions.push(submitted);
        if (submissions.length === 1) return route.abort('connectionreset');
        if (submissions.length === 2)
          return route.fulfill({
            status: 429,
            json: { error: 'rate_limited' },
          });
        resolved = true;
        return route.fulfill({
          json: { question: question(), receipt: { id: 'decision' } },
        });
      }
      default:
        return route.fulfill({ json: {} });
    }
  });
  return submissions;
}

test('MessageBoard clears the list and thread after an access failure on Load more', async ({
  page,
}) => {
  await decisionFixture(page);
  await page.route('**/v0/cockpit/messageboard/example/pending', (route) =>
    route.fulfill({
      json: {
        nextPage: 'next',
        counts: { open: 1, blocking: 1 },
        questions: [
          {
            id: 'question-7',
            body: 'Private question',
            blocking: true,
            state: 'pending',
            at: '2026-12-29T10:00:00Z',
          },
        ],
      },
    }),
  );
  await page.route(
    '**/v0/cockpit/messageboard/example/pending?page=next',
    (route) => route.fulfill({ status: 403, json: { error: 'denied' } }),
  );
  await page.goto('/messageboard?board=example&thread=question-7');
  await expect(page.getByText('Private question')).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Submit decision' }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Load more', exact: true }).click();
  await expect(page.getByText('Access denied.')).toBeVisible();
  await expect(page.getByText('Private question')).toHaveCount(0);
  await expect(page.getByText('Keep the alias?')).toHaveCount(0);
  await expect(
    page.getByRole('button', { name: 'Submit decision' }),
  ).toHaveCount(0);
});

test('MessageBoard clears a private thread when reconciliation is denied', async ({
  page,
}) => {
  await decisionFixture(page);
  await page.goto('/messageboard?board=example&thread=question-7');
  const thread = page.getByRole('region', { name: 'Question thread' });
  await thread.getByRole('radio', { name: 'Keep' }).check();
  await thread.getByRole('button', { name: 'Submit decision' }).click();
  await expect(
    page.getByText('The result is uncertain.', { exact: false }),
  ).toBeVisible();
  await page.route(
    '**/v0/cockpit/messageboard/example/threads/question-7',
    (route) => route.fulfill({ status: 403, json: { error: 'denied' } }),
  );
  await thread.getByRole('button', { name: 'Check the board' }).click();
  await expect(page.getByText('Access denied.')).toBeVisible();
  await expect(thread).toHaveCount(0);
  await expect(page.getByText('Keep the alias?')).toHaveCount(0);
});

test('MessageBoard redacts both panels on ordinary list denial', async ({
  page,
}) => {
  await decisionFixture(page);
  await page.goto('/messageboard?board=example&thread=question-7');
  const thread = page.getByRole('region', { name: 'Question thread' });
  await expect(
    thread.getByRole('button', { name: 'Submit decision' }),
  ).toBeVisible();
  await page.route('**/v0/cockpit/messageboard/example/pending', (route) =>
    route.fulfill({ status: 403, json: { error: 'denied' } }),
  );
  let release = () => {
    /* Wait for the delayed thread request. */
  };
  const delayed = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(
    '**/v0/cockpit/messageboard/example/threads/question-7',
    async (route) => {
      await delayed;
      await route.fulfill({
        json: {
          question: {
            id: 'question-7',
            body: 'Delayed private text',
            canAnswer: true,
          },
        },
      });
    },
  );
  await page.getByRole('button', { name: 'Refresh' }).click();
  await expect(page.getByText('Access denied.')).toBeVisible();
  await expect(thread).toHaveCount(0);
  await expect(page.getByText('Keep the alias?', { exact: true })).toHaveCount(
    0,
  );
  release();
  await expect(page.getByText('Access denied.')).toBeVisible();
  await expect(page.getByText('Delayed private text')).toHaveCount(0);
});

test('MessageBoard retains its uncertain key when a retry is denied', async ({
  page,
}) => {
  const submitted = await decisionFixture(page);
  await page.goto('/messageboard?board=example&thread=question-7');
  const thread = page.getByRole('region', { name: 'Question thread' });
  await thread.getByRole('radio', { name: 'Keep' }).check();
  await thread.getByRole('button', { name: 'Submit decision' }).click();
  await expect(
    page.getByText('The result is uncertain.', { exact: false }),
  ).toBeVisible();
  const retried: string[] = [];
  await page.route(
    '**/v0/cockpit/messageboard/example/threads/question-7/answer',
    (route) => {
      retried.push((route.request().postDataJSON() as { key: string }).key);
      return route.fulfill({ status: 403, json: { error: 'denied' } });
    },
  );
  await thread.getByRole('button', { name: 'Check the board' }).click();
  await thread
    .getByRole('button', { name: 'Retry original submission' })
    .click();
  await expect(page.getByText('Access denied.')).toBeVisible();
  await expect(thread).toHaveCount(0);
  const saved = await page.evaluate(() =>
    Object.keys(sessionStorage)
      .filter((key) => key.startsWith('cockpit.messageboard.request.'))
      .map(
        (key) =>
          (JSON.parse(sessionStorage.getItem(key) ?? '{}') as { key?: string })
            .key,
      ),
  );
  expect(retried).toEqual([submitted[0].key]);
  expect(saved).toEqual(retried);
});

test('MessageBoard ignores a delayed pagination denial after changing threads', async ({
  page,
}) => {
  const first = {
    id: 'one',
    body: 'First question',
    state: 'pending',
    at: '2026-12-29T10:00:00Z',
  };
  const second = { ...first, id: 'two', body: 'Second question' };
  await page.route('**/v0/cockpit/spaces', (route) =>
    route.fulfill({
      json: { spaces: [{ id: 'example', title: 'Pilot space' }] },
    }),
  );
  await page.route('**/v0/cockpit/messageboard/example/pending', (route) =>
    route.fulfill({ json: { questions: [first, second] } }),
  );
  await page.route('**/v0/cockpit/messageboard/example/threads/one', (route) =>
    route.fulfill({ json: { question: first, nextPage: 'next' } }),
  );
  await page.route('**/v0/cockpit/messageboard/example/threads/two', (route) =>
    route.fulfill({ json: { question: second } }),
  );
  let release = () => {
    /* Wait for pagination. */
  };
  const delayed = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(
    '**/v0/cockpit/messageboard/example/threads/one?page=next',
    async (route) => {
      await delayed;
      await route.fulfill({ status: 403, json: { error: 'denied' } });
    },
  );
  await page.goto('/messageboard?board=example&thread=one');
  await page.getByRole('button', { name: 'Load earlier entries' }).click();
  await page.getByRole('link', { name: /Second question/ }).click();
  const thread = page.getByRole('region', { name: 'Question thread' });
  await expect(thread.getByText('Second question')).toBeVisible();
  const denial = page.waitForResponse(
    '**/v0/cockpit/messageboard/example/threads/one?page=next',
  );
  release();
  await denial;
  await expect(thread.getByText('Second question')).toBeVisible();
});

test('MessageBoard allows editing an invalid UTF-8-sized or rejected message', async ({
  page,
}) => {
  await decisionFixture(page);
  const keys: string[] = [];
  const terminal = {
    id: 'question-7',
    body: 'Keep the alias?',
    state: 'answered',
    answer: 'Keep',
    decidedAt: '2026-12-29T10:00:00Z',
  };
  await page.route(
    '**/v0/cockpit/messageboard/example/threads/question-7/reply',
    (route) => {
      keys.push((route.request().postDataJSON() as { key: string }).key);
      return route.fulfill(
        keys.length === 1
          ? { status: 400, json: { error: 'invalid_request' } }
          : { status: 409, json: { error: 'conflict', question: terminal } },
      );
    },
  );
  await page.goto('/messageboard?board=example&thread=question-7');
  const message = page.getByRole('textbox', { name: 'Message' });
  const reply = page.getByRole('button', { name: 'Send clarification' });
  await message.fill('é'.repeat(33000));
  await reply.click();
  await expect(
    page.getByText('Enter a message of at most 64 KiB in UTF-8.'),
  ).toBeVisible();
  expect(keys).toHaveLength(0);
  await message.fill('First clarification');
  await reply.click();
  await expect(
    page.getByText('The board rejected the message. Edit it and submit again.'),
  ).toBeVisible();
  await expect(message).toBeEditable();
  await message.fill('Edited clarification');
  await reply.click();
  await expect(
    page.getByText('The board already recorded a decision.'),
  ).toBeVisible();
  expect(new Set(keys).size).toBe(2);
  const saved = await page.evaluate(() =>
    Object.keys(sessionStorage).filter((key) =>
      key.startsWith('cockpit.messageboard.request.'),
    ),
  );
  expect(saved).toHaveLength(0);
});
