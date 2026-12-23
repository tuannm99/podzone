import { useSignals } from "@preact/signals-react/runtime";
import { createContext, useContext } from "react";
import { Editor } from "../state/editor";
import type { Home } from "../state/home";
import { PenTool } from "../state/penTool";
import { PixelTools } from "../state/pixelTools";
import { Stage } from "../state/stage";

/** The state behind one open editor. */
export type Desk = { editor: Editor; pixels: PixelTools; pen: PenTool; stage: Stage };

export function makeDesk(home: Home): Desk {
  const editor = new Editor(home);
  const pixels = new PixelTools(editor);
  const pen = new PenTool(editor, pixels);
  return { editor, pixels, pen, stage: new Stage(editor, pixels, pen) };
}

export const DeskContext = createContext<Desk | undefined>(undefined);

/** The component draws itself again when a signal changes that it reads. */
export function useDesk(): Desk {
  useSignals();
  const desk = useContext(DeskContext);
  if (!desk) throw new Error("This has to be inside of a DeskContext.");
  return desk;
}
