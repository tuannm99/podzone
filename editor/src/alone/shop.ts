import type { TemplateSummary } from "../core/template";
import { placeOf, visibleArt, type DesignDocument } from "../core/document";
import type { Blank } from "../state/home";
import { pngSize } from "../state/pngSize";
import type { MadeImage, Revision } from "../store/RevisionImages";
import type { Files } from "./files";

/**
 * A store in this browser, for `pnpm dev:alone`. It answers the calls of `src/store` and `src/guest` as podzone
 * does. A change to a route in `internal/podzone/media` that the editor uses has to be made here too.
 */

export const STORE = "alone";
const UPLOADS = "/alone-uploads/";
const PART_BYTES = 8 * 1024 * 1024;

type Stored<T> = { id: string; version: number; createdAt: string; data: T };
type Product = {
  title: string;
  storeId: string;
  productType: string;
  currency: string;
  colors: string[];
};
type Design = {
  productId: string;
  templateId: string;
  document: DesignDocument;
  revisionId: string | null;
};
export type MadeRevision = Revision & {
  productId: string;
  document: DesignDocument;
  drawn: Record<string, string>;
};
type Uploaded = {
  storeId: string;
  name: string;
  bytes: number;
  drawn: boolean;
  status: "uploading" | "ready" | "rejected";
  problem: string;
  width: number;
  height: number;
};
export type Image = Pick<MadeImage, "kind" | "side" | "view" | "color" | "status" | "problem"> & {
  revisionId: string;
};
type Tables = {
  products: Stored<Product>[];
  designs: Stored<Design>[];
  revisions: Stored<MadeRevision>[];
  pictures: Stored<Uploaded>[];
  images: Stored<Image>[];
};

/** What the browser does and the tests do not. */
export type Tools = {
  files: Files;
  blanks(): Promise<TemplateSummary[]>;
  blank(id: string): Promise<Blank>;
  /** A small copy of a picture. */
  small(file: Blob): Promise<Blob>;
  draw(image: Image, revision: MadeRevision, blank: Blank): Promise<Blob>;
  link(file: Blob): string;
  /** One after the other, over all windows. */
  alone<T>(work: () => Promise<T>): Promise<T>;
};

class Refusal extends Error {
  readonly status: number;
  readonly code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}
const notFound = () => new Refusal(404, "not_found", "The record does not exist.");
const conflict = () =>
  new Refusal(409, "version_conflict", "The design was changed in another window.");

function find<T>(records: Stored<T>[], id: string): Stored<T> {
  const record = records.find((one) => one.id === id);
  if (!record) throw notFound();
  return record;
}

const stored = <T>(data: T, id: string = crypto.randomUUID()): Stored<T> => ({
  id,
  version: 1,
  createdAt: new Date().toISOString(),
  data,
});

export class Shop {
  private readonly tools: Tools;
  private readonly parts = new Map<string, Blob[]>();
  private readonly links = new Map<string, string>();
  private drawing = false;

  constructor(tools: Tools) {
    this.tools = tools;
  }

  /** Undefined for what this store does not know, such as a photo of a blank product. */
  async answer(method: string, url: URL, body?: BodyInit | null): Promise<Response | undefined> {
    const { pathname } = url;
    if (pathname.startsWith(UPLOADS)) {
      const [id, at] = pathname.slice(UPLOADS.length).split("/");
      const parts = this.parts.get(id) ?? [];
      parts[Number(at)] = body as Blob;
      this.parts.set(id, parts);
      return new Response();
    }
    if (!/^\/(api|auth|me|metadata|preferences)(\/|$)/.test(pathname)) return undefined;
    try {
      const input = typeof body === "string" ? (JSON.parse(body) as Record<string, unknown>) : {};
      return Response.json(await this.route(method, url, input));
    } catch (error) {
      const { status, code } = error instanceof Refusal ? error : { status: 500, code: "internal" };
      const { message } = error as Error;
      return Response.json({ error: { code, message } }, { status });
    }
  }

