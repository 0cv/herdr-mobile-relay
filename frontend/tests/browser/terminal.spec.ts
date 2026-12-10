import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test } from '@playwright/test';
import { chooseMore, moreTrigger, openMore } from '../support/journey-chrome';
import { distanceFromBottom, saveDeviceCredential, setPageVisibility } from '../support/journey-device';
import { boot, commands, connectFedora, fedora, handshake, lastCommand, openAgent, openOmpPane, replyToPaneRead, server, setAutoCommands, socketCount } from '../support/journey-relay';


for (const [width, height] of [[390, 844], [320, 740]]) {
  for (const blocked of [true, false]) {
    test(`measures Compact Terminal at ${width}×${height} with ${blocked ? 'a' : 'no'} blocked pane`, async ({ page, browser }) => {
      await page.setViewportSize({ width, height });
      await page.addInitScript(() => localStorage.setItem('herdr_terminal_font_size', 'compact'));
      await connectFedora(page);
      await server(page, 0, { type: 'agents', agents: [
        { pane_id: 'w1:p1', status: 'working', project: 'Layout', agent: 'codex' },
        ...(blocked ? [{ pane_id: 'w1:p2', status: 'blocked', attention_kind: 'approval', project: 'Waiting', agent: 'claude' }] : []),
      ] });
      await page.getByRole('button', { name: 'Open Layout on Fedora' }).click();
      await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'plain', content: 'Sample output' });
      const log = page.getByRole('log');
      await expect(log).toContainText('Sample output');
      await expect(page.getByRole('combobox', { name: 'Prompt' })).toHaveValue('');
      await expect(page.locator('html')).toHaveAttribute('data-interface-size', 'compact');
      expect(await page.evaluate(() => matchMedia('(pointer: coarse)').matches)).toBe(true);
      await expect(page.locator('.app-header')).toHaveCSS('padding-top', '0px');
      await expect(page.locator('.terminal-bottom')).toHaveCSS('padding-bottom', '0px');
      const { build: build_id } = JSON.parse(readFileSync(resolve(process.env.HERDR_WEB_ROOT || 'dist', 'release.json'), 'utf8'));
      await expect(page.getByRole('banner')).toHaveAttribute('data-app-build', build_id);
      const measureOnly = process.env.HERDR_MEASURE_TERMINAL_ONLY === '1';
      if (!measureOnly) await expect(page.getByRole('button', { name: /^More: Next blocked/ })).toHaveCount(Number(blocked));
      const size = (await log.boundingBox())!.height;
      const baseline = (blocked ? 654.1875 : 707.75) - (844 - height);
      console.log(JSON.stringify({ browser: browser.browserType().name(), version: browser.version(), width, height, blocked, size, gain: size - baseline }));
      if (!measureOnly) expect(size - baseline).toBeGreaterThanOrEqual(blocked ? 48 : 0);
    });
  }
}

test('keeps Cursor filtering text-only across status updates and restores prompts after selecting', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'blocked', attention_kind: 'unknown', project: 'Cursor picker', agent: 'cursor' });
  const footer = 'Type to filter • Enter to select • Tab to edit';
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'plain', content: `Available models\n${footer}`,
  });
  const input = page.getByPlaceholder('Type filter text…');
  const mutations = async () => (await commands(page)).filter((command) =>
    ['send_filter_text', 'send_input', 'send_text', 'send_keys', 'submit_prompt'].includes(String(command.type)));
  await input.fill('grok');
  expect(await mutations()).toEqual([]);
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'done', attention_kind: 'unknown', project: 'Cursor picker', agent: 'cursor' }],
  });
  await expect(input).toBeEnabled();
  await expect(input).toHaveValue('grok');
  await expect(page.getByRole('button', { name: 'Attach' })).toBeDisabled();
  await page.getByRole('button', { name: 'Send filter text' }).click();
  await expect.poll(mutations).toEqual([
    expect.objectContaining({ type: 'send_filter_text', text: 'grok' }),
  ]);
  expect((await mutations())[0]).not.toHaveProperty('keys');
  await expect(input).toBeEnabled();
  await expect(input).toHaveValue('');
  await page.getByRole('button', { name: 'Arrow keys' }).click();
  await page.getByRole('button', { name: 'Down', exact: true }).click();
  await page.getByRole('button', { name: 'Enter', exact: true }).click();
  await expect.poll(mutations).toEqual([
    expect.objectContaining({ type: 'send_filter_text', text: 'grok' }),
    expect.objectContaining({ type: 'send_keys', keys: ['Down'] }),
    expect.objectContaining({ type: 'send_keys', keys: ['Enter'] }),
  ]);
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'plain',
    content: `${footer}\nSelected model: Grok Fast\n>`,
  });
  await expect(page.getByRole('combobox', { name: 'Prompt', exact: true })).toBeEnabled();
  await expect(page.getByRole('button', { name: 'Send prompt', exact: true })).toBeDisabled();
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'done', attention_kind: 'unknown', project: 'Cursor picker', agent: 'cursor' }],
  });
  const prompt = page.getByPlaceholder('Type a reply…');
  await expect(prompt).toBeEnabled();
  await expect(page.getByRole('button', { name: 'Attach' })).toBeEnabled();
  await prompt.fill('Continue');
  await page.getByRole('button', { name: 'Send prompt', exact: true }).click();
  await expect.poll(mutations).toEqual([
    expect.objectContaining({ type: 'send_filter_text', text: 'grok' }),
    expect.objectContaining({ type: 'send_keys', keys: ['Down'] }),
    expect.objectContaining({ type: 'send_keys', keys: ['Enter'] }),
    expect.objectContaining({ type: 'submit_prompt', text: 'Continue' }),
  ]);
});

test('centers plan keys and enables text only for the terminal editor', async ({ page }) => {
  await connectFedora(page, {
    capabilities: ['structured_questions', 'slash_commands', 'manual_terminal_input'],
  });
  await server(page, 0, {
    type: 'agents',
    agents: [{
      pane_id: 'w1:p1', status: 'blocked', project: 'Old controls', agent: 'opencode',
      options: ['Approve once', 'Deny'],
    }],
  });
  await expect(page.getByRole('heading', { name: 'Needs inspection' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Approve once' })).toBeHidden();
  await page.getByRole('button', { name: 'Open Old controls on Fedora' }).click();
  const terminal = page.getByRole('log');
  const history = Array.from({ length: 120 }, (_, index) => `question history ${index + 1}`);
  const choiceContent = [
    ...history,
    'Other (type your own)',
    'Enter select · n note · ↑/↓ move · Tab/←/→ · Esc cancel',
  ].join('\n');
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'plain', content: choiceContent,
  });
  const planInput = page.getByRole('combobox', { name: 'Prompt', exact: true });
  await expect(planInput).toBeEnabled();
  await expect(page.getByRole('button', { name: 'Send prompt', exact: true })).toBeDisabled();
  await expect(page.getByRole('button', { name: 'Attach' })).toBeDisabled();
  const directions = await page.locator('.generic-menu-actions > div > button').evaluateAll((elements) =>
    elements.slice(0, 4).map((element) => ({
      key: element.querySelector('kbd')?.textContent,
      label: element.textContent?.replace(element.querySelector('kbd')?.textContent || '', '').trim(),
    })));
  expect(directions).toEqual([
    { key: 'Left', label: 'Previous' },
    { key: 'Up', label: 'Up' },
    { key: 'Down', label: 'Down' },
    { key: 'Right', label: 'Next' },
  ]);
  const promptContent = [
    ...history,
    'Custom answer: Which weekend?',
    '>',
    'enter or ctrl+q submit  esc cancel  ctrl+g external editor',
  ].join('\n');
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'plain', content: promptContent,
  });
  await expect.poll(() => distanceFromBottom(terminal)).toBeLessThan(2);
  const beforeManual = (await commands(page)).findLast(command => command.type === 'read_pane')?.request_id;
  await page.getByRole('button', { name: 'Keyboard', exact: true }).click();
  const terminalInput = page.getByRole('textbox', { name: 'Terminal text', exact: true });
  await expect(terminalInput).toBeEnabled();
  await expect.poll(async () => (await commands(page)).findLast(command => command.type === 'read_pane')?.request_id).not.toBe(beforeManual);
  await replyToPaneRead(page, promptContent);
  await terminalInput.fill('custom weekend');
  await expect(page.getByRole('button', { name: 'Send text', exact: true })).toBeEnabled();
  await page.getByRole('button', { name: 'Send text', exact: true }).click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => ['send_terminal_text', 'send_input', 'send_text', 'send_keys'].includes(String(command.type)))
    .map((command) => ({ type: command.type, text: command.text, keys: command.keys }))).toEqual([
      { type: 'send_terminal_text', text: 'custom weekend', keys: undefined },
    ]);
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await server(page, 0, {
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'plain',
    content: `${promptContent}\nAccepted custom weekend`,
  });
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'working', project: 'Old controls', agent: 'opencode' }],
  });
  await expect.poll(() => distanceFromBottom(terminal)).toBeLessThan(2);
  await expect(page.getByRole('button', { name: 'Jump to latest' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Enter' })).toBeDisabled();

  await handshake(page, 0);
  await server(page, 0, {
    type: 'agents',
    agents: [{
      pane_id: 'w1:p1', status: 'blocked', attention_kind: 'chat',
      project: 'Chat ready', agent: 'codex',
    }],
  });
  await expect(page.getByPlaceholder('Type a reply…')).toBeEnabled();
  await expect(page.getByRole('button', { name: 'Approve once' })).toBeHidden();
});

test('reports when Herdr clips older terminal history', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Clipped app', agent: 'codex' });
  await server(page, 0, {
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'ansi',
    content: 'visible recent output',
    truncated: true,
  });
  const clippedNotice = page.getByRole('status').filter({ hasText: 'Older terminal history is not shown' });
  await expect(clippedNotice).toBeVisible();

  await server(page, 0, {
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'ansi',
    content: 'complete output',
    truncated: false,
  });
  await expect(clippedNotice).toBeHidden();
});

