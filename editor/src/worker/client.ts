import { t, vietnamese } from "../texts";
import { answer, type Answer, type Input, type Output, type Request, type TaskName } from "./tasks";

export type Helper = {
  run<N extends TaskName>(name: N, input: Input<N>, move?: Transferable[]): Promise<Output<N>>;
  /** Frees its memory. What it was doing fails. */
  stop(): void;
};

// Old browsers draw only in the page, so they do the work there.
const canHelp = () => typeof Worker !== "undefined" && typeof OffscreenCanvas !== "undefined";

/** Does work beside the page, so that it keeps answering. */
export function newHelper(): Helper {
  const waiting = new Map<number, (answer: Answer) => void>();
  let count = 0;
  let worker: Worker | undefined;
  const fail = () => {
    const error = t("The browser stopped this work. Perhaps its memory is full. Try again.");
    for (const [id, tell] of waiting) tell({ id, error });
  };
  if (canHelp()) {
    worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
    worker.addEventListener("message", ({ data }: MessageEvent<Answer>) =>
      waiting.get(data.id)?.(data),
    );
    worker.addEventListener("error", fail);
    worker.addEventListener("messageerror", fail);
  }
  return {
    async run(name, input, move = []) {
      const id = ++count;
      const request: Request = { id, name, input, language: vietnamese.peek() ? "vi" : "en" };
      const { output, error } = worker
        ? await new Promise<Answer>((resolve) => {
            waiting.set(id, resolve);
            worker.postMessage(request, move);
          }).finally(() => waiting.delete(id))
        : await answer(request);
      if (error !== undefined) throw new Error(error);
      return output as Output<typeof name>;
    },
    stop() {
      worker?.terminate();
      fail();
    },
  };
}

/** One piece of work. Its worker ends after it, and gives its memory back. */
export async function help<N extends TaskName>(
  name: N,
  input: Input<N>,
  move?: Transferable[],
): Promise<Output<N>> {
  const helper = newHelper();
  try {
    return await helper.run(name, input, move);
  } finally {
    helper.stop();
  }
}