  private async route(method: string, url: URL, body: Record<string, unknown>): Promise<object> {
    const { pathname, searchParams } = url;
    if (pathname === "/auth/me") {
      const user = {
        userId: "alone",
        tenantId: "alone",
        email: "alone@localhost",
        roles: ["admin"],
      };
      return { data: user };
    }
    if (pathname === "/preferences") {
      const locale = navigator.language.startsWith("vi") ? "vi" : "en";
      return { data: { locale, chosen: false } };
    }
    const [, , entity, ...rest] = pathname.split("/").map(decodeURIComponent);
    const table = entity?.replace("pod.", "") ?? "";
    if (rest.includes("actions")) {
      const id = rest[0] === "actions" ? "" : rest[0];
      const action = this.actions[`${table}.${rest.at(-1)}`];
      if (!action) throw notFound();
      return {
        data: await this.change((tables) => action(tables, id, (body.input ?? {}) as never)),
      };
    }
    return this.change(async (tables) => {
      if (method === "POST" && table === "products") {
        const product = stored({ colors: [], ...(body.data as Omit<Product, "colors">) });
        tables.products.push(product);
        return { data: record(product, entity) };
      }
      const records = listOf(tables, table);
      if (method !== "GET" || !records) throw notFound();
      if (rest[0]) return { data: record(find(records, rest[0]), entity) };
      return page(records, entity, searchParams);
    });
  }

  // ---- The records.

  private change<T>(work: (tables: Tables) => Promise<T> | T): Promise<T> {
    const { files, alone } = this.tools;
    return alone(async () => {
      const tables = (await files.get<Tables>("tables")) ?? (await this.first());
      const before = JSON.stringify(tables);
      const result = await work(tables);
      if (JSON.stringify(tables) !== before) await files.put("tables", tables);
      return result;
    });
  }

  /** One product for each blank one, with the same id, so that its address stays. */
  private async first(): Promise<Tables> {
    const tables = {
      products: (await this.tools.blanks()).map(({ id, name, productType, colors }) =>
        stored(
          {
            title: `My ${name}`,
            storeId: STORE,
            productType,
            currency: "USD",
            colors: colors.slice(0, 2).map((color) => color.name),
          },
          id,
        ),
      ),
      designs: [],
      revisions: [],
      pictures: [],
      images: [],
    };
    await this.tools.files.put("tables", tables);
    return tables;
  }

  private async linkTo(key: string): Promise<string> {
    const known = this.links.get(key);
    if (known) return known;
    const file = await this.tools.files.get<Blob>(key);
    if (!file) return "";
    const link = this.tools.link(file);
    this.links.set(key, link);
    return link;
  }

  // ---- The actions, as `<table>.<action>`.

