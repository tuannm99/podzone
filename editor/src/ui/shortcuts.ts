import { reorder } from "../core/commands";
import type { StageTool } from "../state/stage";
import { t } from "../texts";
import type { Desk } from "./context";

const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};

const TOOLS: Record<string, StageTool> = {
  t: "text",
  u: "shape",
  c: "crop",
  b: "brush",
  e: "eraser",
  w: "wand",
  m: "mask",
  p: "pen",
  r: "warp",
};

type Action = () => void;

function withControl({ editor, pen, stage }: Desk, event: KeyboardEvent): Action | undefined {
  const { code, shiftKey } = event;
  const shift = (label: string, by: 1 | -1) => () => {
    const selection = editor.selection.peek();
    if (selection.length > 0) editor.commit(label, reorder(editor.place.peek(), selection, by));
  };
  switch (code) {
    case "KeyZ":
      if (pen.drawing.peek()) return () => pen.back();
      return () => (shiftKey ? editor.redo() : editor.undo());
    case "KeyY":
      return () => editor.redo();
    case "KeyA":
      return () => editor.selectAll();
    case "KeyJ":
      return () => editor.duplicate();
    case "KeyG":
      return () => (shiftKey ? editor.ungroup() : editor.group());
    case "BracketRight":
      return shift(t("Move up"), 1);
    case "BracketLeft":
      return shift(t("Move down"), -1);
    case "Digit0":
      return () => stage.fit();
    default:
      return undefined;
  }
}

function alone(desk: Desk, event: KeyboardEvent, closePanel: () => boolean): Action | undefined {
  const { editor, pen, pixels, stage } = desk;
  if (event.altKey) return undefined;
  const arrow = ARROWS[event.key];
  if (arrow) {
    if (editor.selection.peek().length === 0) return undefined;
    const step = event.shiftKey ? 10 : 1;
    return () => editor.nudge(arrow[0] * step, arrow[1] * step);
  }
  const drawing = pen.drawing.peek();
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key;
  const tool = TOOLS[key];
  if (tool) return () => !editor.readOnly.peek() && (stage.tool.value = tool);
  switch (key) {
    case "Enter":
      return drawing ? () => pen.finish(false) : undefined;
    case "Delete":
    case "Backspace":
      return drawing ? () => pen.back() : () => editor.remove();
    case "Escape":
      return () => {
        if (stage.cancel()) return;
        if (drawing) pen.finish(false);
        else if (stage.tool.peek() !== "move") stage.tool.value = "move";
        else if (!closePanel()) editor.select([]);
      };
    case "v":
      return () => (stage.tool.value = "move");
    case "h":
      return () => (stage.tool.value = "hand");
    case "j":
    case "s":
      return () => {
        if (editor.readOnly.peek()) return;
        pixels.retouchKind.value = key === "j" ? "heal" : "clone";
        stage.tool.value = "retouch";
      };
    case "[":
      return () => pixels.resize(1 / 1.2);
    case "]":
      return () => pixels.resize(1.2);
    case "+":
    case "=":
      return () => stage.zoomTo(stage.zoom.value * 1.25);
    case "-":
      return () => stage.zoomTo(stage.zoom.value / 1.25);
    default:
      return undefined;
  }
}

/** An input keeps the focus otherwise, and then the keys are for its text. */
export function leaveInputs() {
  const active = document.activeElement;
  if (active instanceof HTMLElement && active !== document.body) active.blur();
}

/** So that Space moves the view and does not press the button that was clicked last. */
export function leaveButtons() {
  if (document.activeElement?.matches("button, a, [type=checkbox]")) leaveInputs();
}

/** Listens to the keys. `closePanel` returns whether one was open. Returns what stops it. */
export function listenToKeys(desk: Desk, closePanel: () => boolean): () => void {
  const { stage } = desk;
  function down(event: KeyboardEvent) {
    const target = event.target instanceof Element ? event.target : undefined;
    if (event.defaultPrevented) return;
    if (target?.matches("input, select, textarea")) {
      // Enter confirms a number, and the next key is for the design again.
      if (event.key === "Enter" && target.matches("[type=number]")) leaveInputs();
      if (!target.matches("[type=checkbox]")) return;
    }
    // Space presses a button that has the focus.
    if (event.key === " ") {
      if (target?.closest("button, a, input, summary")) return;
      stage.panning.value = true;
      event.preventDefault();
      return;
    }
    const action =
      event.ctrlKey || event.metaKey ? withControl(desk, event) : alone(desk, event, closePanel);
    if (!action) return;
    event.preventDefault();
    action();
  }
  const letGo = () => {
    stage.panning.value = false;
  };
  const up = (event: KeyboardEvent) => event.key === " " && letGo();
  document.addEventListener("keydown", down);
  document.addEventListener("keyup", up);
  window.addEventListener("blur", letGo);
  return () => {
    document.removeEventListener("keydown", down);
    document.removeEventListener("keyup", up);
    window.removeEventListener("blur", letGo);
  };
}
