import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StoreHome } from "./StoreHome";
import { uploadPicture } from "./pictures";
import { ChangedElsewhereError } from "../state/home";

type Call = { url: string; init: RequestInit; input: Record<string, unknown> };
let calls: Call[];
let answers: Record<string, unknown[]>;

beforeEach(() => {
  calls = [];
  answers = {};
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const input = typeof init.body === "string" ? JSON.parse(init.body).input : {};
    calls.push({ url, init, input });
    const next = answers[url]?.shift();
    if (next === undefined) throw new TypeError("no answer for " + url);
    if (next instanceof Response) return next;
    return Response.json({ data: next });
  });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const LINKS = "/api/pod.pictures/actions/links";
const accept = (...states: object[]) => {
  answers = {
    "/api/pod.pictures/actions/upload": [{ id: "p1", url: "http://files/put" }],
    "http://files/put": [new Response()],
    "/api/pod.pictures/p1/actions/uploaded": [{}],
    [LINKS]: states.map((state) => ({ pictures: [{ id: "p1", ...state }] })),
  };
};
const file = new File(["png"], "moon.png", { type: "image/png" });

it("uploads a file and waits for its check, without the session for the storage", async () => {
  accept({ status: "checking" }, { status: "ready", width: 9 });
  const uploading = uploadPicture("s1", file);
  await vi.advanceTimersByTimeAsync(1000);
  expect(await uploading).toMatchObject({ id: "p1", width: 9 });
  expect(calls[0].input).toEqual({ storeId: "s1", name: "moon", bytes: 3, drawn: false });
  expect(calls[1]).toMatchObject({
    url: "http://files/put",
    init: { method: "PUT", body: file, headers: { "Content-Type": "image/png" } },
  });
  expect(calls[1].init.credentials).toBeUndefined();
});

it("tells why a file was refused", async () => {
  accept({ status: "rejected", problem: "the image is animated" });
  await expect(uploadPicture("s1", file)).rejects.toThrow(
    "“moon” cannot be used: the image is animated",
  );
  accept();
  answers["http://files/put"] = [new Response("", { status: 403 })];
  await expect(uploadPicture("s1", file)).rejects.toThrow("could not be uploaded");
});

it("saves on top of what it loaded or saved last", async () => {
  const save = "/api/pod.designs/actions/save";
  const conflict = Response.json(
    { error: { code: "version_conflict", message: "changed" } },
    { status: 409 },
  );
  answers = {
    [save]: [{ id: "d1", version: 1 }, { id: "d1", version: 2 }, conflict],
    "/api/pod.designs/d1/actions/publish": [{ revisionId: "r1", version: 3 }],
  };
  const home = new StoreHome("product-1");
  const work = { templateId: "tee", document: { version: 1 as const, places: {} } };
  await home.save(work);
  await home.save(work);
  expect(await home.publish({ front: "p2" })).toBe("r1");
  await expect(home.save(work)).rejects.toBeInstanceOf(ChangedElsewhereError);
  expect(calls.map((call) => call.input.version)).toEqual([0, 1, 2, 3]);
  expect(calls[2].input.drawn).toEqual({ front: "p2" });
});
