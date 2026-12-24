import { effect, signal } from "@preact/signals-react";
import { act } from "../api";
import { messageOf } from "../state/signals";

export type Revision = { templateId: string; status: "made" | "approved" | "replaced" };

export type MadeImage = {
  id: string;
  kind: "mockup" | "print";
  side: string;
  view: string;
  color: string;
  status: "queued" | "done" | "failed";
  problem?: string;
  /** Empty until the image is done. */
  url: string;
  downloadUrl: string;
};

type Answer = {
  images: MadeImage[];
  /** What an approval still needs. */
  needs: { code: "colors" | "print" | "mockup"; detail: string }[];
};

const POLL_MS = 1500;
const nothing: Answer = { images: [], needs: [] };

/** The photos and print files of the last revision of a product, and which revision is approved. */
export class RevisionImages {
  readonly revisionId = signal("");
  readonly approvedId = signal("");
  readonly answer = signal(nothing);
  readonly failure = signal("");
  readonly approving = signal(false);

  /** Shows a revision. An empty id means that there is none. */
  async show(revisionId: string, approvedId = this.approvedId.peek()) {
    if (revisionId !== this.revisionId.peek()) this.answer.value = nothing;
    this.revisionId.value = revisionId;
    this.approvedId.value = approvedId;
    await this.look();
  }

  /** The names of the photos, without the colors. */
  views(): string[] {
    const views = this.answer.peek().images.map((image) => image.view);
    return [...new Set(views.filter(Boolean))];
  }

  private async look() {
    const id = this.revisionId.peek();
    if (!id) return;
    const answer = await act<Answer>(this.path("images"));
    // Links that still work stay, so that the photos are not loaded again and again.
    const before = new Map(this.answer.peek().images.map((image) => [image.id, image]));
    if (id !== this.revisionId.peek()) return;
    this.answer.value = {
      ...answer,
      images: answer.images.map((image) => {
        const old = before.get(image.id);
        return old?.status === "done" ? old : image;
      }),
    };
  }

  /** Asks for the images that are missing. */
  async make(colors: string[], views: string[]) {
    await act(this.path("render"), { colors, views });
    await this.look();
  }

  async approve(): Promise<boolean> {
    if (this.approving.peek()) return false;
    this.approving.value = true;
    this.failure.value = "";
    try {
      await act(this.path("approve"));
      this.approvedId.value = this.revisionId.peek();
      return true;
    } catch (error) {
      this.failure.value = messageOf(error);
      return false;
    } finally {
      this.approving.value = false;
    }
  }

  /** Looks for finished images until there are none to wait for. Returns what stops it. */
  watch(): () => void {
    const failed = signal(0);
    return effect(() => {
      void failed.value;
      if (!this.answer.value.images.some((image) => image.status === "queued")) return;
      const timer = setTimeout(() => {
        // The next look tries again.
        this.look().catch(() => failed.value++);
      }, POLL_MS);
      return () => clearTimeout(timer);
    });
  }

  private path(action: string) {
    return `/api/pod.revisions/${this.revisionId.peek()}/actions/${action}`;
  }
}
