// The same picture as ProductPainter, by the graphics card. The photo stays there, so moving the camera
// costs next to nothing, and a frame of a drag costs no more than drawing the layers.
import { newContext, type Canvas, type Context } from "./canvas";
import type { Layer } from "./document";
import { StillLayers, type Sources } from "./draw";
import { toPhoto } from "./geometry";
import { partOf, type Camera, type Moment, type Photo, type Print } from "./product";
import type { TemplateColor } from "./template";

// Positions are pixels of the photo.
const CORNERS = `#version 300 es
uniform vec4 part;
uniform vec3 camera;
uniform vec2 screen;
out vec2 at;
void main() {
  at = part.xy + part.zw * vec2(gl_VertexID & 1, gl_VertexID >> 1);
  vec2 on = (at * camera.x + camera.yz) / screen;
  gl_Position = vec4(on.x * 2.0 - 1.0, 1.0 - on.y * 2.0, 0.0, 1.0);
}`;

// The mask with the color of the product, multiplied with the photo. Colors are multiplied with alpha.
const PRODUCT = `#version 300 es
precision highp float;
uniform sampler2D base, mask;
uniform vec2 photo;
uniform vec4 color;
in vec2 at;
out vec4 result;
void main() {
  vec4 under = texture(base, at / photo, SHARPER);
  float cover = texture(mask, at / photo, SHARPER).a * color.a;
  vec3 tint = color.rgb * cover;
  result = vec4(under.rgb * (1.0 - cover) + tint * (1.0 - under.a) + under.rgb * tint, under.a + cover * (1.0 - under.a));
}`;

// \`bend\` of bend.ts.
const PRINT = `#version 300 es
precision highp float;
uniform sampler2D ink, mask, shading, folds;
uniform vec2 photo;
uniform vec4 inked;
uniform float reach;
in vec2 at;
out vec4 result;
void main() {
  vec2 shift = (texture(folds, at / photo).rg * 255.0 - 128.0) / 127.0 * reach;
  vec2 from = (at + shift - inked.xy) / inked.zw;
  if (any(lessThan(from, vec2(0.0))) || any(greaterThan(from, vec2(1.0)))) discard;
  vec4 print = texture(ink, from);
  float light = texture(shading, at / photo, SHARPER).r;
  result = vec4(print.rgb * light, print.a) * texture(mask, at / photo, SHARPER).a;
}`;

// Smaller copies of a photo alone would look softer than what a canvas draws.
const SHARPER = "-0.6";

type Rect = { x: number; y: number; width: number; height: number };

/** A design as it was drawn last, with the part of the photo that it is for. */
type Ink = {
  context: Context;
  texture: WebGLTexture;
  rect: Rect;
  scale: number;
  layers: Layer[];
  stamp: unknown;
  still: StillLayers;
};

type Program = { program: WebGLProgram; at: Record<string, WebGLUniformLocation | null> };

type Loaded = {
  photo: Photo;
  base: WebGLTexture;
  mask: WebGLTexture;
  shading: WebGLTexture;
  surfaces: { mask: WebGLTexture; folds: WebGLTexture }[];
  inks: Map<number, Ink>;
};

// How long pictures are taken in until the page may show something again.
const SLICE_MS = 5;

// While the camera moves, a design is drawn for more than is seen, by this part of the screen.
const AROUND = 0.4;
// How much larger or smaller it may be shown until the camera rests.
const [LEAST_ZOOM, MOST_ZOOM] = [0.5, 1.5];

const holds = (outer: Rect, inner: Rect) =>
  inner.x >= outer.x - 0.01 &&
  inner.y >= outer.y - 0.01 &&
  inner.x + inner.width <= outer.x + outer.width + 0.01 &&
  inner.y + inner.height <= outer.y + outer.height + 0.01;

/** Whether what was drawn for one camera does for another one, until that rests. */
export function stillGood(
  drawn: { rect: Rect; scale: number },
  seen: Rect,
  scale: number,
): boolean {
  const zoomed = scale / drawn.scale;
  return zoomed >= LEAST_ZOOM && zoomed <= MOST_ZOOM && holds(drawn.rect, seen);
}

