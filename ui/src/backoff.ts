// Reconnect / retry backoff (spec R11): 1, 2, 4, 8, 16, 30, 30... seconds.
// attempt is 0-based: nextDelay(0) is the delay after the first failure.
const STEPS = [1, 2, 4, 8, 16, 30];

export function nextDelay(attempt: number): number {
  const i = Number.isFinite(attempt) ? Math.max(0, Math.floor(attempt)) : 0;
  return STEPS[Math.min(i, STEPS.length - 1)];
}
