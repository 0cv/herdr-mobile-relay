import { expect, test } from '@playwright/test';
import { chooseMore, openMore } from '../support/journey-chrome';
import { saveDeviceCredential } from '../support/journey-device';
import { boot, closeSocket, commands, composerTarget, fedora, handshake, lastCommand, reply, server, setAutoCommands, socketCount } from '../support/journey-relay';

const agent = { ...composerTarget, project: 'Core turn', agent: 'claude', status: 'working', raw_status: 'working' };
const stopButton = { name: 'Stop turn', exact: true } as const;

test.beforeEach(async ({ page }) => {
  await boot(page, [fedora]);
  await expect.poll(() => socketCount(page)).toBe(1);
  await saveDeviceCredential(page, { id: 'cred-stop', deviceId: 'device-stop', secret: 'S'.repeat(43), role: 'controller' });
  await handshake(page, 0, { capabilities: ['interrupt_turn'] });
  await server(page, 0, { type: 'agents', agents: [agent] });
  await page.getByRole('button', { name: 'Open Core turn on Fedora' }).click();
  await setAutoCommands(page, false);
});

test('a controller can stop a working turn on a core relay without leaving the agent', async ({ page }) => {
  const more = await openMore(page);
  await more.getByRole('button', stopButton).click();
  const command = await lastCommand(page, 'interrupt_turn');
  expect(command).toMatchObject({ pane_id: agent.pane_id, target: composerTarget });
  await reply(page, command, { outcome: 'stopped' });
  await expect(page.getByText('Stopped', { exact: true })).toBeVisible();
  await expect(page.getByRole('main', { name: 'Terminal for Core turn' })).toBeVisible();
  await server(page, 0, { type: 'agents', agents: [{ ...agent, raw_status: 'idle' }] });
  const pendingProbeMenu = await openMore(page);
  await expect(pendingProbeMenu.getByRole('button', { name: 'Manage agent' })).toBeVisible();
  await expect(pendingProbeMenu.getByRole('button', stopButton)).toHaveCount(0);
});

test('Stop turn is hidden while the relay inventory is unavailable or disconnected', async ({ page }) => {
  const more = await openMore(page);
  const stop = more.getByRole('button', stopButton);
  await expect(stop).toBeEnabled();

  await server(page, 0, { type: 'inventory_status', state: 'error', stale: true });
  await expect(stop).toHaveCount(0);
  await server(page, 0, { type: 'inventory_status', state: 'ready' });
  await expect(stop).toBeEnabled();

  await closeSocket(page, 0);
  await expect(stop).toHaveCount(0);
});

test('Stop turn is pending only for the target it was sent to', async ({ page }) => {
  const otherTarget = { ...composerTarget, pane_id: 'w1:p2', terminal_id: 'other-terminal', agent_session_id: 'other-session' };
  await server(page, 0, { type: 'agents', agents: [agent, { ...agent, ...otherTarget, project: 'Other turn' }] });

  await chooseMore(page, 'Stop turn');
  const first = await lastCommand(page, 'interrupt_turn');
  const more = await openMore(page);
  const stop = more.getByRole('button', stopButton);
  await expect(stop).toBeDisabled();

  const jump = page.getByRole('dialog', { name: 'Jump to agent' });
  await more.getByRole('button', { name: 'Search all agents' }).click();
  await jump.getByRole('button', { name: /Other turn/ }).click();
  await chooseMore(page, 'Stop turn');
  const stops = async () => (await commands(page)).filter(command => command.type === 'interrupt_turn');
  await expect.poll(async () => (await stops()).length).toBe(2);
  const [, second] = await stops();
  expect(second).toMatchObject({ target: otherTarget });

  await openMore(page);
  await expect(stop).toBeDisabled();
  await reply(page, first, { outcome: 'stopped' });
  await expect(page.getByText('Stopped', { exact: true })).toBeVisible();
  await expect(stop).toBeDisabled();
  await reply(page, second, { outcome: 'stopped' });
  await expect(stop).toBeEnabled();
});
