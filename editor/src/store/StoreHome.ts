import { getRecord, listRecords } from "@metap/platform-ui";
import { signal } from "@preact/signals-react";
import { act, getBlank, isConflict, listBlanks } from "../api";
import { allLayers, emptyDocument, isImage, type DesignDocument } from "../core/document";
import {
  ChangedElsewhereError,
  type Home,
  type Opened,
  type UploadHooks,
  type Work,
} from "../state/home";
import { t } from "../texts";
import { picturesOf, uploadPicture } from "./pictures";
import { RevisionImages, type Revision } from "./RevisionImages";

type Product = { title: string; productType: string; storeId: string };
type Design = { templateId: string; document: DesignDocument; revisionId?: string | null };

const DESIGNS = "/api/pod.designs";

/** The design of one product of a store. */
export class StoreHome implements Home {
  readonly productId: string;
  readonly images = new RevisionImages();
  // Empty until the product is loaded.
  readonly storeId = signal("");
  private readonly mayEdit = signal(false);
  /** Of the design as it was loaded or saved last. */
  private design = { id: "", version: 0 };

  constructor(productId: string) {
    this.productId = productId;
  }

  get canEdit() {
    return this.mayEdit.value;
  }

  readonly listBlanks = listBlanks;
  readonly getBlank = getBlank;

  async open(): Promise<Opened> {
    const filters = { productId: this.productId };
    const [product, designs, variants, revisions, approved, blanks] = await Promise.all([
      getRecord<Product>("pod.products", this.productId),
      this.savedDesign(),
      listRecords<{ color?: string }>("pod.variants", {
        filters: { ...filters, status: "active" },
        limit: 200,
      }),
      listRecords<Revision>("pod.revisions", { filters, sort: "-createdAt", limit: 1 }),
      listRecords<Revision>("pod.revisions", {
        filters: { ...filters, status: "approved" },
        limit: 1,
      }),
      listBlanks(),
    ]);
    const { title, storeId, productType } = product.data.data;
    this.storeId.value = storeId;
    this.mayEdit.value = product.data.capabilities.canUpdate;

    const [latest] = revisions.data;
    await this.images.show(latest?.id ?? "", approved.data[0]?.id ?? "");
    const work: Work = designs
      ? { templateId: designs.templateId, document: designs.document }
      : { templateId: firstBlank(blanks, productType), document: emptyDocument };
    const places = Object.values(work.document.places);
    const layers = places.flatMap((place) => allLayers(place.layers)).filter(isImage);
    return {
      ...work,
      title,
      productColors: variants.data.flatMap(({ data }) => (data.color ? [data.color] : [])),
      pictures: await picturesOf([...new Set(layers.map((layer) => layer.pictureId))]),
      published: !!latest && designs?.revisionId === latest.id,
      made: latest && { templateId: latest.data.templateId, views: this.images.views() },
    };
  }

  private async savedDesign(): Promise<Design | undefined> {
    const filters = { productId: this.productId };
    const [design] = (await listRecords<Design>("pod.designs", { filters, limit: 1 })).data;
    this.design = design ? { id: design.id, version: design.version } : { id: "", version: 0 };
    return design?.data;
  }

  async save({ templateId, document }: Work) {
    this.design = await this.orElsewhere(
      act<typeof this.design>(`${DESIGNS}/actions/save`, {
        productId: this.productId,
        templateId,
        document,
        version: this.design.version,
      }),
    );
  }

  async ignoreOther() {
    await this.savedDesign();
  }

  // The size of the work copy that the server makes.
  readonly photo = { side: 6000, bytes: 100 * 1024 * 1024 };

  upload(file: File, hooks?: UploadHooks) {
    return uploadPicture(this.storeId.peek(), file, hooks);
  }

  async getPicture(id: string) {
    const [picture] = await picturesOf([id]);
    if (!picture) throw new Error(t("This picture no longer exists."));
    return picture;
  }

  /** Makes a revision of the saved design, and returns its id. `drawn` has pictures by side. */
  async publish(drawn: Record<string, string>): Promise<string> {
    const { id, version } = this.design;
    const made = await this.orElsewhere(
      act<{ revisionId: string; version: number }>(`${DESIGNS}/${id}/actions/publish`, {
        version,
        drawn,
      }),
    );
    this.design = { id, version: made.version };
    return made.revisionId;
  }

  private async orElsewhere<T>(call: Promise<T>): Promise<T> {
    try {
      return await call;
    } catch (error) {
      if (!isConflict(error)) throw error;
      throw new ChangedElsewhereError(t("The design was changed in another window."), {
        cause: error,
      });
    }
  }
}

/** The blank product that fits the type of the product, such as `t-shirt` or `Mug 11 oz`, or the first. */
export function firstBlank(
  blanks: { id: string; name: string; productType: string }[],
  productType: string,
): string {
  if (blanks.length === 0) throw new Error(t("There is no blank product to design on yet."));
  // `T-Shirt` is one word, as a sweatshirt has a shirt in it too.
  const plain = (text: string) =>
    ` ${text
      .toLowerCase()
      .replaceAll("-", "")
      .replace(/[^a-z0-9]+/g, " ")
      .trim()} `;
  const wanted = plain(productType);
  const names = (blank: (typeof blanks)[number]) => [plain(blank.productType), plain(blank.name)];
  const fits =
    blanks.find((blank) => names(blank).includes(wanted)) ??
    blanks.find((blank) => names(blank).some((name) => name.trim() && wanted.includes(name)));
  return (fits ?? blanks[0]).id;
}
