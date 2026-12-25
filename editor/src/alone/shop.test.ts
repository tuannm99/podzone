import { beforeEach, expect, test } from "vitest";
import { emptyDocument, imageLayer, withPlace } from "../core/document";
import { TEE } from "../testing";
import { Shop } from "./shop";

let kept: Map<string, unknown>;
let failing: boolean;
const open = () => {
  let last: Promise<unknown> = Promise.resolve();
  return new Shop({
    files: {
      get: async <T>(key: string) => structuredClone(kept.get(key)) as T | undefined,
      put: async (key, value) => void kept.set(key, structuredClone(value)),
      remove: async (key) => void kept.delete(key),
    },
    blanks: async () => [{ ...TEE, photoUrl: "" }],
    blank: async () => TEE,
    small: async (file) => file,
    draw: async () => {
      if (failing) throw new Error("no ink");
      return new Blob(["drawn"]);
    },
    link: () => "blob:it",
    alone: (work) => {
      const result = last.then(work);
      last = result.catch(() => undefined);
      return result;
    },
  });
};

let shop: Shop;
const call = async (method: string, path: string, body?: object) => {
  const url = new URL(path, "http://localhost");
  const answer = await shop.answer(method, url, body && JSON.stringify(body));
  return { status: answer!.status, body: await answer!.json() };
};
const act = (path: string, input: object = {}) => call("POST", `/api/${path}`, { input });

beforeEach(() => {
  kept = new Map();
  failing = false;
  shop = open();
});

const head = new DataView(new ArrayBuffer(24));
[0x89504e47, 0x0d0a1a0a, 13, 0x49484452, 640, 480].forEach((value, index) =>
  head.setUint32(index * 4, value),
);

async function upload(name = "cat"): Promise<string> {
  const { data } = (
    await act("pod.pictures/actions/upload", { storeId: "alone", name, bytes: 24, drawn: false })
  ).body;
  await shop.answer("PUT", new URL(data.urls[0], "http://localhost"), new Blob([head.buffer]));
  await act(`pod.pictures/${data.id}/actions/uploaded`);
  return data.id;
}

const save = (picture: string, version = 0) => {
  const box = { x: 10, y: 10, width: 20, height: 20, rotation: 0 };
  const layers = [imageLayer(picture, "cat", box)];
  const document = withPlace(emptyDocument, "front", { layers, guides: [] });
  const work = { productId: TEE.id, templateId: TEE.id, document, version };
  return act("pod.designs/actions/save", work);
};

test("a picture is uploaded, found and deleted", async () => {
  const id = await upload("Black cat");
  const { pictures } = (await act("pod.pictures/actions/links", { ids: [id, "gone"] })).body.data;
  expect(pictures).toMatchObject([{ id, status: "ready", width: 640, originalUrl: "blob:it" }]);

  const list = "/api/pod.pictures?storeId=alone&status=ready&drawn=false&withTotal=true";
  expect((await call("GET", `${list}&search=CAT`)).body.page.total).toBe(1);
  expect((await call("GET", `${list}&search=dog`)).body.page.total).toBe(0);

  await save(id);
  expect((await act(`pod.pictures/${id}/actions/remove`)).status).toBe(409);
  const other = await upload();
  expect((await act(`pod.pictures/${other}/actions/remove`)).status).toBe(200);
  expect(kept.has(other)).toBe(false);
});

test("a design that somebody else saved is refused", async () => {
  const picture = await upload();
  expect((await save(picture)).body.data.version).toBe(1);
  expect((await save(picture, 1)).body.data.version).toBe(2);
  const late = await save(picture, 1);
  expect(late.status).toBe(409);
  expect(late.body.error.code).toBe("version_conflict");
});

test("images are made, approved, and there after a reload", async () => {
  await save(await upload());
  const [design] = (await call("GET", `/api/pod.designs?productId=${TEE.id}`)).body.data;
  const publish = { version: 1, drawn: {} };
  const { revisionId } = (await act(`pod.designs/${design.id}/actions/publish`, publish)).body.data;
  const revision = `pod.revisions/${revisionId}/actions`;
  expect((await act(`${revision}/approve`)).status).toBe(409);

  const colors = (await call("GET", `/api/pod.variants?productId=${TEE.id}`)).body.data.map(
    (variant: { data: { color: string } }) => variant.data.color,
  );
  failing = true;
  const asked = (await act(`${revision}/render`, { colors, views: [] })).body.data.asked;
  expect(asked).toBe(colors.length + 1);
  const images = async () => (await act(`${revision}/images`)).body.data;
  await expect.poll(async () => (await images()).images[0].problem).toBe("no ink");
  await expect
    .poll(async () =>
      (await images()).images.every((image: { status: string }) => image.status === "failed"),
    )
    .toBe(true);

  failing = false;
  expect((await act(`${revision}/render`, { colors, views: [] })).body.data.asked).toBe(asked);
  await expect.poll(async () => (await images()).needs).toEqual([]);
  expect((await act(`${revision}/approve`)).status).toBe(200);

  shop = open();
  const approved = `/api/pod.revisions?productId=${TEE.id}&status=approved`;
  expect((await call("GET", approved)).body.data).toHaveLength(1);
  expect((await images()).images[0].url).toBe("blob:it");
});

test("what it does not know goes to the server", async () => {
  const url = new URL("http://localhost/public/product-templates");
  expect(await shop.answer("GET", url)).toBeUndefined();
  expect((await call("GET", "/api/pod.orders")).status).toBe(404);
});
