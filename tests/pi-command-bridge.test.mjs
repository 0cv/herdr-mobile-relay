import { test, expect } from 'bun:test';
import { createConnection, createServer } from 'node:net';
import { mkdtemp, mkdir, rm, chmod, lstat, symlink, writeFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { tmpdir } from 'node:os';
import { once } from 'node:events';
import { fileURLToPath } from 'node:url';
import redactionCases from '../contracts/fixtures/pi_provenance_redaction.json';
import bridge, { createCatalog, normalizeCommands, startBridge, instanceIdentity, bridgeIdentity } from '../relay/pi-command-bridge/bridge.mjs';
import { herdrSocketFixture } from './fixtures/pi-herdr-socket.mjs';
import { nodeTestTimeout, spawnNode } from './fixtures/pi-node-process.mjs';

const sourceInfo = { path: '/fixture/extension.ts', source: 'npm:test', scope: 'user', origin: 'package' };
const entry = (name, source = 'extension', info = sourceInfo) => ({ name, source, sourceInfo: info, description: `${name} description`, handler: () => { throw new Error('must not execute'); }, body: 'secret prompt body' });
const identity = { instance: 'a'.repeat(64), pane: 'pane', session: 'session', pid: process.pid };
function query(path, target = identity, operation = 'catalog', challenge = 'b'.repeat(32)) {
  return new Promise((resolve, reject) => {
    const socket = createConnection(path);
    let response = '';
    socket.setTimeout(1500, () => socket.destroy(new Error('timeout')));
    socket.on('error', reject);
    socket.on('connect', () => socket.write(`${JSON.stringify({ ...target, operation, challenge })}\n`));
    socket.on('data', data => { response += data; });
    socket.on('end', () => { try { resolve(JSON.parse(response)); } catch { reject(new Error('empty or malformed response')); } });
  });
}

test('normalizes active invocation names, precedence, provenance, disabled skills, and limits', () => {
  const names = ['orchestrate', 'orchestrate-plan', 'orchestrate-implement', 'orchestrate-status', 'orchestrate-answer'];
  const result = normalizeCommands([
    ...names.map(name => entry(name)), entry('review:1'), entry('review:2'), entry('review:1', 'prompt'),
    entry('template', 'prompt', { ...sourceInfo, scope: 'project', source: 'local', origin: 'top-level' }),
    entry('skill:disabled', 'prompt'), entry('skill:enabled', 'prompt'),
    entry('skill:disabled', 'skill'), entry('skill:enabled', 'skill'),
  ], new Set(['skill:enabled']));
  expect(result.status).toBe('available');
  expect(result.commands.filter(c => c.command.startsWith('/orchestrate'))).toHaveLength(5);
  expect(result.commands.find(c => c.command === '/review:1').kind).toBe('extension');
  expect(result.commands.some(c => c.command === '/skill:disabled')).toBe(false);
  expect(result.commands.find(c => c.command === '/skill:enabled').kind).toBe('skill');
  expect(result.commands.find(c => c.command === '/template').provenance.scope).toBe('project');
  expect(JSON.stringify(result)).not.toContain('secret prompt body');
  expect(JSON.stringify(result)).not.toContain('handler');
  const huge = normalizeCommands(Array.from({ length: 5000 }, (_, i) => entry(`cmd-${i}`)), new Set());
  expect(huge.commands).toHaveLength(4096);
  expect(huge.truncated).toBe(true);
  expect(huge.status).toBe('available');
  expect(normalizeCommands([entry('bad name')], new Set()).status).toBe('partial');
});

test('socket queries current metadata, rejects identity mismatch and concurrent ownership, and cleans up', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-bridge-test-'));
  let commands = [entry('first')];
  const sessionFile = join(directory, 'session.jsonl');
  const close = await startBridge({ ...identity, sessionFile, directory, catalog: () => normalizeCommands(commands, new Set()) });
  const path = join(directory, `${process.pid}.sock`);
  try {
    expect((await lstat(path)).mode & 0o777).toBe(0o600);
    const anonymous = { ...identity, session: undefined };
    const discovered = await query(path, anonymous, 'identity');
    expect(discovered).toEqual({ ...identity, incarnation: discovered.incarnation, challenge: 'b'.repeat(32) });
    for (const patch of [{ instance: 'wrong' }, { pane: 'wrong' }, { pid: 0 }]) {
      await expect(query(path, { ...anonymous, ...patch }, 'identity')).rejects.toThrow();
    }
    await expect(query(path, anonymous, 'identity', 'bad')).rejects.toThrow();
    for (const operation of ['catalog', 'prompt_capability', 'send_prompt_unconfirmed']) {
      await expect(query(path, anonymous, operation)).rejects.toThrow();
    }
    const first = await query(path);
    commands = [entry('second')];
    const second = await query(path);
    expect(second.commands[0].command).toBe('/second');
    expect(second.revision).not.toBe(first.revision);
    expect(second.incarnation).toBe(first.incarnation);
    await expect(query(path, { ...identity, session: 'child' })).rejects.toThrow();
    expect((await query(path, { ...identity, session: sessionFile })).session).toBe(sessionFile);
    await expect(query(path, { ...identity, session: '/fixture/unrelated.jsonl' })).rejects.toThrow();
    await expect(query(path, { ...identity, pane: 'other' })).rejects.toThrow();
    await expect(startBridge({ ...identity, directory, catalog: () => ({}) })).rejects.toThrow();
    expect((await query(path)).commands[0].command).toBe('/second');
  } finally {
    await close(); await close();
    await expect(lstat(path)).rejects.toMatchObject({ code: 'ENOENT' });
    const again = await startBridge({ ...identity, directory, catalog: () => normalizeCommands([], new Set()) });
    await again();
    await expect(lstat(path)).rejects.toMatchObject({ code: 'ENOENT' });
    await rm(directory, { recursive: true, force: true });
  }
});