// Browsers without a graphics card do the same work on the processor, which is slower than our own loops.
function isSoftware(gl: WebGL2RenderingContext): boolean {
  const info = gl.getExtension("WEBGL_debug_renderer_info");
  const name = String(gl.getParameter(info?.UNMASKED_RENDERER_WEBGL ?? gl.RENDERER));
  return /swiftshader|llvmpipe|softpipe|software|basic render/i.test(name);
}

export class GlPainter {
  private readonly canvas: HTMLCanvasElement;
  private readonly gl: WebGL2RenderingContext;
  private readonly product: Program;
  private readonly print: Program;
  private readonly loaded = new Map<Photo, Loaded>();
  private lost = false;

  /** Undefined without a graphics card. Then ProductPainter is faster. */
  static make(onLost: () => void, software = false): GlPainter | undefined {
    const canvas = document.createElement("canvas");
    const gl = canvas.getContext("webgl2", {
      antialias: false,
      depth: false,
      failIfMajorPerformanceCaveat: !software,
      powerPreference: "high-performance",
    });
    if (!gl || (!software && isSoftware(gl))) return undefined;
    try {
      const painter = new GlPainter(canvas, gl);
      canvas.addEventListener("webglcontextlost", () => {
        // It is lost too when it was closed, and another one may be in use by then.
        if (!painter.lost) onLost();
        painter.lost = true;
      });
      return painter;
    } catch {
      return undefined;
    }
  }

  private constructor(canvas: HTMLCanvasElement, gl: WebGL2RenderingContext) {
    this.canvas = canvas;
    this.gl = gl;
    this.product = this.compile(PRODUCT, ["base", "mask"], ["color"]);
    this.print = this.compile(PRINT, ["ink", "mask", "shading", "folds"], ["inked", "reach"]);
    gl.bindVertexArray(gl.createVertexArray());
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  }

