import type { Agent } from './types';

export function canStopTurn(agent: Agent, capabilities: readonly string[] | undefined, role: string | undefined) {
  return agent.raw_status === 'working' && role === 'controller' && !!capabilities?.includes('interrupt_turn');
}

export function stopTurnMessage(outcome: unknown, agentName: string): string {
  switch (outcome) {
    case 'stopped': return 'Stopped';
    case 'exited': return `${agentName} exited`;
    case 'still_working': return 'Still working';
    default: return "Couldn't tell whether it stopped";
  }
}

export function promptSentMessage(started: unknown, agentName: string, fallback: string): string {
  return started === false ? `Sent, but ${agentName} didn't start working. Check the terminal.` : fallback;
}