test('redacts authenticated package provenance before bridge serialization', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-redaction-'));
  const commands = redactionCases.map((fixture, i) => entry(`package-${i}`, 'extension', {
    ...sourceInfo, source: fixture.input, path: fixture.path || sourceInfo.path,
    ...(fixture.base_dir ? { baseDir: fixture.base_dir } : {}),
  }));
  const close = await startBridge({ ...identity, directory, catalog: () => normalizeCommands(commands, new Set()) });
  try {
    const result = await query(join(directory, `${process.pid}.sock`));
    expect(JSON.stringify(result)).not.toContain('REDACTION_');
    for (const [i, fixture] of redactionCases.entries()) {
      const provenance = result.commands.find(command => command.command === `/package-${i}`).provenance;
      expect(provenance.source).toBe(fixture.expected);
      if (fixture.expected_path) expect(provenance.path).toBe(fixture.expected_path);
      if (fixture.expected_base_dir) expect(provenance.base_dir).toBe(fixture.expected_base_dir);
    }
  } finally { await close(); await rm(directory, { recursive: true, force: true }); }
});

test('Node subprocess survives null and malformed request frames and serves a later valid request', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-node-'));
  const bridgeProcess = spawnNode(['--unhandled-rejections=strict', fileURLToPath(new URL('./fixtures/pi-bridge-server.mjs', import.meta.url)), identity.instance, identity.pane, identity.session, directory]);
  const { child, output } = bridgeProcess;
  try {
    await bridgeProcess.waitForStdout('ready\n');
    const path = join(directory, `${child.pid}.sock`);
    for (const frame of ['null', '[]', '"text"', '12', '{']) {
      await new Promise((resolve, reject) => {
        const socket = createConnection(path);
        socket.on('error', reject);
        socket.on('connect', () => socket.write(`${frame}\n`));
        socket.on('close', resolve);
      });
      expect(child.exitCode).toBeNull();
      expect((await query(path, { ...identity, pid: child.pid })).status).toBe('available');
    }
    expect(output.stderr).toBe('');
  } finally {
    await bridgeProcess.stop();
    await rm(directory, { recursive: true, force: true });
  }
}, nodeTestTimeout);