test('applies relay-watched terminal deltas and pauses the watcher when hidden', async ({ page }) => {
  await page.clock.install();
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'Realtime app', agent: 'codex' }, {
    capabilities: ['attention_classification', 'pane_realtime_delta', 'slash_commands'],
  });
  const initialRead = await lastCommand(page, 'read_pane');
  await server(page, 0, {
    request_id: initialRead.request_id, target: initialRead.target,
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'ansi',
    content: 'initial terminal output\nstable row\nthird row\n',
    content_fingerprint: 'content-1',
  });
  await expect(page.getByRole('log')).toContainText('initial terminal output');

  await expect.poll(async () =>
    (await commands(page)).findLast((command) => command.type === 'watch_pane')).toMatchObject({
    type: 'watch_pane',
    pane_id: 'w1:p1',
    content_fingerprint: 'content-1',
  });
  await server(page, 0, {
    type: 'pane_delta',
    pane_id: 'w1:p1',
    format: 'ansi',
    base_fingerprint: 'content-1',
    content_fingerprint: 'content-2',
    segments: [
      { copy_lines: 3 },
      { text: 'fresh terminal output\n' },
    ],
  });
  await expect(page.getByRole('log')).toContainText('fresh terminal output');
  await expect.poll(async () =>
    (await commands(page)).findLast((command) => command.type === 'pane_applied')).toMatchObject({
    type: 'pane_applied',
    pane_id: 'w1:p1',
    content_fingerprint: 'content-2',
  });

  const activeCommandCount = (await commands(page)).length;
  await page.clock.runFor(750);
  expect(await commands(page)).toHaveLength(activeCommandCount);
  await setPageVisibility(page, 'hidden');
  await expect.poll(async () =>
    (await commands(page)).findLast((command) => command.type === 'unwatch_pane')).toMatchObject({
    type: 'unwatch_pane',
    pane_id: 'w1:p1',
  });
  const hiddenCommandCount = (await commands(page)).length;
  await page.clock.runFor(750);
  expect(await commands(page)).toHaveLength(hiddenCommandCount);
  const terminal = page.getByRole('log');
  const cachedScreen = await terminal.locator('.term-screen').innerHTML();
  await setPageVisibility(page, 'visible');
  await expect.poll(async () =>
    (await commands(page)).findLast((command) => command.type === 'read_pane')).toMatchObject({
    type: 'read_pane',
    pane_id: 'w1:p1',
    content_fingerprint: 'content-2',
  });
  await expect(terminal.locator('.term-screen')).toHaveJSProperty('innerHTML', cachedScreen);
  const resumedRead = (await commands(page)).findLast(command => command.type === 'read_pane')!;
  await server(page, 0, {
    request_id: resumedRead.request_id, target: resumedRead.target,
    type: 'pane_unchanged',
    pane_id: 'w1:p1',
    content_fingerprint: 'content-2',
  });
  await expect(terminal.locator('.term-screen')).toHaveJSProperty('innerHTML', cachedScreen);
  await expect.poll(async () =>
    (await commands(page)).findLast((command) => command.type === 'watch_pane')).toMatchObject({
    type: 'watch_pane',
    pane_id: 'w1:p1',
    content_fingerprint: 'content-2',
  });
});

test('resets drafts and terminal output when moving to another agent', async ({ page }) => {
  await connectFedora(page);
  await server(page, 0, {
    type: 'agents',
    agents: [
      { pane_id: 'w1:p1', status: 'working', project: 'Working A', agent: 'codex' },
      { pane_id: 'w1:p2', status: 'blocked', attention_kind: 'approval', project: 'Blocked B', agent: 'claude', options: ['Approve once', 'Deny'] },
    ],
  });
  await page.getByRole('button', { name: 'Open Working A on Fedora' }).click();
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: 'private output from agent A' });
  await expect(page.getByRole('log')).toContainText('private output from agent A');
  await page.getByRole('combobox', { name: 'Prompt' }).fill('draft intended only for A');

  const before = (await commands(page)).length;
  const more = moreTrigger(page);
  await expect(more).toContainText('Next blocked');
  await more.press('Enter');
  const next = page.getByRole('button', { name: 'Next blocked: Blocked B on Fedora' });
  await expect(next).toBeFocused();
  for (const shortcut of ['Control+f', 'Meta+f']) {
    await page.keyboard.press(shortcut);
    await expect(page.getByPlaceholder('Find in terminal', { exact: true })).toHaveCount(0);
    await expect(next).toBeFocused();
  }
  await next.press('Enter');

  await expect(page.getByRole('banner').getByRole('heading', { name: 'Blocked B' })).toBeFocused();
  await expect(page.getByRole('main', { name: 'Terminal for Blocked B' })).toBeVisible();
  expect((await commands(page)).slice(before).filter(({ type }) =>
    ['acknowledge_pane', 'respond', 'answer_question', 'send_input', 'send_keys', 'submit_prompt'].includes(String(type)))).toEqual([]);
  await expect(page.getByRole('combobox', { name: 'Prompt' })).toHaveValue('');
  await expect(page.getByRole('log')).not.toContainText('private output from agent A');
});