  private readonly actions: Record<
    string,
    (tables: Tables, id: string, input: never) => Promise<object> | object
  > = {
    "designs.save": (
      { designs },
      _,
      input: Pick<Design, "productId" | "templateId" | "document"> & { version: number },
    ) => {
      const { version, ...work } = input;
      const old = designs.find((design) => design.data.productId === work.productId);
      if ((old?.version ?? 0) !== version) throw conflict();
      if (old) {
        old.data = { ...old.data, ...work };
        return { id: old.id, version: ++old.version };
      }
      const made = stored<Design>({ ...work, revisionId: null });
      designs.push(made);
      return { id: made.id, version: made.version };
    },

    "designs.publish": (
      { designs, revisions },
      id,
      input: { version: number; drawn: Record<string, string> },
    ) => {
      const design = find(designs, id);
      if (design.version !== input.version) throw conflict();
      const { productId, templateId, document } = design.data;
      const { drawn } = input;
      const revision = stored<MadeRevision>({
        productId,
        templateId,
        document,
        drawn,
        status: "made",
      });
      revisions.push(revision);
      design.data = { ...design.data, revisionId: revision.id };
      return { revisionId: revision.id, version: ++design.version };
    },

    "pictures.upload": (
      { pictures },
      _,
      input: Pick<Uploaded, "storeId" | "name" | "bytes" | "drawn">,
    ) => {
      const picture = stored<Uploaded>({
        ...input,
        status: "uploading",
        problem: "",
        width: 0,
        height: 0,
      });
      pictures.push(picture);
      const urls = Array.from(
        { length: Math.max(1, Math.ceil(input.bytes / PART_BYTES)) },
        (_, at) => `${UPLOADS}${picture.id}/${at}`,
      );
      return { id: picture.id, partBytes: PART_BYTES, urls };
    },

    "pictures.uploaded": async ({ pictures }, id) => {
      const picture = find(pictures, id);
      const file = new Blob(this.parts.get(id) ?? [], { type: "image/png" });
      this.parts.delete(id);
      const size = await pngSize(file);
      if (!size || file.size !== picture.data.bytes) {
        picture.data = { ...picture.data, status: "rejected", problem: "the file is not a PNG" };
        return {};
      }
      await this.tools.files.put(id, file);
      await this.tools.files.put(`${id}-small`, await this.tools.small(file));
      picture.data = { ...picture.data, status: "ready", ...size };
      return {};
    },

    "pictures.links": async ({ pictures }, _, input: { ids: string[] }) => {
      const found = pictures.filter((picture) => input.ids.includes(picture.id));
      return {
        pictures: await Promise.all(
          found.map(async ({ id, data: { name, status, problem, width, height } }) => ({
            id,
            name,
            status,
            problem,
            width,
            height,
            previewUrl: await this.linkTo(`${id}-small`),
            originalUrl: await this.linkTo(id),
            workUrl: "",
          })),
        ),
      };
    },

    "pictures.space": ({ pictures }) => ({
      usedBytes: pictures.reduce((sum, { data }) => sum + (data.drawn ? 0 : data.bytes), 0),
      maxBytes: 20 * 2 ** 30,
    }),

    "pictures.remove": async (tables, id) => {
      find(tables.pictures, id);
      const using = [...tables.designs, ...tables.revisions];
      if (using.some(({ data }) => JSON.stringify(data).includes(id))) {
        throw new Refusal(409, "rule_refused", "A design uses this picture.");
      }
      tables.pictures = tables.pictures.filter((picture) => picture.id !== id);
      await this.tools.files.remove(id);
      await this.tools.files.remove(`${id}-small`);
      return {};
    },

    "revisions.render": async (
      { revisions, images },
      id,
      input: { colors: string[]; views: string[] },
    ) => {
      const { data } = find(revisions, id);
      const blank = await this.tools.blank(data.templateId);
      const sides = printed(blank, data.document);
      const views = [...new Set([...sides.map((side) => side.view), ...input.views])];
      const plain = { revisionId: id, side: "", view: "", color: "", status: "queued" as const };
      const wanted: Image[] = [
        ...views.flatMap((view) =>
          input.colors.map((color): Image => ({ ...plain, kind: "mockup", view, color })),
        ),
        ...sides.map((side): Image => ({ ...plain, kind: "print", side: side.name })),
      ];
      const nameOf = (image: Image) => [image.kind, image.side, image.view, image.color].join();
      const own = images.filter((image) => image.data.revisionId === id);
      let asked = 0;
      for (const image of wanted) {
        const old = own.find((one) => nameOf(one.data) === nameOf(image));
        if (old && old.data.status !== "failed") continue;
        asked++;
        if (old) old.data = image;
        else images.push(stored(image));
      }
      this.startDrawing();
      return { asked };
    },

    "revisions.images": async (tables, id) => {
      // Goes on after a reload.
      this.startDrawing();
      const { data } = find(tables.revisions, id);
      const own = tables.images.filter((image) => image.data.revisionId === id);
      return {
        images: await Promise.all(
          own.map(async (image) => {
            const url = image.data.status === "done" ? await this.linkTo(image.id) : "";
            return { id: image.id, ...image.data, url, downloadUrl: url };
          }),
        ),
        needs: await this.needs(tables, data, own),
      };
    },

    "revisions.approve": async (tables, id) => {
      const { data } = find(tables.revisions, id);
      const own = tables.images.filter((image) => image.data.revisionId === id);
      if ((await this.needs(tables, data, own)).length > 0) {
        throw new Refusal(409, "rule_refused", "The images are not ready.");
      }
      for (const revision of tables.revisions) {
        if (revision.data.productId !== data.productId) continue;
        if (revision.id === id) revision.data.status = "approved";
        else if (revision.data.status === "approved") revision.data.status = "replaced";
      }
      return { status: "approved" };
    },
  };

