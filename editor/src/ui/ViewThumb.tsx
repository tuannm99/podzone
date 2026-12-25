import { useEffect, useRef, type Ref, useImperativeHandle } from "react";
import { THUMB } from "../state/photos";
import { showThumb } from "../state/thumb";
import { useDesk } from "./context";

export type ThumbHandle = { picture: () => Promise<Blob | null> };

/** A photo of the product with the present design, made in the browser. */
export function ViewThumb({
  view,
  size = THUMB,
  mark = "",
  ref,
}: {
  view: string;
  /** The width in pixels. */
  size?: number;
  mark?: string;
  ref?: Ref<ThumbHandle>;
}) {
  const { editor } = useDesk();
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(
    () => showThumb(editor, canvas.current!, { view, size, mark }),
    [editor, view, size, mark],
  );
  useImperativeHandle(ref, () => ({
    picture: () => new Promise((resolve) => canvas.current!.toBlob(resolve, "image/jpeg", 0.9)),
  }));
  return (
    <canvas ref={canvas} className="block aspect-square w-full rounded-md bg-muted" aria-hidden />
  );
}