test('binds the reader’s Next blocked action to the named generation', async ({ page }) => {
  await boot(page, [fedora]);
  await expect.poll(() => socketCount(page)).toBe(1);
  await saveDeviceCredential(page, { id: 'credential-reader', deviceId: 'device-reader', secret: 'R'.repeat(43), role: 'reader' });
  await handshake(page, 0);
  const current = { pane_id: 'w1:p1', status: 'working', project: 'Current', agent: 'codex' };
  const waiting = { pane_id: 'w1:p2', status: 'blocked', attention_kind: 'approval', agent: 'claude', options: ['Approve once', 'Deny'] };
  const incomplete = { ...waiting, pane_id: 'w1:p3', project: 'Incomplete', terminal_id: '', updated_at: 3 };
  const complete = { ...waiting, project: 'Complete', updated_at: 2 };
  const inventory = (...others: Record<string, unknown>[]) => server(page, 0, { type: 'agents', agents: [current, ...others] });
  await inventory(incomplete);
  await page.getByRole('button', { name: 'Open Current on Fedora' }).click();
  const more = await openMore(page);
  await expect(more.getByRole('button', { name: /^Next blocked/ })).toHaveCount(0);
  await more.getByRole('button', { name: 'Close', exact: true }).click();

  await inventory(incomplete, complete);
  await expect(moreTrigger(page)).toContainText('Next blocked');
  await moreTrigger(page).press('Enter');
  const original = more.getByRole('button', { name: 'Next blocked: Complete on Fedora' });
  await expect(original).toBeFocused();
  const currentUrl = page.url();
  const replacement = { ...complete, project: 'Replacement', generation: 2, updated_at: 4 };
  await inventory(incomplete, replacement);
  await expect(original).toHaveCount(0);
  await expect(more.getByRole('button', { name: /^Next blocked/ })).toHaveCount(0);
  await expect(more.getByRole('button', { name: 'Search all agents' })).toBeFocused();
  await expect(page).toHaveURL(currentUrl);
  await page.keyboard.press('Escape');

  await moreTrigger(page).press('Enter');
  const replaced = more.getByRole('button', { name: 'Next blocked: Replacement on Fedora' });
  await expect(replaced).toBeFocused();
  for (let snapshot = 0; snapshot < 2; snapshot++) {
    await inventory(incomplete, { ...replacement, status: 'working' });
  }
  await expect(replaced).toHaveCount(0);
  await expect(more.getByRole('button', { name: 'Search all agents' })).toBeFocused();
  await expect(page).toHaveURL(currentUrl);
  await page.keyboard.press('Escape');

  await inventory(incomplete, replacement);
  await chooseMore(page, 'Next blocked: Replacement on Fedora');
  await expect(page.getByRole('main', { name: 'Terminal for Replacement' })).toBeVisible();
  await expect(page.getByRole('combobox', { name: 'Prompt' })).toBeDisabled();
  expect((await commands(page)).filter(({ type }) => ['acknowledge_pane', 'respond', 'answer_question'].includes(String(type)))).toEqual([]);
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(page.getByRole('main', { name: 'Agents' })).toBeVisible();
});

test('withdraws Next blocked when another relay’s inventory becomes stale', async ({ page }) => {
  const mac = { id: 'mac', label: 'Mac', url: 'ws://127.0.0.1:8872', token: '' };
  await boot(page, [fedora, mac]);
  await expect.poll(() => socketCount(page)).toBe(2);
  await handshake(page, 0);
  await handshake(page, 1);
  await server(page, 0, { type: 'agents', agents: [{ pane_id: 'w1:p1', status: 'working', project: 'Current', agent: 'codex' }] });
  await server(page, 1, { type: 'agents', agents: [{ pane_id: 'w1:p1', status: 'blocked', attention_kind: 'approval', project: 'Waiting', agent: 'claude' }] });
  await page.getByRole('button', { name: 'Open Current on Fedora' }).click();

  await expect(moreTrigger(page)).toContainText('Next blocked');
  const more = await openMore(page);
  const jump = more.getByRole('button', { name: 'Next blocked: Waiting on Mac' });
  await expect(jump).toBeFocused();
  const url = page.url();

  await server(page, 1, { type: 'inventory_status', state: 'error', stale: true });
  await expect(jump).toHaveCount(0);
  await expect(more.getByRole('button', { name: 'Search all agents', exact: true })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(moreTrigger(page)).not.toContainText('Next blocked');
  await expect(page).toHaveURL(url);
  await expect(page.getByRole('main', { name: 'Terminal for Current' })).toBeVisible();

  await server(page, 1, { type: 'inventory_status', state: 'ready', stale: false });
  await expect(moreTrigger(page)).toContainText('Next blocked');
});

test('hides Next blocked during manual terminal input without removing the wide agent rail', async ({ page }) => {
  await page.setViewportSize({ width: 900, height: 740 });
  await connectFedora(page, { capabilities: ['attention_classification', 'manual_terminal_input'] });
  await server(page, 0, { type: 'agents', agents: [
    { pane_id: 'w1:p1', status: 'blocked', attention_kind: 'approval', project: 'Manual', agent: 'codex', options: ['Allow once', 'Deny'] },
    { pane_id: 'w1:p2', status: 'blocked', attention_kind: 'approval', project: 'Waiting', agent: 'claude', options: ['Approve once', 'Deny'] },
  ] });
  await page.getByRole('button', { name: 'Open Manual on Fedora' }).click();
  const banner = page.getByRole('banner');
  await expect(banner.getByRole('button')).toHaveCount(4);
  await expect(banner.getByRole('button', { name: 'Conversation history' })).toBeDisabled();
  await expect(banner.getByRole('button', { name: 'Inspect workspace' })).toBeDisabled();
  await expect(moreTrigger(page)).toContainText('Next blocked');
  const rail = page.getByRole('complementary', { name: 'Agent navigation' });
  await rail.getByRole('button', { name: 'Search all agents' }).click();
  await expect(page.getByRole('searchbox', { name: 'Search agents and workspaces' })).toBeFocused();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Keyboard', exact: true }).click();
  await expect(page.getByRole('textbox', { name: 'Terminal text' })).toBeVisible();
  await expect(moreTrigger(page)).not.toContainText('Next blocked');
  const more = await openMore(page);
  await expect(more.getByRole('button', { name: /^Next blocked/ })).toHaveCount(0);
});

test('keeps Claude desktop prompt and status in the shared terminal output', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'Wrapped status', agent: 'claude' });
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: [
      ...Array.from({ length: 8 }, (_, index) => `Conversation output ${index + 1}`),
      '❯ Try "edit Info.plist to..."',
      '─'.repeat(100),
      'Opus 4.8',
      'ctx: -',
      'main ~16',
      '/rc ⏸ manual mode on · ← for agents',
    ].join('\n'),
  });
  const terminal = page.getByRole('log');
  await expect(terminal).toContainText('Conversation output 8');
  await expect(terminal).toContainText('edit Info.plist');
  await expect(terminal).toContainText('Opus 4.8');
  await expect(terminal).toContainText('ctx: -');
  await expect(terminal).toContainText('manual mode');
});

test('keeps wide controller panes aligned and horizontally scrollable', async ({ page }) => {
  await connectFedora(page, {
    capabilities: ['attention_classification', 'slash_commands'],
  });
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'idle', project: 'Wide pane app', agent: 'claude' }],
  });
  await setAutoCommands(page, false);
  await page.getByRole('button', { name: 'Open Wide pane app on Fedora' }).click();
  const wideRow = `${'the pane is far wider than the phone viewport '.repeat(3)}and keeps going`;
  // A box border padded out to the pane's width. Preserved spaces may hang
  // past the edge instead of wrapping, which WebKit reports as scrollable
  // width, handing the reader a pane that pans sideways.
  const paddedRow = `╰─${' '.repeat(150)}─╯`;
  // Box-drawing rows must retain their desktop-width column alignment.
  const gridRow = `│ ${'aligned cell '.repeat(12)}│`;
  // Long unbroken tokens are routine in agent output.
  const tokenRow = `https://example.test/${'x'.repeat(300)}`;
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: ['first row', wideRow, paddedRow, gridRow, tokenRow, 'last row'].join('\n'),
  });

  const terminal = page.getByRole('log');
  const lines = terminal.locator('.ansi-line');
  await expect(lines).toHaveCount(6);

  // Preserve desktop alignment and permit horizontal scrolling, rather than
  // claiming that browser wrapping creates an independently sized TUI.
  const geometry = await terminal.evaluate((element) => {
    const rows = Array.from(element.querySelectorAll<HTMLElement>('.ansi-line'));
    const lineHeight = Number.parseFloat(getComputedStyle(element).lineHeight);
    const wide = rows[1];
    // A word split across lines reports more than one client rect. A word too
    // long to fit a line has to break; one that would have fit must not.
    let brokenWords = 0;
    const walker = document.createTreeWalker(wide, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const text = node.textContent || '';
      const pattern = /\S+/g;
      for (let match = pattern.exec(text); match; match = pattern.exec(text)) {
        const range = document.createRange();
        range.setStart(node, match.index);
        range.setEnd(node, match.index + match[0].length);
        const rects = Array.from(range.getClientRects());
        const advance = rects.reduce((total, rect) => total + rect.width, 0);
        if (rects.length > 1 && advance <= element.clientWidth) brokenWords += 1;
      }
    }
    return {
      lineHeight,
      wideHeight: wide.getBoundingClientRect().height,
      narrowHeight: rows[0].getBoundingClientRect().height,
      brokenWords,
      scrollWidth: element.scrollWidth,
      clientWidth: element.clientWidth,
    };
  });
  expect(geometry.lineHeight).toBeGreaterThan(0);
  expect(geometry.narrowHeight).toBeLessThan(geometry.lineHeight * 1.5);
  expect(geometry.wideHeight).toBeLessThan(geometry.lineHeight * 1.5);
  expect(geometry.brokenWords).toBe(0);
  expect(geometry.scrollWidth).toBeGreaterThan(geometry.clientWidth);
});

