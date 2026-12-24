import { useLocalStorage, useRecords } from "@metap/platform-ui";
import { Select } from "@metap/ui";
import { createContext, use, type ReactNode } from "react";
import { useText } from "./useText";

const ALL = "all";

type Stores = {
  /** Undefined until they are read. */
  stores?: { id: string; data: { name: string } }[];
  /** The id of the chosen one, or undefined for all of them. */
  store?: string;
  choose: (store: string) => void;
};

const Context = createContext<Stores>({ choose: () => {} });

/** The stores of the reader, and the one that pages over several stores look at. The browser remembers it. */
export const useStores = () => use(Context);

export function StoresProvider({ children }: { children: ReactNode }) {
  const [chosen, choose] = useLocalStorage<string>("podzone.store", ALL);
  const { data: stores } = useRecords<{ name: string }>("pod.stores", {}, 100, true, {
    sort: "name",
  });
  // It may be gone, or belong to another workspace.
  const store = stores?.some((one) => one.id === chosen) ? chosen : undefined;
  return <Context value={{ stores, store, choose }}>{children}</Context>;
}

/** Chooses one store or all. There is nothing to see with a single store. */
export function StoreChoice() {
  const text = useText();
  const { stores = [], store, choose } = useStores();
  if (stores.length < 2) return null;
  return (
    <Select
      aria-label={text("stores")}
      options={[
        { value: ALL, label: text("allStores") },
        ...stores.map((one) => ({ value: one.id, label: one.data.name })),
      ]}
      value={store ?? ALL}
      onValueChange={(next) => next && choose(next)}
    />
  );
}
