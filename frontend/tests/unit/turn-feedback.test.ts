import { describe, expect, it } from 'vitest';
import { canStopTurn, promptSentMessage, stopTurnMessage } from '../../src/lib/turn-feedback';
import type { Agent } from '../../src/lib/types';

describe('core turn feedback', () => {
  const working = { status: 'working', raw_status: 'working' } as Agent;
  const capability = ['interrupt_turn'];
  it('only offers Stop turn to a controller of a working agent on a capable relay', () => {
    expect(canStopTurn(working, capability, 'controller')).toBe(true);
    expect(canStopTurn(working, capability, 'reader')).toBe(false);
    expect(canStopTurn(working, capability, undefined)).toBe(false);
    expect(canStopTurn(working, [], 'controller')).toBe(false);
    expect(canStopTurn({ ...working, raw_status: undefined }, capability, 'controller')).toBe(false);
    for (const status of ['idle', 'done', 'blocked']) {
      expect(canStopTurn({ ...working, status, raw_status: status }, capability, 'controller')).toBe(false);
    }
  });

  it('hides Stop turn when a pending idle probe still displays Working', () => {
    expect(canStopTurn({ ...working, raw_status: 'idle' }, capability, 'controller')).toBe(false);
  });

  it.each([
    ['stopped', 'Stopped'], ['exited', 'Codex exited'], ['still_working', 'Still working'],
    ['unknown', "Couldn't tell whether it stopped"], [undefined, "Couldn't tell whether it stopped"],
  ])('describes the interrupt outcome %s', (outcome, message) => {
    expect(stopTurnMessage(outcome, 'Codex')).toBe(message);
  });

  it('warns only when core knows the prompt did not start work', () => {
    expect(promptSentMessage(false, 'Codex', 'Prompt sent.'))
      .toBe("Sent, but Codex didn't start working. Check the terminal.");
    for (const started of [true, null, undefined]) {
      for (const fallback of ['Prompt sent.', 'Sent. Codex will read it during its current task.']) {
        expect(promptSentMessage(started, 'Codex', fallback)).toBe(fallback);
      }
    }
  });
});