test('wraps wide terminal output for a paired reader credential', async ({ page }) => {
  // A reader never leases, even opted in on a relay that supports it.
  await page.addInitScript(() => localStorage.setItem('herdr_terminal_resize_session', 'true'));
  const capabilities = ['attention_classification', 'pane_size_opt_in', 'paging_keys', 'workspace_inspection'];
  await connectFedora(page, { capabilities });
  await saveDeviceCredential(page, { id: 'credential-reader', deviceId: 'device-reader', secret: 'R'.repeat(43), role: 'reader' });
  // Push a fresh connection snapshot so App's derived reader-role state observes
  // the persisted credential before the agent view is rendered.
  await handshake(page, 0, { capabilities });
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'idle', project: 'Reader pane', agent: 'claude', cwd: '/work/mobile' }],
  });
  await page.getByRole('button', { name: 'Open Reader pane on Fedora' }).click();
  const wideRow = `https://example.test/${'reader-output'.repeat(40)}`;
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: `${wideRow}\nSee dist/generated.ts`,
  });

  const reader = page.getByRole('main', { name: 'Terminal for Reader pane', exact: true });
  const readOnlyFeedback = reader.getByRole('status').filter({ hasText: 'Reader access is read only' });
  await expect(readOnlyFeedback).toContainText('Reader access is read only');
  await expect(readOnlyFeedback).toBeVisible();
  await expect(reader.getByRole('button', { name: 'Arrow keys' })).toBeDisabled();
  await expect(page.getByRole('combobox', { name: 'Prompt' })).toBeDisabled();
  const terminal = page.getByRole('log');
  const geometry = await terminal.evaluate((element) => {
    const row = element.querySelector<HTMLElement>('.ansi-line')!;
    return {
      rowHeight: row.getBoundingClientRect().height,
      lineHeight: Number.parseFloat(getComputedStyle(row).lineHeight),
      scrollWidth: element.scrollWidth,
      clientWidth: element.clientWidth,
    };
  });
  expect(geometry.rowHeight).toBeGreaterThan(geometry.lineHeight * 1.5);
  expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth + 1);

  await expect(terminal.getByText('See dist/generated.ts')).toBeVisible();
  await expect(terminal.getByRole('button', { name: 'dist/generated.ts', exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: 'Inspect workspace' }).click();
  const dialog = page.getByRole('dialog', { name: 'Workspace', exact: true });
  await expect(dialog.getByRole('complementary', { name: 'Workspace files' }).getByText('main.ts', { exact: true })).toBeVisible();
  await expect(dialog.getByRole('main', { name: 'Workspace preview' })).toContainText('Reader devices can see file names, not their contents.');
  await expect(dialog.getByRole('button')).toHaveCount(2);
  await dialog.getByRole('tab', { name: /^Changes/u }).click();
  await expect(dialog.getByRole('complementary', { name: 'Changed files' }).getByText('README.md', { exact: true })).toBeVisible();
  await expect(dialog.getByRole('button')).toHaveCount(2);
  await dialog.getByRole('button', { name: 'Close workspace inspector' }).click();
  expect((await commands(page)).filter((command) => command.type === 'workspace_file' || command.type === 'workspace_git_diff')).toHaveLength(0);
  await expect(readOnlyFeedback).toBeVisible();
  for (const name of ['Send prompt', 'Attach']) await expect(reader.getByRole('button', { name, exact: true })).toBeDisabled();
  await expect(reader.getByRole('combobox', { name: 'Prompt' })).toBeDisabled();
  const keyPad = reader.locator('.term-keys');
  await expect(keyPad.getByRole('button', { name: 'Enter', exact: true })).toBeDisabled();
  await expect(keyPad.locator('button:enabled, input:enabled')).toHaveCount(0);
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await page.getByRole('navigation', { name: 'Application' })
    .getByRole('button', { name: /^Settings(?:,|$)/ }).click();
  expect((await commands(page)).filter((command) => command.type === 'lease_pane_size')).toHaveLength(0);
  await expect(page.getByRole('switch', { name: 'Resize Session', exact: true }))
    .toHaveAccessibleDescription(/controller terminals keep the desktop width and scroll horizontally; read-only reader panes wrap to the phone width\./);
});

test('does not repopulate prompts after an unsafe dispatch failure', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Unsafe retry app', agent: 'codex' });
  const prompt = page.getByRole('combobox', { name: 'Prompt' });
  await prompt.fill('run this only once');
  await setAutoCommands(page, false);
  await page.getByRole('button', { name: 'Send prompt' }).click();
  await expect.poll(async () => (await commands(page)).some((entry) => entry.type === 'submit_prompt')).toBe(true);
  const command = (await commands(page)).find((entry) => entry.type === 'submit_prompt')!;
  await server(page, 0, {
    type: 'command_result',
    request_id: (command as Record<string, unknown>).request_id,
    action: 'submit_prompt',
    ok: false,
    phase: 'dispatched_unknown',
    error: 'Command may have executed; review the agent before retrying',
    data: { dispatched_unknown: true },
  });
  await expect(prompt).toHaveValue('');
});

test('preserves unsafe prompt state for older relays without error data', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Legacy retry app', agent: 'codex' });
  const prompt = page.getByRole('combobox', { name: 'Prompt' });
  await prompt.fill('run this only once');
  await setAutoCommands(page, false);
  await page.getByRole('button', { name: 'Send prompt' }).click();
  await expect.poll(async () => (await commands(page)).some((entry) => entry.type === 'submit_prompt')).toBe(true);
  const command = (await commands(page)).find((entry) => entry.type === 'submit_prompt')!;
  await server(page, 0, {
    type: 'command_result',
    request_id: (command as Record<string, unknown>).request_id,
    action: 'submit_prompt',
    ok: false,
    phase: 'dispatched_unknown',
    error: 'Command may have executed; review the agent before retrying',
  });
  await expect(prompt).toHaveValue('');
});

test('keeps the Pi desktop UI separate from the generic mobile composer', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'Pi app', agent: 'pi' });
  const rule = '─'.repeat(120);
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: [
      '\u001b[38;2;166;227;161mConversation output\u001b[0m', '', rule, '@\u001b[7m \u001b[0m', rule,
      '  .gitattributes                   .gitattributes',
      '→ AGENTS.md                        AGENTS.md',
      '  frontend/                        frontend', '  (4/20)',
      '\u001b[2m~/Development/herdr-mobile-relay (main)\u001b[0m',
      `\u001b[2m$0.000 (sub) 0.0%/272k (auto)${' '.repeat(80)}gpt-5.6-sol • xhigh\u001b[0m`,
    ].join('\n'),
  });

  const terminal = page.getByRole('log');
  const prompt = page.getByRole('combobox', { name: 'Prompt' });
  await expect(terminal).not.toHaveClass(/bottom-ui-terminal/);
  await expect(prompt).toHaveValue('');
  await expect(terminal).toContainText('Conversation output');
  await expect(terminal).toContainText('@');
  await expect(terminal).toContainText('.gitattributes');
  await expect(terminal).toContainText('AGENTS.md');
  await expect(terminal).toContainText('~/Development/herdr-mobile-relay');
  await expect(terminal).toContainText('gpt-5.6-sol');
  await expect(terminal.locator('.agent-current-ui-start')).toHaveCount(0);

  await prompt.fill('@AGENTS.md');
  await page.getByRole('button', { name: 'Send prompt' }).click();
  await expect.poll(async () => (await commands(page)).find((command) => command.type === 'submit_prompt')).toMatchObject({
    pane_id: 'w1:p1', text: '@AGENTS.md',
  });
  expect((await commands(page)).filter((command) => (
    command.type === 'send_keys' && JSON.stringify(command.keys) === JSON.stringify(['ctrl+c'])
  ))).toHaveLength(0);
});

