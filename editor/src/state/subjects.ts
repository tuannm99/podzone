import { signal } from "@preact/signals-react";
import type { ImageLayer } from "../core/document";
import { keepSubject, knownSubject, sampleOf, type Picture } from "../core/raster";
import type { SubjectStep } from "../core/settings";
import type { Subject } from "../core/subject";
import { help } from "../worker/client";

/** The subjects that masks cut out. Finding one takes seconds, so a worker does it. */
export class Subjects {
  private readonly running = new WeakMap<SubjectStep, Promise<Subject>>();
  // Those that a worker could not find. They are looked for while drawing.
  private readonly failed = new WeakSet<SubjectStep>();
  /** Changes when one was found, so that its layer is drawn. */
  readonly found = signal(0);

  find(step: SubjectStep, picture: Picture): Promise<Subject> {
    const known = knownSubject(step, picture);
    if (known) return Promise.resolve(known);
    let running = this.running.get(step);
    if (!running) {
      const { data, width, height } = sampleOf(picture);
      const pixels = new ImageData(data, width, height);
      running = help("subject", { pixels, area: step.area }, [data.buffer]).then((subject) => {
        keepSubject(step, picture, subject);
        return subject;
      });
      this.running.set(step, running);
      running
        .catch(() => this.failed.add(step))
        .finally(() => {
          this.running.delete(step);
          this.found.value++;
        });
    }
    return running;
  }

  /** Whether the layer has a subject that is not known yet. Then it is looked for. */
  waits({ mask }: ImageLayer, picture: Picture | undefined): boolean {
    if (!mask || !picture) return false;
    const missing = mask
      .filter((step) => step.kind === "subject")
      .filter((step) => !knownSubject(step, picture) && !this.failed.has(step));
    for (const step of missing) this.find(step, picture).catch(() => undefined);
    return missing.length > 0;
  }
}
