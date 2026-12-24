import { useKernels } from "../core/kernels";
import file from "../core/kernels.wasm?url";

/** From then on the slow loops run in Rust. Without it everything works too, but slower. */
export async function loadKernels() {
  try {
    const response = await fetch(file);
    if (response.ok) await useKernels(await response.arrayBuffer());
  } catch {
    // An old browser, or no connection.
  }
}
