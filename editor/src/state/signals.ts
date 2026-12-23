import { computed, effect, signal, untracked, type Signal } from "@preact/signals-react";

/** A value that is made anew when its source changes, and that can be set in between. */
export type Linked<T> = { value: T };

export function linked<S, T>(
  source: () => S,
  start: (source: S, previous: T | undefined) => T,
): Linked<T> {
  const from = computed(source);
  let last: Signal<T> | undefined;
  const box = computed(() => {
    const value = from.value;
    last = signal(untracked(() => start(value, last?.peek())));
    return last;
  });
  return {
    get value() {
      return box.value.value;
    },
    set value(value: T) {
      box.peek().value = value;
    },
  };
}

type Loaded<T> = { value?: T; error?: Error };

/** Something that is loaded again whenever what it depends on changes. */
export class Loader<P, T> {
  private readonly params;
  private readonly load;
  private readonly state = signal<Loaded<T>>({});
  private run = 0;

  /** Without parameters nothing is loaded. */
  constructor(params: () => P | undefined, load: (params: P) => Promise<T>) {
    this.params = computed(params);
    this.load = load;
  }

  get value() {
    return this.state.value.value;
  }
  get error() {
    return this.state.value.error;
  }

  /** Returns what stops it. */
  start(): () => void {
    const stop = effect(() => {
      // Read here, so that the effect depends on it.
      void this.params.value;
      untracked(() => this.reload());
    });
    return () => {
      stop();
      this.run++;
    };
  }

  reload() {
    const run = ++this.run;
    const params = this.params.peek();
    this.state.value = {};
    if (params === undefined) return;
    this.load(params).then(
      (value) => {
        if (run === this.run) this.state.value = { value };
      },
      (error: unknown) => {
        if (run === this.run) this.state.value = { error: asError(error) };
      },
    );
  }
}

export const asError = (error: unknown) =>
  error instanceof Error ? error : new Error(String(error));

export const messageOf = (error: unknown) => asError(error).message;
