import {
  Brush,
  Crop,
  Eraser,
  Focus,
  Grid3x3,
  Hand,
  Lasso,
  Minus,
  MousePointer2,
  PenTool as PenIcon,
  Plus,
  Shapes,
  Bandage,
  Type,
  WandSparkles,
  Waves,
  type LucideIcon,
} from "lucide-react";
import type { ReactNode } from "react";
import { capital, nameOfColor, nameOfPlace } from "../names";
import type { StageTool } from "../state/stage";
import { t } from "../texts";
import { Choose, TextButton, ToolButton } from "./controls";
import { useDesk } from "./context";

const tools = (): { tool: StageTool; label: string; hint: string; icon: LucideIcon }[] => [
  { tool: "text", label: t("Text"), hint: `${t("Text")} (T)`, icon: Type },
  { tool: "shape", label: t("Shape"), hint: `${t("Shape")} (U)`, icon: Shapes },
  { tool: "pen", label: t("Pen"), hint: `${t("Pen")} (P)`, icon: PenIcon },
  { tool: "crop", label: t("Crop"), hint: `${t("Crop")} (C)`, icon: Crop },
  { tool: "mask", label: t("Mask"), hint: `${t("Mask")} (M)`, icon: Lasso },
  { tool: "wand", label: t("Magic wand"), hint: `${t("Magic wand")} (W)`, icon: WandSparkles },
  { tool: "eraser", label: t("Eraser"), hint: `${t("Eraser")} (E)`, icon: Eraser },
  { tool: "brush", label: t("Brush"), hint: `${t("Brush")} (B)`, icon: Brush },
  { tool: "retouch", label: t("Heal and clone"), hint: t("Heal (J) and clone (S)"), icon: Bandage },
  { tool: "warp", label: t("Warp"), hint: `${t("Warp")} (R)`, icon: Waves },
];

function Group({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-none items-center gap-0.5" role="group" aria-label={label}>
      {children}
    </div>
  );
}

/** What the stage shows, and what the pointer does on it. */
export function ToolBar() {
  const { editor, stage } = useDesk();
  const template = editor.template.value;
  return (
    <div
      className="flex items-center gap-2 overflow-x-auto border-b border-border px-3 py-1.5 text-sm"
      role="toolbar"
      aria-label={t("Tools")}
    >
      <label className="flex flex-none items-center gap-1.5 text-muted-foreground">
        {t("Side")}
        <Choose
          className="w-auto"
          value={editor.sideName.value}
          options={(template?.sides ?? []).map(({ name }) => ({
            value: name,
            label: capital(nameOfPlace(name)),
          }))}
          onChange={(name) => (editor.sideName.value = name)}
        />
      </label>
      <label className="flex flex-none items-center gap-1.5 text-muted-foreground">
        {t("Color")}
        <Choose
          className="w-auto"
          value={editor.colorName.value}
          options={(template?.colors ?? []).map(({ name }) => ({
            value: name,
            label: nameOfColor(name),
          }))}
          onChange={(name) => (editor.colorName.value = name)}
        />
      </label>
      <Group label={t("Show")}>
        <TextButton
          className="whitespace-nowrap"
          aria-pressed={stage.mode.value === "product"}
          onClick={() => (stage.mode.value = "product")}
        >
          {t("On the product")}
        </TextButton>
        <TextButton
          aria-pressed={stage.mode.value === "flat"}
          onClick={() => (stage.mode.value = "flat")}
        >
          {t("Flat")}
        </TextButton>
      </Group>
      <Group label={t("Pointer")}>
        <ToolButton
          icon={MousePointer2}
          label={t("Move")}
          hint={`${t("Move")} (V)`}
          pressed={stage.tool.value === "move"}
          onClick={() => (stage.tool.value = "move")}
        />
        <ToolButton
          icon={Hand}
          label={t("Hand")}
          hint={t("Hand (H, or hold Space)")}
          pressed={stage.tool.value === "hand"}
          onClick={() => (stage.tool.value = "hand")}
        />
        {tools().map(({ tool, label, hint, icon }) => (
          <ToolButton
            key={tool}
            icon={icon}
            label={label}
            hint={hint}
            pressed={stage.tool.value === tool}
            disabled={editor.readOnly.value}
            onClick={() => (stage.tool.value = tool)}
          />
        ))}
        <ToolButton
          icon={Grid3x3}
          label={t("Grid")}
          hint={t("Grid of 10 mm")}
          pressed={stage.grid.value}
          onClick={() => (stage.grid.value = !stage.grid.value)}
        />
        <ToolButton
          icon={Focus}
          label={t("Snap")}
          hint={t("Snap (hold Ctrl to move freely)")}
          pressed={stage.snapping.value}
          onClick={() => (stage.snapping.value = !stage.snapping.value)}
        />
      </Group>
      <Zoom />
    </div>
  );
}

// Alone, because the number changes with every frame of a zoom.
function Zoom() {
  const { stage } = useDesk();
  const zoom = stage.zoom.value;
  return (
    <Group label={t("Zoom")}>
      <ToolButton
        icon={Minus}
        label={t("Zoom out")}
        hint={`${t("Zoom out")} (-)`}
        onClick={() => stage.glideBy(1 / 1.25)}
      />
      <TextButton title={t("Show everything (Ctrl+0)")} onClick={() => stage.fit()}>
        {Math.round(zoom * 100)}%
      </TextButton>
      <ToolButton
        icon={Plus}
        label={t("Zoom in")}
        hint={`${t("Zoom in")} (+)`}
        onClick={() => stage.glideBy(1.25)}
      />
    </Group>
  );
}
