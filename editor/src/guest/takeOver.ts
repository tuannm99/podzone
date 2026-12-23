import { apiFetch, listRecords, type ApiRecord } from "@metap/platform-ui";
import { act } from "../api";
import { allLayers, changeLayers, isImage, type DesignDocument } from "../core/document";
import { uploadPicture } from "../store/pictures";
import { t } from "../texts";
import { trialStorage, type TrialWork } from "./storage";

/** Makes a product of a store out of a trial. Goes on where an earlier try stopped. Returns its id. */
export async function takeOver(
  start: TrialWork,
  storeId: string,
  progress: (text: string) => void,
): Promise<string> {
  let work = start;
  const remember = async (taken: NonNullable<TrialWork["taken"]>) => {
    work = { ...work, taken };
    await trialStorage.saveWork(work);
    return taken;
  };
  let taken = work.taken;
  if (taken?.storeId !== storeId) {
    progress(t("Making the product…"));
    taken = await remember({
      storeId,
      productId: await makeProduct(storeId, work),
      pictures: {},
    });
  }
  const stored = await trialStorage.pictures();
  for (const id of picturesIn(work.document)) {
    if (taken.pictures[id]) continue;
    const picture = stored.find((item) => item.id === id);
    if (!picture) throw new Error(t("A picture of this design is no longer in the browser."));
    progress(t("Uploading {name}…", { name: picture.name }));
    const file = new File([picture.file], picture.name, { type: "image/png" });
    const { id: uploaded } = await uploadPicture(storeId, file);
    taken = await remember({ ...taken, pictures: { ...taken.pictures, [id]: uploaded } });
  }
  progress(t("Saving the design…"));
  await act("/api/pod.designs/actions/save", {
    productId: taken.productId,
    templateId: work.templateId,
    document: withPictures(work.document, taken.pictures),
    version: 0,
  });
  await trialStorage.clear();
  return taken.productId;
}

async function makeProduct(storeId: string, work: TrialWork): Promise<string> {
  // In the currency that the store used last. It can be changed later.
  const [last] = (
    await listRecords<{ currency: string }>("pod.products", {
      filters: { storeId },
      sort: "-createdAt",
      limit: 1,
    })
  ).data;
  const { data } = await apiFetch<{ data: ApiRecord }>("/api/pod.products", {
    method: "POST",
    body: JSON.stringify({
      data: {
        storeId,
        title: t("{name} from my trial", { name: work.name }),
        productType: work.productType,
        currency: last?.data.currency ?? "USD",
      },
    }),
  });
  return data.id;
}

export function picturesIn(document: DesignDocument): Set<string> {
  const layers = Object.values(document.places).flatMap((place) => allLayers(place.layers));
  return new Set(layers.filter(isImage).map((layer) => layer.pictureId));
}

export function withPictures(
  document: DesignDocument,
  ids: Record<string, string>,
): DesignDocument {
  const places = Object.entries(document.places).map(([side, place]) => [
    side,
    {
      ...place,
      layers: changeLayers(place.layers, (layer) =>
        isImage(layer) ? { ...layer, pictureId: ids[layer.pictureId] } : layer,
      ),
    },
  ]);
  return { ...document, places: Object.fromEntries(places) };
}
