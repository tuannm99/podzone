import { setLanguage } from "../texts";
import { answer, type Request } from "./tasks";

self.addEventListener("message", async ({ data }: MessageEvent<Request>) => {
  setLanguage(data.language);
  self.postMessage(await answer(data));
});