test('passes request signals and recovers metadata discovery without accumulating stalled autocomplete work', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-cancellation-'));
  let calls = 0;
  let stalledSignal;
  let settle;
  let provider = { getSuggestions: (_lines, _line, _column, options) => {
    expect(options.signal.aborted).toBe(false);
    calls++;
    if (calls === 1) {
      stalledSignal = options.signal;
      return new Promise(resolve => { settle = resolve; });
    }
    return { items: [{ value: '/skill:active' }] };
  } };
  const commands = [entry('active'), entry('skill:active', 'skill'), entry('skill:active', 'prompt')];
  const catalog = createCatalog(() => commands, () => provider);
  const close = await startBridge({ ...identity, directory, catalog });
  const path = join(directory, `${process.pid}.sock`);
  try {
    const started = Date.now();
    await expect(query(path)).rejects.toThrow();
    expect(Date.now() - started).toBeLessThan(1400);
    expect(stalledSignal.aborted).toBe(true);
    provider = { getSuggestions: (_lines, _line, _column, { signal }) => {
      expect(signal.aborted).toBe(false);
      calls++;
      return { items: [{ value: '/skill:active' }, { value: '/skill:active' }] };
    } };
    for (let i = 0; i < 4; i++) {
      const result = await query(path);
      expect(result.status).toBe('partial');
      expect(result.commands.map(command => command.command)).toEqual(['/active']);
    }
    expect(calls).toBe(1);
    const replacementCatalog = createCatalog(() => [entry('replacement-session')], () => provider);
    const replacement = await replacementCatalog(new AbortController().signal);
    expect(replacement.status).toBe('partial');
    expect(replacement.commands[0].command).toBe('/replacement-session');
    expect(calls).toBe(1);
    settle({ items: [] });
    await new Promise(resolve => setTimeout(resolve, 0));
    const recovered = await query(path);
    expect(recovered.status).toBe('available');
    expect(recovered.commands.find(command => command.command === '/skill:active').kind).toBe('skill');
    expect(calls).toBe(2);
  } finally { await close(); await rm(directory, { recursive: true, force: true }); }
});

test('aborts autocomplete when a client disconnects or the bridge shuts down', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-abort-'));
  let observed;
  let started;
  let begun = new Promise(resolve => { started = resolve; });
  const catalog = createCatalog(() => [entry('active')], () => ({ getSuggestions: (_lines, _line, _column, { signal }) => {
    observed = signal;
    started();
    return new Promise((_resolve, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true }));
  } }));
  const close = await startBridge({ ...identity, directory, catalog });
  const path = join(directory, `${process.pid}.sock`);
  const socket = createConnection(path);
  socket.on('error', () => {});
  try {
    await once(socket, 'connect');
    socket.write(`${JSON.stringify({ ...identity, operation: 'catalog', challenge: 'b'.repeat(32) })}\n`);
    await begun;
    socket.destroy();
    await new Promise(resolve => setTimeout(resolve, 20));
    expect(observed.aborted).toBe(true);
    begun = new Promise(resolve => { started = resolve; });
    const pending = query(path).catch(() => undefined);
    await begun;
    await close();
    await pending;
    expect(observed.aborted).toBe(true);
  } finally { socket.destroy(); await close(); await rm(directory, { recursive: true, force: true }); }
});

test('names one instance for a socket reached through symbolic links', async () => {
  const fixture = await mkdtemp(join(tmpdir(), 'pi-identity-'));
  const server = createServer();
  try {
    await mkdir(join(fixture, 'real', 'sub'), { recursive: true });
    await mkdir(join(fixture, 'elsewhere'));
    const socket = join(fixture, 'real', 'herdr.sock');
    await new Promise(resolve => server.listen(socket, resolve));
    await symlink('real', join(fixture, 'linked'));
    await symlink('herdr.sock', join(fixture, 'real', 'alias.sock'));
    await symlink('../real/sub', join(fixture, 'elsewhere', 'hop'));
    await symlink(socket, join(fixture, 'absolute.sock'));
    await symlink('loop.sock', join(fixture, 'loop.sock'));
    await symlink('missing.sock', join(fixture, 'dangling.sock'));
    await writeFile(join(fixture, 'file'), '');
    const expected = await instanceIdentity(socket);
    for (const path of [
      `${fixture}/linked/herdr.sock`, `${fixture}/real/alias.sock`,
      `${fixture}/elsewhere/hop/../herdr.sock`, `${fixture}/absolute.sock`,
      relative(process.cwd(), socket),
    ]) {
      expect(await instanceIdentity(path)).toBe(expected);
    }
    await expect(instanceIdentity(join(fixture, 'file'))).rejects.toThrow('Invalid Herdr socket');
    await expect(instanceIdentity(join(fixture, 'missing.sock'))).rejects.toMatchObject({ code: 'ENOENT' });
    await expect(instanceIdentity(join(fixture, 'dangling.sock'))).rejects.toMatchObject({ code: 'ENOENT' });
    await expect(instanceIdentity(join(fixture, 'loop.sock'))).rejects.toMatchObject({ code: 'ELOOP' });
    for (const path of [`${fixture}/file/../real/herdr.sock`, `${socket}/../herdr.sock`, `${socket}/`]) {
      await expect(instanceIdentity(path)).rejects.toMatchObject({ code: 'ENOTDIR' });
    }
  } finally {
    await new Promise(resolve => server.close(resolve));
    await rm(fixture, { recursive: true, force: true });
  }
});

