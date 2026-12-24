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
    "/api/pod.pictures/actions/upload": [
      { id: "p1", partBytes: 16, urls: ["http://files/1", "http://files/2"] },
    ],
    "http://files/1": [new Response()],
    "http://files/2": [new Response("", { status: 503 }), new Response()],
    "/api/pod.pictures/p1/actions/uploaded": [{}],
    [LINKS]: states.map((state) => ({ pictures: [{ id: "p1", ...state }] })),
  };
};
// The begin of a PNG with 3 × 2 pixels.
const head = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13];
const bytes = new Uint8Array([...head, 0x49, 0x48, 0x44, 0x52, 0, 0, 0, 3, 0, 0, 0, 2]);
const file = new File([bytes], "moon.png", { type: "image/png" });

it("uploads the parts, and one that failed again, without the session for the storage", async () => {
  accept({ status: "checking" }, { status: "ready", width: 9 });
  const told: string[] = [];
  const started = vi.fn();
  const uploading = uploadPicture("s1", file, { started, progress: (text) => told.push(text) });
  await vi.advanceTimersByTimeAsync(2000);
  expect(await uploading).toMatchObject({ id: "p1", width: 9 });
  expect(calls[0].input).toEqual({ storeId: "s1", name: "moon", bytes: 24, drawn: false });
  const sent = calls.filter((call) => call.url.startsWith("http://files/"));
  expect(sent.map((call) => call.url.at(-1))).toEqual(["1", "2", "2"]);
  expect(sent.map((call) => (call.init.body as Blob).size)).toEqual([16, 8, 8]);
  expect(sent.every((call) => call.init.method === "PUT" && !call.init.credentials)).toBe(true);
  expect(told).toEqual([
    "Uploading moon… 0%",
    "Uploading moon… 50%",
    "Uploading moon… 100%",
    "Checking the file…",
  ]);
  expect(started).toHaveBeenCalledWith(
    expect.objectContaining({ id: "p1", status: "checking", width: 3, height: 2 }),
  );
});

it("tells why a file was refused", async () => {
  accept({ status: "rejected", problem: "the image is animated" });
  const refused = expect(uploadPicture("s1", file)).rejects.toThrow(
    "“moon” cannot be used: the image is animated",
  );
  await vi.advanceTimersByTimeAsync(2000);
  await refused;
  accept();
  answers["http://files/1"] = [new Response("", { status: 403 })];
  answers["http://files/2"] = [new Response()];
  await expect(uploadPicture("s1", file)).rejects.toThrow("could not be uploaded");
  calls = [];
  await expect(uploadPicture("s1", new File(["png"], "moon.png"))).rejects.toThrow("Choose a PNG");
  expect(calls).toEqual([]);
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
