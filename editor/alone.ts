import { createReadStream, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { crc32, deflateSync, inflateSync } from "node:zlib";
import type { Plugin } from "vite";
import type { Template, TemplateSummary, TemplateView } from "./src/core/template.ts";

/** `pnpm dev:alone`: the editor without a server. The blank products come from their folders, and `src/alone` has a store. */

const BLANKS = "/public/product-templates";
const FILES = "/alone/";
const SIZE = 2000; // MockupSize in internal/podzone/media/templates.

type Manifest = Omit<Template, "id"> & { key: string };

/** What the server answers for each folder, with links to `FILES`. A mask gets `?alpha`. */
export function readBlanks(folder: string): Template[] {
  return readdirSync(folder, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map(({ name: id }) => {
      const file = path.join(folder, id, "manifest.json");
      const manifest = JSON.parse(readFileSync(file, "utf8")) as Manifest;
      const link = (name: string) => `${FILES}${id}/${name}`;
      const views = manifest.views.map((view): TemplateView => {
        const bases = Object.entries(view.bases ?? {});
        return {
          ...view,
          width: SIZE,
          height: SIZE,
          base: link(view.base),
          bases: Object.fromEntries(bases.map(([color, name]) => [color, link(name)])),
          mask: link(view.mask) + "?alpha",
          shading: link(view.shading),
          surfaces: view.surfaces.map((surface) => ({
            ...surface,
            mask: link(surface.mask) + "?alpha",
            displacement: link(surface.displacement),
          })),
        };
      });
      return { ...manifest, id, views };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
}

const summary = ({ id, name, productType, sides, colors, views }: Template): TemplateSummary => {
  const first = views.find((view) => view.name === sides[0]?.view);
  return { id, name, productType, sides, colors, photoUrl: first?.base ?? "" };
};

function chunk(kind: string, body: Buffer): Buffer {
  const named = Buffer.concat([Buffer.from(kind, "latin1"), body]);
  const out = Buffer.alloc(named.length + 8);
  out.writeUInt32BE(body.length);
  named.copy(out, 4);
  out.writeUInt32BE(crc32(named), named.length + 4);
  return out;
}

/** Makes white opaque and black transparent, as the server does with a mask that it takes in. */
export function alphaFromGray(png: Buffer): Buffer {
  const header = png.subarray(16, 29);
  const [width, height] = [header.readUInt32BE(0), header.readUInt32BE(4)];
  if (header.subarray(8).toString("hex") !== "0800000000") {
    throw new Error("A mask has to be a PNG with 8 bits of gray.");
  }
  const packed: Buffer[] = [];
  for (let at = 8; at < png.length;) {
    const length = png.readUInt32BE(at);
    if (png.toString("latin1", at + 4, at + 8) === "IDAT") {
      packed.push(png.subarray(at + 8, at + 8 + length));
    }
    at += length + 12;
  }
  const rows = inflateSync(Buffer.concat(packed));
  const out = Buffer.alloc((2 * width + 1) * height);
  let above = new Uint8Array(width);
  for (let y = 0; y < height; y++) {
    const start = y * (width + 1);
    const filter = rows[start]!;
    const row = new Uint8Array(rows.buffer, rows.byteOffset + start + 1, width);
    for (let x = 0; x < width; x++) {
      const [left, up, corner] = [row[x - 1] ?? 0, above[x]!, above[x - 1] ?? 0];
      row[x]! += [0, left, up, (left + up) >> 1, filter === 4 ? paeth(left, up, corner) : 0][
        filter
      ]!;
      const to = y * (2 * width + 1) + 1 + 2 * x;
      out[to] = 255;
      out[to + 1] = row[x]!;
    }
    above = row;
  }
  const size = Buffer.from(header);
  size[9] = 4; // Gray with alpha.
  return Buffer.concat([
    png.subarray(0, 8),
    chunk("IHDR", size),
    chunk("IDAT", deflateSync(out, { level: 1 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

function paeth(left: number, up: number, corner: number): number {
  const toLeft = Math.abs(up - corner);
  const toUp = Math.abs(left - corner);
  const toCorner = Math.abs(left + up - 2 * corner);
  if (toLeft <= toUp && toLeft <= toCorner) return left;
  return toUp <= toCorner ? up : corner;
}

const startPage = (
  blanks: Template[],
) => `<!doctype html><meta name="color-scheme" content="light dark">
<title>Podzone – editor alone</title>
<h1>The editor without a server</h1>
<p>The app in web/ does not run here. Everything stays in this browser.</p>
<p><a href="/editor/try">The trial</a></p>
<p>A product of a store:</p>
<ul>${blanks.map(({ id, name }) => `<li><a href="/editor/products/${id}">${name}</a></li>`).join("")}</ul>`;

export function alone(folder: string): Plugin {
  const masks = new Map<string, Buffer>();
  return {
    name: "podzone-alone",
    configureServer(server) {
      server.middlewares.use((request, response, next) => {
        const url = new URL(request.url ?? "/", "http://localhost");
        const answer = (status: number, body: object) => {
          response.writeHead(status, { "Content-Type": "application/json" });
          response.end(JSON.stringify(body));
        };
        if (url.pathname.startsWith(FILES)) {
          // Only what a manifest names, so no path leaves the folder.
          const link = url.pathname + url.search;
          if (!JSON.stringify(readBlanks(folder)).includes(JSON.stringify(link))) {
            return answer(404, { error: { code: "not_found", message: "There is no such file." } });
          }
          const file = path.join(folder, url.pathname.slice(FILES.length));
          response.setHeader("Content-Type", file.endsWith(".png") ? "image/png" : "image/jpeg");
          if (!url.search) return void createReadStream(file).pipe(response);
          const mask = masks.get(file) ?? alphaFromGray(readFileSync(file));
          masks.set(file, mask);
          return void response.end(mask);
        }
        if (url.pathname === BLANKS) return answer(200, { data: readBlanks(folder).map(summary) });
        if (url.pathname.startsWith(BLANKS + "/")) {
          const id = url.pathname.slice(BLANKS.length + 1);
          const blank = readBlanks(folder).find((one) => one.id === id);
          if (!blank) {
            const message = "The product template does not exist.";
            return answer(404, { error: { code: "not_found", message } });
          }
          const expiresAt = new Date(Date.now() + 30 * 60 * 1000).toISOString();
          // MinDPI and WarnDPI in internal/podzone/domain/design.
          return answer(200, { data: { ...blank, minDpi: 100, warnDpi: 150, expiresAt } });
        }
        // Pages of `web/`, such as that of a product, which the editor goes back to.
        if (/^\/(records\/.*|login|signup)?$/.test(url.pathname)) {
          response.setHeader("Content-Type", "text/html; charset=utf-8");
          return void response.end(startPage(readBlanks(folder)));
        }
        next();
      });
    },
  };
}