test('selects complete terminal namespaces without mixing or falling back', () => {
  const herdr = { HERDR_PANE_ID: 'pane', HERDR_SOCKET_PATH: '/herdr.sock' };
  const hc = { HC_TERMINAL_ID: 't4', HC_TERMINAL_SOCKET: '/core.sock' };
  const coreIdentity = { pane: 't4', socketPath: '/core.sock' };
  const tuiIdentity = { pane: 'pane', socketPath: '/herdr.sock' };
  const rex = { REX_BLOCK: 'block:12345678-1234-abcd-abcd-123456789abc', REX_SERVER: 'unix:///tmp/Rex%20Server/s.sock' };
  expect(bridgeIdentity(rex)).toEqual({ pane: rex.REX_BLOCK, socketPath: '/tmp/Rex Server/s.sock' });
  expect(bridgeIdentity({ ...rex, REX_SERVER: 'unix:///tmp/link/../s.sock?q=1' })?.socketPath).toBe('/tmp/link/../s.sock');
  expect(bridgeIdentity({ ...rex, ...herdr })).toEqual(tuiIdentity);
  expect(bridgeIdentity({ ...rex, ...hc })).toEqual(coreIdentity);
  expect(bridgeIdentity({ ...rex, HERDR_SOCKET_PATH: '/herdr.sock' })).toBeNull();
  expect(bridgeIdentity({ ...rex, HC_TERMINAL_ID: 't4' })).toBeNull();
  for (const REX_BLOCK of ['', 'block:../x', rex.REX_BLOCK.toUpperCase()]) {
    expect(bridgeIdentity({ ...rex, REX_BLOCK })).toBeNull();
  }
  for (const REX_SERVER of ['', '/tmp/s.sock', 'https:///tmp/s.sock', 'unix://', 'unix:///%xz']) {
    expect(bridgeIdentity({ ...rex, REX_SERVER })).toBeNull();
  }
  expect(bridgeIdentity(hc)).toEqual(coreIdentity);
  expect(bridgeIdentity({ ...herdr, ...hc })).toEqual(coreIdentity);
  expect(bridgeIdentity({ ...herdr, HC_TERMINAL_ID: 't4' })).toBeNull();
  expect(bridgeIdentity({ ...herdr, HC_TERMINAL_SOCKET: '/core.sock' })).toBeNull();
  expect(bridgeIdentity({ ...herdr, ...hc, HC_TERMINAL_ID: '' })).toBeNull();
  expect(bridgeIdentity({ ...herdr, ...hc, HC_TERMINAL_SOCKET: '' })).toBeNull();
  expect(bridgeIdentity({ ...herdr, ...hc, HC_TERMINAL_ID: 'x'.repeat(161) })).toBeNull();
  expect(bridgeIdentity({ ...hc, HC_TERMINAL_ID: 'x'.repeat(160) })?.pane).toHaveLength(160);
  expect(bridgeIdentity({ ...herdr, HC_SESSION: 'cli', HC_SCOPE: 'scope' })).toEqual(tuiIdentity);
  expect(bridgeIdentity({ ...herdr, HC_TERMINAL_ID: '', HC_TERMINAL_SOCKET: '' })).toEqual(tuiIdentity);
  expect(bridgeIdentity(herdr)).toEqual(tuiIdentity);
});

