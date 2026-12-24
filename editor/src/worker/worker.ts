import { setLanguage } from "../texts";
import { loadKernels } from "./kernels";
import { answer, type Request } from "./tasks";

const ready = loadKernels();

self.addEventListener("message", async ({ data }: MessageEvent<Request>) => {
  setLanguage(data.language);
  await ready;
  self.postMessage(await answer(data));
});
