// Every step with the whole document after it. Documents share what did not change.
export type Step<T> = { label: string; value: T };
export type History<T> = { steps: Step<T>[]; at: number };

const MAX_STEPS = 200;

export const startHistory = <T>(label: string, value: T): History<T> => ({
  steps: [{ label, value }],
  at: 0,
});

export const current = <T>(history: History<T>): T => history.steps[history.at].value;

// `merge` replaces the last step, for example while a key is held down.
export function push<T>(history: History<T>, label: string, value: T, merge = false): History<T> {
  const last = history.steps[history.at];
  const kept = merge && history.at > 0 && last.label === label ? history.at : history.at + 1;
  const steps = [...history.steps.slice(0, kept), { label, value }].slice(-MAX_STEPS);
  return { steps, at: steps.length - 1 };
}

export const go = <T>(history: History<T>, at: number): History<T> =>
  at >= 0 && at < history.steps.length ? { ...history, at } : history;