test('keeps the Codex picker in the shared terminal with generic controls', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Codex placeholder', agent: 'codex' });
  const background = '\u001b[48;2;61;64;64m                    \u001b[0m';
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: [
      'Completed output', background,
      '\u001b[1;48;2;61;64;64m›\u001b[0m\u001b[48;2;61;64;64m @\u001b[0m',
      background,
      '> Default templates          Default templates for documents and presentations       Plugin',
      '  Analytics Dashboard        Create spreadsheets with the dashboard template         Skill',
      '  enter insert · esc close · ←/→ switch search modes                      [All Results]   Filesystem Only    Plugins',
    ].join('\n'),
  });

  const terminal = page.getByRole('log');
  const prompt = page.getByRole('combobox', { name: 'Prompt' });
  await expect(terminal).not.toHaveClass(/bottom-ui-terminal/);
  await expect(terminal).toContainText('Completed output');
  await expect(terminal).toContainText('Default templates');
  await expect(terminal).toContainText('Analytics Dashboard');
  await expect(terminal).toContainText('All Results');
  await expect(terminal.locator('.codex-picker-item')).toHaveCount(0);
  await expect(prompt).toHaveValue('');
  await expect(page.getByRole('button', { name: 'Previous result' })).toHaveCount(0);

  await page.getByRole('button', { name: 'Arrow keys' }).click();
  await page.getByRole('button', { name: 'Right', exact: true }).click();
  await expect.poll(async () => (await commands(page)).find((command) => (
    command.type === 'send_keys' && JSON.stringify(command.keys) === JSON.stringify(['Right'])
  ))).toMatchObject({ pane_id: 'w1:p1', keys: ['Right'] });
});

test('finds and highlights matches across virtualized terminal output', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'Search app', agent: 'codex' });
  const lines = Array.from({ length: 320 }, (_, index) => {
    if (index === 24) return 'needle early result';
    if (index === 286) return 'needle late result';
    return `terminal row ${index}`;
  });
  await server(page, 0, {
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'ansi',
    content: lines.join('\n'),
  });

  await chooseMore(page, 'Find in terminal');
  await expect(page.getByText('Type to find', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Previous match' }).locator('svg.find-action-symbol')).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Next match' }).locator('svg.find-action-symbol')).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Close find' }).locator('svg.find-action-symbol')).toHaveCount(1);
  const search = page.getByRole('searchbox', { name: 'Find in terminal output' });
  await search.fill('needle');
  await expect(page.getByText('1 of 2', { exact: true })).toBeVisible();
  await expect(page.locator('mark.terminal-find-match.active')).toHaveText('needle');
  await expect(page.getByRole('log')).toContainText('needle early result');

  await page.getByRole('button', { name: 'Next match' }).click();
  await expect(page.getByText('2 of 2', { exact: true })).toBeVisible();
  await expect(page.locator('mark.terminal-find-match.active')).toHaveText('needle');
  await expect(page.getByRole('log')).toContainText('needle late result');

  await search.press('Escape');
  await expect(search).toBeHidden();
  await expect(page.locator('mark.terminal-find-match')).toHaveCount(0);
});

for (const availability of ['available', 'no-capability', 'no-directory'] as const) {
  test(`Terminal file links are ${availability}`, async ({ page }) => {
    const cwd = availability === 'no-directory' ? '' : '/work/mobile';
    await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'File links', agent: 'codex', cwd }, {
      capabilities: availability === 'no-capability' ? [] : ['workspace_inspection'],
    });
    const terminal = page.getByRole('log');
    await server(page, 0, {
      type: 'pane_content', pane_id: 'w1:p1', format: 'plain',
      content: ' M src/main.ts:42\nSee https://example.com/docs/guide.html',
    });
    await expect(terminal).toContainText(' M src/main.ts:42');
    await expect(terminal.getByRole('link', { name: 'https://example.com/docs/guide.html' })).toHaveAttribute('target', '_blank');
    expect((await commands(page)).filter(({ type }) => String(type).startsWith('workspace_'))).toEqual([]);
    const path = terminal.getByRole('button', { name: 'src/main.ts:42', exact: true });
    if (availability !== 'available') await expect(path).toHaveCount(0);
    if (availability === 'no-directory') return;
    if (availability === 'no-capability') await handshake(page, 0, { capabilities: ['workspace_inspection'] });
    await expect(path).toBeVisible();
    await chooseMore(page, 'Find in terminal');
    await page.getByRole('searchbox', { name: 'Find in terminal output' }).fill('main');
    await expect(terminal.locator('[data-file-path="src/main.ts"] mark.terminal-find-match.active')).toHaveText('main');
  });
}

test('taps a Terminal file link and sends the resolved workspace-relative path', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'File links', agent: 'codex', cwd: '/work/mobile' }, {
    capabilities: ['workspace_inspection'],
  });
  const terminal = page.getByRole('log');
  const rows = Array.from({ length: 110 }, (_, index) => index === 25 ? ' M /work/mobile/src/main.ts' : `Terminal row ${index}`);
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: rows.join('\n') });
  await expect(terminal).toContainText('Terminal row 109');
  await terminal.evaluate(element => { element.scrollTop = 300; });
  const link = terminal.getByRole('button', { name: '/work/mobile/src/main.ts', exact: true });
  await expect(link).toBeInViewport({ ratio: 1 });
  const scrollTop = await terminal.evaluate(element => element.scrollTop);
  expect(scrollTop).toBeGreaterThan(0);
  expect(await distanceFromBottom(terminal)).toBeGreaterThan(200);
  await link.tap();
  const dialog = page.getByRole('dialog', { name: 'Workspace', exact: true });
  await expect(dialog.getByLabel('Contents of src/main.ts')).toHaveValue('# Workspace preview\n\nRead-only file contents.');
  await expect(dialog.getByRole('complementary', { name: 'Workspace files' })).toHaveCount(0);
  expect(await lastCommand(page, 'workspace_file')).toMatchObject({ pane_id: 'w1:p1', path: 'src/main.ts' });
  await dialog.getByRole('button', { name: 'Close workspace inspector' }).click();
  await expect(dialog).toBeHidden();
  expect(await terminal.evaluate(element => element.scrollTop)).toBe(scrollTop);
  await page.getByRole('button', { name: 'Inspect workspace' }).click();
  await expect(dialog.getByRole('complementary', { name: 'Workspace files' })).toBeVisible();
  await expect(dialog.getByText('Choose a file to preview it.')).toBeVisible();
});

test('refreshes file links on the held Terminal frame when the working directory changes during Resize Session', async ({ page }) => {
  const agent = { pane_id: 'w1:p1', status: 'working', project: 'Resizing file links', agent: 'codex', cwd: '/work/mobile' };
  await openAgent(page, agent, { capabilities: ['workspace_inspection'] });
  const terminal = page.getByRole('log');
  const oldPath = '/work/mobile/src/main.ts';
  const newPath = '/work/other/src/main.ts';
  const oldLink = terminal.getByRole('button', { name: oldPath, exact: true });
  const newLink = terminal.getByRole('button', { name: newPath, exact: true });
  await server(page, 0, {
    type: 'pane_content', pane_id: agent.pane_id, format: 'plain', content: `${oldPath}\n${newPath}`,
  });
  await expect(oldLink).toBeVisible();
  await expect(newLink).toHaveCount(0);

  await handshake(page, 0, { capabilities: ['workspace_inspection', 'pane_size_opt_in'] });
  await expect(terminal).toHaveClass(/resize-layout/);
  await server(page, 0, {
    type: 'pane_content', pane_id: agent.pane_id, format: 'plain', content: 'Transient repaint', resize_settling: true,
  });
  await expect(oldLink).toBeVisible();
  await server(page, 0, { type: 'agents', agents: [{ ...agent, cwd: '/work/other' }] });

  await expect(newLink).toBeVisible();
  await expect(oldLink).toHaveCount(0);
  await expect(terminal).not.toContainText('Transient repaint');
  await terminal.getByText(oldPath, { exact: false }).click();
  await expect(page.getByRole('dialog', { name: 'Workspace', exact: true })).toBeHidden();
  expect((await commands(page)).filter(({ type }) => String(type).startsWith('workspace_'))).toEqual([]);
});