  /** As `Problems` in internal/podzone/domain/design/image.go. */
  private async needs({ products }: Tables, revision: MadeRevision, images: Stored<Image>[]) {
    const blank = await this.tools.blank(revision.templateId);
    const { colors } = find(products, revision.productId).data;
    const sides = printed(blank, revision.document);
    const has = (kind: string, wanted: Partial<Image>) =>
      images.find(
        ({ data }) =>
          data.kind === kind &&
          Object.entries(wanted).every(([key, value]) => data[key as keyof Image] === value),
      )?.data.status;
    const known = colors.filter((color) => blank.colors.some(({ name }) => name === color));
    const unknown = colors.filter((color) => !known.includes(color));
    return [
      ...(unknown.length > 0 ? [{ code: "colors", detail: unknown.join(", ") }] : []),
      ...sides
        .filter((side) => has("print", { side: side.name }) !== "done")
        .map((side) => ({ code: "print", detail: side.name })),
      ...blank.views.flatMap(({ name: view }) => {
        const needed = sides.some((side) => side.view === view);
        const missing = known.filter((color) => {
          const status = has("mockup", { view, color });
          return status ? status !== "done" : needed;
        });
        return missing.length > 0 ? [{ code: "mockup", detail: missing.join(", ") }] : [];
      }),
    ];
  }

  // The server does this in a job.
  private startDrawing() {
    if (this.drawing) return;
    this.drawing = true;
    void this.drawAll().finally(() => (this.drawing = false));
  }

  private async drawAll() {
    for (;;) {
      const next = await this.change(({ images, revisions }) => {
        const image = images.find((one) => one.data.status === "queued");
        return image && { image, revision: find(revisions, image.data.revisionId).data };
      });
      if (!next) return;
      const { image, revision } = next;
      let [status, problem]: [Image["status"], string] = ["done", ""];
      try {
        const blank = await this.tools.blank(revision.templateId);
        const file = await this.tools.draw(image.data, revision, blank);
        this.links.delete(image.id);
        await this.tools.files.put(image.id, file);
      } catch (error) {
        [status, problem] = ["failed", (error as Error).message];
      }
      await this.change(({ images }) => {
        const kept = find(images, image.id);
        kept.data = { ...kept.data, status, problem };
      });
    }
  }
}

/** The sides that have something to print. */
const printed = (blank: Blank, document: DesignDocument) =>
  blank.sides.filter((side) => visibleArt(placeOf(document, side.name).layers).length > 0);

function listOf(tables: Tables, name: string): Stored<object>[] | undefined {
  if (name === "stores") {
    return [{ ...stored({ name: "My store", status: "active" }, STORE), createdAt: "" }];
  }
  if (name === "variants") {
    return tables.products.flatMap(({ id, data }) =>
      data.colors.map((color) =>
        stored({ productId: id, color, status: "active" }, `${id}-${color}`),
      ),
    );
  }
  return name in tables ? tables[name as keyof Tables] : undefined;
}

const capabilities = { canUpdate: true, canDelete: true, transitions: [], writableFields: [] };
const record = (one: Stored<object>, entity: string) => ({
  ...one,
  entity,
  code: null,
  status: (one.data as { status?: string }).status ?? null,
  updatedAt: one.createdAt,
  capabilities,
});

/** A list with equal filters, a search by name, and the newest first when asked for. */
function page(records: Stored<object>[], entity: string, query: URLSearchParams) {
  const search = (query.get("search") ?? "").toLowerCase();
  const options = ["search", "sort", "limit", "offset", "cursor", "withTotal", "jql", "expand"];
  const filters = [...query].filter(([key]) => !options.includes(key));
  const found = records.filter(({ data }) => {
    const values = data as Record<string, unknown>;
    return (
      filters.every(([key, value]) => String(values[key]) === value) &&
      (!search ||
        String(values.name ?? "")
          .toLowerCase()
          .includes(search))
    );
  });
  // Records are kept in the order in which they were made.
  if (query.get("sort") === "-createdAt") found.reverse();
  const offset = Number(query.get("offset") ?? 0);
  const limit = Number(query.get("limit") ?? 30);
  return {
    data: found.slice(offset, offset + limit).map((one) => record(one, entity)),
    page: { limit, offset, total: found.length },
  };
}