  private compile(source: string, textures: string[], others: string[]): Program {
    const { gl } = this;
    const program = gl.createProgram();
    for (const [kind, text] of [
      [gl.VERTEX_SHADER, CORNERS],
      [gl.FRAGMENT_SHADER, source.replaceAll("SHARPER", SHARPER)],
    ] as const) {
      const shader = gl.createShader(kind)!;
      gl.shaderSource(shader, text);
      gl.compileShader(shader);
      gl.attachShader(program, shader);
    }
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      throw new Error(gl.getProgramInfoLog(program) ?? "The graphics card refused.");
    }
    gl.useProgram(program);
    textures.forEach((name, index) => gl.uniform1i(gl.getUniformLocation(program, name), index));
    const names = ["part", "camera", "screen", "photo", ...others];
    const at = Object.fromEntries(
      names.map((name) => [name, gl.getUniformLocation(program, name)]),
    );
    return { program, at };
  }

  private texture(smaller: boolean): WebGLTexture {
    const { gl } = this;
    const texture = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, texture);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    const filter = smaller ? gl.LINEAR_MIPMAP_LINEAR : gl.LINEAR;
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter);
    return texture;
  }

  // Only the channels that count, as a product has a dozen pictures of 2000 x 2000 pixels.
  private upload(picture: CanvasImageSource, channels: "rgba" | "alpha" | "red" | "both") {
    const { gl } = this;
    const [inside, format] = {
      rgba: [gl.RGBA8, gl.RGBA],
      alpha: [gl.ALPHA, gl.ALPHA],
      red: [gl.R8, gl.RED],
      both: [gl.RG8, gl.RG],
    }[channels];
    const texture = this.texture(true);
    gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, channels === "rgba");
    const source = picture as TexImageSource;
    gl.texImage2D(gl.TEXTURE_2D, 0, inside, format, gl.UNSIGNED_BYTE, source);
    gl.generateMipmap(gl.TEXTURE_2D);
    return texture;
  }

  /** Takes in a photo piece by piece. After that it can be shown at once, and its pictures can go. */
  async take(photo: Photo): Promise<void> {
    const steps = this.loading(photo);
    for (let from = performance.now(), step = steps.next(); !step.done; step = steps.next()) {
      if (performance.now() - from < SLICE_MS) continue;
      await new Promise((resolve) => setTimeout(resolve));
      from = performance.now();
    }
  }

  private load(photo: Photo): Loaded {
    const known = this.loaded.get(photo);
    if (known) return known;
    const steps = this.loading(photo);
    let step = steps.next();
    while (!step.done) step = steps.next();
    return step.value;
  }

  // Stops after each picture.
  private *loading(photo: Photo): Generator<undefined, Loaded> {
    const base = this.upload(photo.base, "rgba");
    yield;
    const mask = this.upload(photo.mask, "alpha");
    yield;
    const shading = this.upload(photo.shading, "red");
    const surfaces: Loaded["surfaces"] = [];
    for (const surface of photo.surfaces) {
      yield;
      const inside = this.upload(surface.mask, "alpha");
      yield;
      surfaces.push({ mask: inside, folds: this.upload(surface.displacement, "both") });
    }
    const loaded = { photo, base, mask, shading, surfaces, inks: new Map<number, Ink>() };
    this.loaded.set(photo, loaded);
    return loaded;
  }

  /** The photo is not shown any more. */
  drop(photo: Photo) {
    const { gl } = this;
    const loaded = this.loaded.get(photo);
    if (!loaded) return;
    this.loaded.delete(photo);
    const { base, mask, shading, surfaces, inks } = loaded;
    const all = [base, mask, shading, ...surfaces.flatMap((item) => [item.mask, item.folds])];
    all.forEach((texture) => gl.deleteTexture(texture));
    inks.forEach(({ texture }) => gl.deleteTexture(texture));
  }

  /** Gives the memory back. */
  close() {
    this.lost = true;
    [...this.loaded.keys()].forEach((photo) => this.drop(photo));
    this.gl.getExtension("WEBGL_lose_context")?.loseContext();
  }

  /** Returns false when it cannot draw. */
  paint(
    onto: Canvas,
    photo: Photo,
    camera: Camera,
    color: TemplateColor,
    printOf: (side: string) => Print | undefined,
    sources: Sources,
    { stamp, rests }: Moment,
  ): boolean {
    if (this.lost || this.gl.isContextLost()) return false;
    const { gl, canvas } = this;
    const { view, colored } = photo;
    const loaded = this.load(photo);
    const { base, mask, shading, surfaces } = loaded;
    const size = { width: onto.width, height: onto.height };
    const inks = view.surfaces.map((surface, index) => {
      const print = printOf(surface.side);
      if (!print || print.layers.length === 0) return undefined;
      return this.inkFor(index, loaded, camera, size, print, sources, stamp, rests);
    });

    if (canvas.width !== size.width) canvas.width = size.width;
    if (canvas.height !== size.height) canvas.height = size.height;
    gl.viewport(0, 0, size.width, size.height);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    const bind = (textures: WebGLTexture[]) =>
      textures.forEach((texture, index) => {
        gl.activeTexture(gl.TEXTURE0 + index);
        gl.bindTexture(gl.TEXTURE_2D, texture);
      });
    const draw = ({ program, at }: Program, part: Rect, others: () => void) => {
      gl.useProgram(program);
      gl.uniform4f(at.part, part.x, part.y, part.width, part.height);
      gl.uniform3f(at.camera, camera.scale, camera.x, camera.y);
      gl.uniform2f(at.screen, size.width, size.height);
      gl.uniform2f(at.photo, view.width, view.height);
      others();
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    };
    bind([base, mask]);
    const whole = { x: 0, y: 0, width: view.width, height: view.height };
    draw(this.product, whole, () => {
      const [red, green, blue] = [1, 3, 5].map((from) =>
        parseInt(color.hex.slice(from, from + 2), 16),
      );
      gl.uniform4f(this.product.at.color, red / 255, green / 255, blue / 255, colored ? 0 : 1);
    });
    inks.forEach((ink, index) => {
      if (!ink) return;
      bind([ink.texture, surfaces[index].mask, shading, surfaces[index].folds]);
      draw(this.print, ink.rect, () => {
        const { x, y, width, height } = ink.rect;
        gl.uniform4f(this.print.at.inked, x, y, width, height);
        gl.uniform1f(this.print.at.reach, view.surfaces[index].displacementPx);
      });
    });
    const context = onto.getContext("2d") as Context;
    context.resetTransform();
    context.globalCompositeOperation = "copy";
    context.drawImage(canvas, 0, 0);
    context.globalCompositeOperation = "source-over";
    return true;
  }

  private inkFor(
    index: number,
    { photo, inks }: Loaded,
    camera: Camera,
    size: { width: number; height: number },
    print: Print,
    sources: Sources,
    stamp: unknown,
    rests: boolean,
  ): Ink | undefined {
    const { gl } = this;
    const { corners, displacementPx } = photo.view.surfaces[index];
    // The folds bring in what is this far outside of the screen.
    const margin = Math.ceil(displacementPx * camera.scale) + 1;
    // In pixels of the screen, and then of the photo.
    const partFor = (around: number) => {
      const extra = {
        x: Math.round(size.width * around) + margin,
        y: Math.round(size.height * around) + margin,
      };
      const larger = { width: size.width + 2 * extra.x, height: size.height + 2 * extra.y };
      const moved = { scale: camera.scale, x: camera.x + extra.x, y: camera.y + extra.y };
      const part = partOf(corners, larger, moved, 2 * displacementPx * camera.scale);
      return { ...part, x: part.x - extra.x, y: part.y - extra.y };
    };
    const onPhoto = (part: Rect): Rect => ({
      x: (part.x - camera.x) / camera.scale,
      y: (part.y - camera.y) / camera.scale,
      width: part.width / camera.scale,
      height: part.height / camera.scale,
    });
    const part = partFor(0);
    if (part.width === 0 || part.height === 0) return undefined;
    const kept = inks.get(index);
    const same = kept?.layers === print.layers && kept.stamp === stamp;
    if (same) {
      const seen = onPhoto(part);
      const exact = kept.scale === camera.scale && isWhole(kept.rect, camera);
      if (holds(kept.rect, seen) && exact) return kept;
      if (!rests && stillGood(kept, seen, camera.scale)) return kept;
    }
    const drawn = same && !rests ? partFor(AROUND) : part;
    const context = kept?.context ?? newContext(drawn.width, drawn.height);
    const { canvas } = context;
    if (canvas.width !== drawn.width || canvas.height !== drawn.height) {
      canvas.width = drawn.width;
      canvas.height = drawn.height;
      context.imageSmoothingQuality = "high";
    } else {
      context.resetTransform();
      context.clearRect(0, 0, canvas.width, canvas.height);
    }
    context.save();
    context.setTransform(camera.scale, 0, 0, camera.scale, camera.x - drawn.x, camera.y - drawn.y);
    const { a, b, c, d, e, f } = toPhoto(corners, print.area);
    context.transform(a, b, c, d, e, f);
    context.beginPath();
    context.rect(0, 0, print.area.width, print.area.height);
    context.clip();
    const still = kept?.still ?? new StillLayers();
    still.draw(context, print.layers, sources, stamp);
    context.restore();
    const texture = kept?.texture ?? this.texture(false);
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, texture);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, canvas);
    const { scale } = camera;
    const { layers } = print;
    const ink = { context, texture, rect: onPhoto(drawn), scale, layers, stamp, still };
    inks.set(index, ink);
    return ink;
  }
}

// Whether the pixels that were drawn are at whole pixels of the screen.
function isWhole({ x, y }: Rect, camera: Camera): boolean {
  const off = (value: number) => Math.abs(value - Math.round(value));
  return off(x * camera.scale + camera.x) < 0.01 && off(y * camera.scale + camera.y) < 0.01;
}