test('loads the key row editor on click and saves a keyboard edit for one exact tap after reload', async ({ page }) => {
  const editorRequests: string[] = [];
  page.on('request', (request) => {
    if (request.url().includes('/KeyRowEditor-')) editorRequests.push(request.url());
  });
  const agent = {
    pane_id: 'w1:p1', status: 'idle', project: 'Key row edit', agent: 'claude',
    server_session_id: 'primary', terminal_id: 'terminal-1', generation: 1,
  };
  await openAgent(page, agent);
  const keysSent = async () => (await commands(page)).filter((command) => command.type === 'send_keys');
  const row = page.locator('.term-keys');
  const chord = row.getByRole('button', { name: 'Ctrl+C', exact: true });
  await expect(row.getByRole('button', { name: 'Enter', exact: true })).toBeVisible();
  expect(editorRequests).toEqual([]);

  await chooseMore(page, 'Manage agent');
  const manage = page.getByRole('dialog', { name: 'Manage Agent' });
  const edit = manage.getByRole('button', { name: 'Edit key row' });
  await expect(edit).toBeVisible();
  expect(editorRequests).toEqual([]);
  await edit.click();
  const picker = manage.getByRole('combobox', { name: 'Add a key' });
  await expect(picker).toBeFocused();
  expect(editorRequests).toHaveLength(1);
  await picker.selectOption('ctrl-letter');
  const letter = manage.getByRole('combobox', { name: 'Letter', exact: true });
  await letter.selectOption('C');
  await manage.getByRole('button', { name: 'Add', exact: true }).press('Enter');
  await manage.getByRole('button', { name: 'Move earlier: Ctrl+C' }).press('Enter');
  await expect(manage.getByRole('status')).toHaveText('Ctrl+C moved to position 8 of 9.');
  await manage.getByRole('button', { name: 'Remove Esc', exact: true }).press('Enter');
  await manage.getByRole('button', { name: 'Save', exact: true }).press('Enter');
  await expect(edit).toBeFocused();
  await manage.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(chord).toBeVisible();
  expect(await keysSent()).toEqual([]);

  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await page.reload();
  await expect.poll(() => socketCount(page)).toBe(1);
  await handshake(page, 0);
  await server(page, 0, { type: 'agents', agents: [agent] });
  await page.getByRole('button', { name: 'Open Key row edit on Fedora' }).click();
  await expect(row.getByRole('button').last()).toHaveText('Enter');
  await expect(row.getByRole('button', { name: 'Esc', exact: true })).toHaveCount(0);
  await chord.tap();
  await expect.poll(keysSent).toEqual([expect.objectContaining({
    pane_id: agent.pane_id,
    target: { relay_id: fedora.id, pane_id: agent.pane_id, server_session_id: 'primary', terminal_id: 'terminal-1', generation: 1 },
    keys: ['ctrl+c'], activity_label: 'Ctrl+C',
  })]);
});

test('keeps Manage open if the key row editor cannot load', async ({ page }) => {
  await page.route('**/KeyRowEditor-*.js', (route) => route.abort());
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Key row', agent: 'claude' });
  await chooseMore(page, 'Manage agent');
  const manage = page.getByRole('dialog', { name: 'Manage Agent' });
  await manage.getByRole('button', { name: 'Edit key row' }).click();
  await expect(manage.getByRole('alert')).toHaveText('Could not open the key row editor.');
  await expect(manage.getByRole('button', { name: 'Edit key row' })).toBeEnabled();
  await expect(manage.getByRole('combobox', { name: 'Default View' })).toBeVisible();
});

test('scrolls the Large default key row at 320px without moving Keyboard or resizing the buttons', async ({ page, browserName }) => {
  await page.setViewportSize({ width: 500, height: 740 });
  await page.addInitScript(() => localStorage.setItem('herdr_terminal_font_size', 'large'));
  await openAgent(page, { pane_id: 'w1:p1', status: 'blocked', attention_kind: 'approval', project: 'Keyboard row', agent: 'claude', options: ['Allow once', 'Deny'] },
    { capabilities: ['attention_classification', 'manual_terminal_input'] });
  const row = page.locator('.term-keys');
  const strip = row.locator('.key-strip');
  const keyboard = row.getByRole('button', { name: 'Keyboard', exact: true });
  const esc = row.getByRole('button', { name: 'Esc', exact: true });
  const enter = row.getByRole('button', { name: 'Enter', exact: true });
  await expect(strip.getByRole('button', { name: 'Keyboard', exact: true })).toBeInViewport({ ratio: 1 });
  const height = (await esc.boundingBox())!.height;
  const rowHeight = (await row.boundingBox())!.height;
  await keyboard.focus();
  await page.setViewportSize({ width: 320, height: 740 });
  await expect(row).toHaveClass(/scrolling/);
  await expect(strip.getByRole('button', { name: 'Keyboard', exact: true })).toHaveCount(0);
  await expect(keyboard).toBeInViewport({ ratio: 1 });
  await expect(esc).toBeInViewport({ ratio: 1 });
  expect(await strip.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  await expect(keyboard).toBeFocused();
  await page.keyboard.press('Enter');
  const input = page.getByRole('region', { name: 'Keyboard', exact: true });
  await expect(input).toBeVisible();
  await input.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(keyboard).toBeFocused();

  if (browserName === 'chromium') {
    const session = await page.context().newCDPSession(page);
    const { x, y, width } = (await esc.boundingBox())!;
    const touchY = Math.round(y + height / 2);
    const start = Math.round(x + width / 2 + 180);
    await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: start, y: touchY }] });
    for (const distance of [36, 72, 120, 180]) {
      await session.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: start - distance, y: touchY }] });
    }
    await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    await session.detach();
  } else {
    await strip.evaluate((el) => { el.scrollLeft = el.scrollWidth; });
  }
  await expect(enter).toBeInViewport({ ratio: 0.98 });
  await expect(keyboard).toBeInViewport({ ratio: 1 });
  expect((await enter.boundingBox())!.height).toBe(height);
  expect((await row.boundingBox())!.height).toBe(rowHeight);
  expect((await commands(page)).filter((command) => command.type === 'send_keys')).toEqual([]);

  await keyboard.focus();
  await page.setViewportSize({ width: 500, height: 740 });
  await expect(strip.getByRole('button', { name: 'Keyboard', exact: true })).toBeFocused();
});

test('keeps both key menus unclipped at opposite ends of a scrolled key row', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await page.addInitScript(() => {
    localStorage.setItem('herdr_terminal_key_row', JSON.stringify([
      'fkeys', 'ctrl+a', 'ctrl+b', 'ctrl+c', 'ctrl+d', 'ctrl+e', 'ctrl+f', 'ctrl+g', 'ctrl+h', 'shift+tab', 'arrows',
    ]));
  });
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Key menus', agent: 'claude' }, { capabilities: ['paging_keys'] });
  const row = page.locator('.term-keys');
  const strip = row.locator('.key-strip');
  const fkeys = row.getByRole('button', { name: 'Function keys' });
  const arrows = row.getByRole('button', { name: 'Arrow keys' });
  const functions = row.getByRole('group', { name: 'Function keys' });
  const navigation = row.getByRole('group', { name: 'Navigation keys' });
  await expect(row).toHaveClass(/scrolling/);
  await fkeys.tap();
  await expect(functions).toBeInViewport({ ratio: 1 });
  await functions.getByRole('button', { name: 'F1', exact: true }).click({ trial: true });
  await strip.evaluate((el) => { el.scrollLeft = el.scrollWidth; });
  await expect(functions).toBeInViewport({ ratio: 1 });

  await arrows.tap();
  await expect(functions).toBeHidden();
  await expect(navigation).toBeInViewport({ ratio: 1 });
  const arrowBounds = (await arrows.boundingBox())!;
  const menuBounds = (await navigation.boundingBox())!;
  expect(menuBounds.x + menuBounds.width).toBeCloseTo(arrowBounds.x + arrowBounds.width, 0);
  await navigation.getByRole('button', { name: 'Page down' }).click({ trial: true });
  await strip.evaluate((el) => { el.scrollLeft = 0; });
  const rowBounds = (await row.boundingBox())!;
  await expect.poll(async () => (await navigation.boundingBox())?.x)
    .toBeCloseTo(rowBounds.x + rowBounds.width - menuBounds.width, 0);
  await expect(navigation).toBeInViewport({ ratio: 1 });
  expect((await commands(page)).filter((command) => command.type === 'send_keys')).toEqual([]);
});