test('session registration validates the HC socket and never falls back to HERDR', async () => {
  const herdr = await herdrSocketFixture();
  const core = await herdrSocketFixture();
  const fixture = await mkdtemp(join(tmpdir(), 'pi-core-'));
  const file = join(fixture, 'file');
  await writeFile(file, '');
  const keys = ['HC_TERMINAL_ID', 'HC_TERMINAL_SOCKET', 'HERDR_PANE_ID', 'HERDR_SOCKET_PATH'];
  const saved = keys.map(key => process.env[key]);
  const tty = process.stdin.isTTY;
  process.stdin.isTTY = true;
  process.env.HERDR_PANE_ID = 'stale';
  process.env.HERDR_SOCKET_PATH = herdr.path;
  const instance = await instanceIdentity(core.path);
  const directory = `/tmp/herdr-pi-${process.getuid()}-${instance.slice(0, 16)}`;
  try {
    for (const socketPath of [join(fixture, 'missing.sock'), file, core.path]) {
      process.env.HC_TERMINAL_ID = 't4';
      process.env.HC_TERMINAL_SOCKET = socketPath;
      const handlers = {};
      let registered = false;
      bridge({ on: (event, handler) => { handlers[event] = handler; }, getCommands: () => [] });
      const ctx = { mode: 'tui', isIdle: () => true,
        sessionManager: { getSessionId: () => 'session', getSessionFile: () => '/fixture/session.jsonl', getLeafId: () => null, getEntry: () => undefined },
        ui: { addAutocompleteProvider: () => { registered = true; } } };
      try {
        await handlers.session_start({}, ctx);
        expect(registered).toBe(socketPath === core.path);
        if (registered) {
          const response = await query(join(directory, `${process.pid}.sock`), { ...identity, instance, pane: 't4' });
          expect(response.pane).toBe('t4');
        }
      } finally { await handlers.session_shutdown(); }
    }
  } finally {
    process.stdin.isTTY = tty;
    keys.forEach((key, index) => { if (saved[index] === undefined) delete process.env[key]; else process.env[key] = saved[index]; });
    await herdr.close();
    await core.close();
    await rm(directory, { recursive: true, force: true });
    await rm(fixture, { recursive: true, force: true });
  }
});

test('rejects public runtime directories', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'pi-bridge-test-'));
  try {
    await chmod(directory, 0o755);
    await expect(startBridge({ ...identity, directory, catalog: () => ({}) })).rejects.toThrow('Unsafe');
  } finally { await rm(directory, { recursive: true, force: true }); }
});

test('session lifecycle waits for post-discovery autocomplete, isolates nested runtimes, reloads, and shuts down', async () => {
  const herdr = await herdrSocketFixture();
  const herdrPath = herdr.path;
  const instance = await instanceIdentity(herdrPath);
  const directory = `/tmp/herdr-pi-${process.getuid()}-${instance.slice(0, 16)}`;
  await mkdir(directory, { mode: 0o700 });
  const savedPane = process.env.HERDR_PANE_ID;
  const savedSocket = process.env.HERDR_SOCKET_PATH;
  const tty = process.stdin.isTTY;
  process.stdin.isTTY = true;
  process.env.HERDR_PANE_ID = 'pane';
  process.env.HERDR_SOCKET_PATH = herdrPath;
  let registered = [entry('loaded')];
  let factory;
  const provider = { getSuggestions: async () => ({ items: [{ value: '/skill:active' }] }) };
  const context = { mode: 'tui', isIdle: () => true, sessionManager: { getSessionId: () => 'session', getSessionFile: () => '/fixture/session.jsonl', getLeafId: () => null, getEntry: () => undefined }, ui: { addAutocompleteProvider: fn => { factory = fn; fn(provider); } } };
  const makeAPI = () => {
    const handlers = {};
    bridge({ on: (event, handler) => { handlers[event] = handler; }, getCommands: () => registered });
    return handlers;
  };
  let handlers = makeAPI();
  const target = { ...identity, instance };
  const path = join(directory, `${process.pid}.sock`);
  try {
    await handlers.session_start({}, context);
    expect((await query(path, target)).status).toBe('loading');
    handlers.resources_discover();
    registered.push(entry('skill:active', 'skill'), entry('skill:hidden', 'skill'));
    factory(provider);
    expect((await query(path, target)).commands.map(c => c.command)).toEqual(['/loaded', '/skill:active']);
    const child = makeAPI();
    await child.session_start({}, { ...context, sessionManager: { getSessionId: () => 'child', getSessionFile: () => '/fixture/child.jsonl' } });
    await child.session_shutdown();
    expect((await query(path, target)).status).toBe('available');
    await handlers.session_shutdown();
    await expect(query(path, target)).rejects.toThrow();
    handlers = makeAPI();
    await handlers.session_start({}, context);
    handlers.resources_discover();
    factory(provider);
    registered = [entry('reloaded')];
    expect((await query(path, target)).commands[0].command).toBe('/reloaded');
  } finally {
    await handlers.session_shutdown();
    process.stdin.isTTY = tty;
    if (savedPane === undefined) delete process.env.HERDR_PANE_ID; else process.env.HERDR_PANE_ID = savedPane;
    if (savedSocket === undefined) delete process.env.HERDR_SOCKET_PATH; else process.env.HERDR_SOCKET_PATH = savedSocket;
    await herdr.close();
    await rm(directory, { recursive: true, force: true });
  }
});