test('keeps the terminal key row compact on touch screens', async ({ page }) => {
  await openOmpPane(page, 'Key row');
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: 'ready' });
  const esc = page.getByRole('button', { name: 'Esc', exact: true }).last();
  await expect(esc).toBeVisible();
  expect(await page.evaluate(() => matchMedia('(pointer: coarse)').matches)).toBe(true);
  expect((await esc.boundingBox())!.height).toBeLessThan(44);
});

test('fits and sends paging keys in the arrow menu at 320px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Paging', agent: 'claude' }, { capabilities: [] });
  const arrows = page.getByRole('button', { name: 'Arrow keys' });
  const menu = page.getByRole('group', { name: 'Navigation keys' });
  const row = page.locator('.term-keys');
  const controls = () => row.getByRole('button').evaluateAll((buttons) =>
    buttons.map((button) => button.getAttribute('aria-label') ?? button.textContent?.trim()));
  await expect(arrows).toBeVisible();
  const controlsBefore = await controls();

  await arrows.click();
  await expect(menu).toBeVisible();
  const before = (await menu.boundingBox())!;
  await handshake(page, 0, { capabilities: ['paging_keys'] });
  for (const name of ['Home', 'Page up', 'End', 'Page down']) {
    const button = menu.getByRole('button', { name, exact: true });
    await expect(button).toBeVisible();
    expect(await button.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
  }
  const after = (await menu.boundingBox())!;
  expect({ width: after.width, height: after.height }).toEqual({ width: before.width, height: before.height });
  await expect(menu).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

  await arrows.click();
  await expect(menu).toBeHidden();
  expect(await controls()).toEqual(controlsBefore);
  expect(await row.evaluate((element) => {
    const rowRect = element.getBoundingClientRect();
    const buttons = [...element.querySelectorAll('button')].map((button) => button.getBoundingClientRect());
    return buttons.every((rect) => rect.top === buttons[0].top &&
      rect.left >= rowRect.left && rect.right <= rowRect.right && rect.top >= rowRect.top && rect.bottom <= rowRect.bottom);
  })).toBe(true);

  const ctrl = page.getByRole('button', { name: 'Ctrl', exact: true });
  await ctrl.click();
  await arrows.click();
  await menu.getByRole('button', { name: 'End', exact: true }).click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys').map((command) => command.keys)).toEqual([['ctrl+end']]);
  await expect(ctrl).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('textbox', { name: 'Modifier shortcut character' })).toBeFocused();
});

test('refreshes agents on return home and preserves shared terminal behavior', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'working', project: 'Terminal app', agent: 'opencode', server_session_id: 'session-1', terminal_id: 'terminal-1', generation: 1 });
  await expect(page.getByRole('img', { name: 'Working' })).toBeVisible();
  const attachFiles = page.getByRole('button', { name: 'Attach' });
  const arrowKeys = page.getByRole('button', { name: 'Arrow keys' });
  const enterKey = page.getByRole('button', { name: 'Enter' });
  const tabKey = page.getByRole('button', { name: 'Tab', exact: true });
  const ctrlKey = page.getByRole('button', { name: 'Ctrl', exact: true });
  const shiftKey = page.getByRole('button', { name: 'Shift', exact: true });
  const altKey = page.getByRole('button', { name: 'Alt', exact: true });
  const modifierLetter = page.getByRole('textbox', { name: 'Modifier shortcut character' });
  const copyOutput = page.getByRole('button', { name: 'Copy', exact: true });
  await expect(attachFiles.locator('svg')).toBeVisible();
  await expect(arrowKeys.locator('svg')).toBeVisible();
  await expect(enterKey).toBeVisible();
  await expect(ctrlKey).toBeVisible();
  await expect(shiftKey).toBeVisible();
  await expect(altKey).toBeVisible();
  await expect(copyOutput).toBeVisible();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'false');
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'false');
  await expect(altKey).toHaveAttribute('aria-pressed', 'false');
  await expect(attachFiles).not.toContainText('▧');
  await expect(arrowKeys).not.toContainText('⌨');
  await arrowKeys.click();
  await expect(page.getByRole('button', { name: 'Up', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /^(Home|End|Page up|Page down)$/ })).toHaveCount(0);
  await expect(page.locator('.arrow-popup').getByRole('button', { name: 'Enter' })).toHaveCount(0);
  await enterKey.click();
  expect((await commands(page)).find((command) => command.type === 'send_keys')).toMatchObject({
    pane_id: 'w1:p1', keys: ['Enter'],
  });
  await shiftKey.click();
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await modifierLetter.press('c');
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['shift+c'])).length).toBe(1);
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await modifierLetter.press('d');
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['shift+d'])).length).toBe(1);
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await ctrlKey.click();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await modifierLetter.press('c');
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+shift+c'])).length).toBe(1);
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await shiftKey.click();
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'false');
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await modifierLetter.press('o');
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+o'])).length).toBe(1);
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await ctrlKey.click();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'false');
  await expect(page.locator('#modifier-key-input')).not.toBeFocused();
  await expect(modifierLetter).toHaveCount(0);
  await tabKey.click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['Tab'])).length).toBe(1);
  await shiftKey.click();
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await tabKey.click();
  await tabKey.click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['shift+tab'])).length).toBe(2);
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await ctrlKey.click();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await tabKey.click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+shift+tab'])).length).toBe(1);
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await arrowKeys.click();
  await page.getByRole('button', { name: 'Up', exact: true }).click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+shift+up'])).length).toBe(1);
  await altKey.click();
  await expect(altKey).toHaveAttribute('aria-pressed', 'true');
  await modifierLetter.press('x');
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+alt+shift+x'])).length).toBe(1);
  await altKey.click();
  await enterKey.click();
  await expect.poll(async () => (await commands(page))
    .filter((command) => command.type === 'send_keys'
      && JSON.stringify(command.keys) === JSON.stringify(['ctrl+shift+enter'])).length).toBe(1);
  await expect(page.getByRole('status').filter({ hasText: 'Ctrl+Shift+Enter sent' })).toBeVisible();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await ctrlKey.click();
  await shiftKey.click();
  await expect(page.locator('#modifier-key-input')).not.toBeFocused();
  await expect(modifierLetter).toHaveCount(0);
  await shiftKey.click();
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'true');
  await expect(modifierLetter).toBeFocused();
  await page.getByRole('combobox', { name: 'Prompt' }).focus();
  await expect(shiftKey).toHaveAttribute('aria-pressed', 'false');
  await expect(page.locator('#modifier-key-input')).not.toBeFocused();
  await expect(modifierLetter).toHaveCount(0);
  const refreshesBeforeBack = (await commands(page)).filter((command) => command.type === 'refresh_agents').length;
  await page.getByRole('button', { name: 'Back' }).click();
  await expect.poll(async () => (await commands(page)).filter((command) => command.type === 'refresh_agents').length)
    .toBe(refreshesBeforeBack + 1);
  await server(page, 0, { type: 'agents', agents: [{ pane_id: 'w1:p1', status: 'working', project: 'Terminal app', agent: 'opencode', server_session_id: 'session-1', terminal_id: 'terminal-1', generation: 1 }] });
  await expect(page.getByRole('button', { name: 'Open Terminal app on Fedora' })).toBeVisible();
  await page.getByRole('button', { name: 'Open Terminal app on Fedora' }).click();
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: '     + Thought: 1.0s\n\u001b[38;5;6m     Safe <img src=x onerror=alert(1)>\u001b[0m\n     Docs https://example.com/report?q=1\n     Details\n     ▣ Build · model · 1s' });
  const terminal = page.getByRole('log');
  await expect(terminal).toContainText('Safe <img src=x onerror=alert(1)>');
  expect(await terminal.locator('img').count()).toBe(0);
  const terminalLink = terminal.getByRole('link', { name: 'https://example.com/report?q=1' });
  await expect(terminalLink).toHaveAttribute('target', '_blank');
  await expect(terminalLink).toHaveAttribute('rel', 'noopener noreferrer');
  await expect(terminalLink).toHaveAttribute('referrerpolicy', 'no-referrer');
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async (text: string) => {
          (window as typeof window & { __copiedTerminal?: string }).__copiedTerminal = text;
        },
      },
    });
  });
  await copyOutput.click();
  await expect.poll(() => page.evaluate(
    () => (window as typeof window & { __copiedTerminal?: string }).__copiedTerminal,
  )).toBe('Safe <img src=x onerror=alert(1)>\nDocs https://example.com/report?q=1\nDetails');
  await server(page, 0, {
    type: 'pane_content',
    pane_id: 'w1:p1',
    format: 'plain',
    content: [
      '     + Thought: 0.08s',
      '     Updated the canonical plan to:',
      '',
      '     - Final plan consistency assertions pass.',
      '     ▣ Build · model · 0.08s',
      '     ※ recap: Goal: implement the strategy.',
    ].join('\n'),
  });
  await copyOutput.click();
  await expect.poll(() => page.evaluate(
    () => (window as typeof window & { __copiedTerminal?: string }).__copiedTerminal,
  )).toBe('Updated the canonical plan to:\n\n- Final plan consistency assertions pass.');

  const permissionHeader = terminal.locator('.ansi-line', { hasText: 'Permissions ·' });
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: 'Permissions ·  \u001b[48;2;36;74;50mAllow\u001b[0m Ask Deny',
  });
  await expect(permissionHeader.locator('span', { hasText: 'Allow' }))
    .toHaveCSS('background-color', 'rgb(36, 74, 50)');
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: 'Permissions ·  Allow Ask \u001b[48;2;36;74;50mDeny\u001b[0m',
  });
  await expect(permissionHeader.locator('span', { hasText: 'Deny' }))
    .toHaveCSS('background-color', 'rgb(36, 74, 50)');

  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: ['Before', '', '', '', '', '----------------', '', '————————', '', '________________', '', '', '', 'After'].join('\n'),
  });
  expect(await terminal.evaluate((element) => {
    const rows = element.querySelector('.term-screen')?.children || element.children;
    let blankRun = 0;
    let maximumBlankRun = 0;
    for (const row of rows) {
      if (row.classList.contains('ansi-line') && !row.textContent?.trim()) {
        blankRun += 1;
        maximumBlankRun = Math.max(maximumBlankRun, blankRun);
      } else blankRun = 0;
    }
    return {
      maximumBlankRun,
      separators: element.querySelectorAll('.term-separator').length,
    };
  })).toEqual({ maximumBlankRun: 4, separators: 0 });

  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: `─ Worked for 1m 46s ${'─'.repeat(120)}`,
  });
  await expect(terminal.locator('.ansi-line')).toHaveText(`─ Worked for 1m 46s ${'─'.repeat(120)}`);

  const claudeRule = '─'.repeat(120);
  await server(page, 0, {
    type: 'agents',
    agents: [{ pane_id: 'w1:p1', status: 'working', project: 'Terminal app', agent: 'claude', server_session_id: 'session-1', terminal_id: 'terminal-1', generation: 1 }],
  });
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: [
      `\u001b[36m│\u001b[0m  Claude result${' '.repeat(80)}\u001b[36m│\u001b[0m`,
      '\u001b[36m│\u001b[0m',
      `\u001b[36m╰${claudeRule}╯\u001b[0m`,
      `\u001b[36m${claudeRule}\u001b[0m`,
      `\u001b[36m╭${claudeRule}╮\u001b[0m`,
      `\u001b[38;5;147m${'▔'.repeat(150)}\u001b[0m`,
      `\u001b[2m${claudeRule} Opus 4.8 | ctx: 20%\u001b[0m`,
    ].join('\n'),
  });
  await expect(terminal.locator('.ansi-line').filter({ hasText: 'Claude result' })).toContainText('Claude result');
  await expect(terminal.locator('.ansi-line').filter({ hasText: 'Opus 4.8' })).toContainText('Opus 4.8 | ctx: 20%');
  await expect(terminal.locator('.term-separator')).toHaveCount(0);

  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: `${'.'.repeat(120)} [29%]`,
  });
  await expect(terminal.locator('.ansi-line')).toHaveText(`${'.'.repeat(120)} [29%]`);

  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi',
    content: '\u001b[48;2;250;250;250;38;2;20;20;20mMac light terminal\u001b[0m',
  });
  const normalizedMacRow = terminal.locator('.ansi-line', { hasText: 'Mac light terminal' });
  await expect(normalizedMacRow).toHaveCSS('background-color', 'rgb(61, 64, 64)');
  await expect(normalizedMacRow.locator('span')).toHaveCSS('color', 'rgb(236, 239, 244)');

  const composer = page.getByRole('combobox', { name: 'Prompt' });
  await composer.focus();
  await composer.fill('draft prompt');
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: 'newest live frame' });
  await expect(page.getByRole('log')).toContainText('newest live frame');
  await expect(composer).toBeFocused();
  await expect(composer).toHaveValue('draft prompt');
  await composer.evaluate((element) => (element as HTMLTextAreaElement).blur());

  const longFrame = Array.from({ length: 120 }, (_, index) => `terminal line ${index}`).join('\n');
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: longFrame });
  await terminal.evaluate((element) => {
    element.scrollTop = 0;
    element.dispatchEvent(new Event('scroll'));
  });
  await server(page, 0, { type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: `${longFrame}\nlatest output` });
  expect(await distanceFromBottom(terminal)).toBeGreaterThan(2);
  await terminal.evaluate(element => { element.scrollTop = element.scrollHeight; element.dispatchEvent(new Event('scroll')); });
  await expect.poll(() => distanceFromBottom(terminal)).toBeLessThan(2);

  await page.locator('input[type=file][accept="image/*"]').setInputFiles({ name: 'shot.png', mimeType: 'image/png', buffer: Buffer.from('png') });
  await expect(composer).toHaveValue(/Attachment: attachment:test-1/);
  expect((await commands(page)).find((command) => command.type === 'upload_begin')).toMatchObject({
    files: [{ name: 'shot.png', media_type: 'image/png', bytes: 3 }],
    protocol: 3,
    target: {
      server_session_id: 'session-1',
      pane_id: 'w1:p1',
      terminal_id: 'terminal-1',
      generation: 1,
    },
  });
  expect((await commands(page)).find((command) => command.type === 'upload_chunk')).toMatchObject({
    data: 'cG5n',
    sha256: '8f8cbb7dcf46e0bc7d53265749a6c17d116093a6ba95e442764060c76fd4a86c',
    protocol: 3,
  });

  await composer.fill('send this');
  await page.getByRole('button', { name: 'Send prompt' }).click();
  expect((await commands(page)).find((command) => command.type === 'submit_prompt')).toMatchObject({ text: 'send this', pane_id: 'w1:p1' });
});

test('interrupts and sends function keys from the terminal pad', async ({ page }) => {
  await openAgent(page, { pane_id: 'w1:p1', status: 'idle', project: 'Pad app', agent: 'codex' });
  await server(page, 0, {
    type: 'pane_content', pane_id: 'w1:p1', format: 'ansi', content: 'a shell at rest',
  });

  const keysSent = async (keys: string[]) => (await commands(page)).filter((command) =>
    command.type === 'send_keys' && JSON.stringify(command.keys) === JSON.stringify(keys)).length;

  // The pad carries no dedicated Ctrl+C button: interrupting is the armed Ctrl
  // chord, which keeps the whole pad on one row.
  await expect(page.getByRole('button', { name: 'Ctrl+C' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Ctrl', exact: true }).click();
  await page.getByRole('textbox', { name: 'Modifier shortcut character' }).press('c');
  await expect.poll(() => keysSent(['ctrl+c'])).toBe(1);

  // Ctrl stays armed for repeated chords, so the pad must be disarmed before an
  // unmodified key: otherwise F5 would leave as ctrl+f5.
  const ctrlKey = page.getByRole('button', { name: 'Ctrl', exact: true });
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'true');
  await ctrlKey.click();
  await expect(ctrlKey).toHaveAttribute('aria-pressed', 'false');

  await page.getByRole('button', { name: 'Function keys' }).first().click();
  await page.getByRole('button', { name: 'F5', exact: true }).click();
  await expect.poll(() => keysSent(['f5'])).toBe(1);
});
