import { X } from "lucide-react";
import type { Art } from "../../core/document";
import type { AreaStep, MaskOp, MaskStep } from "../../core/settings";
import { t } from "../../texts";
import { useDesk } from "../context";
import {
  Check,
  Choose,
  NumberField,
  Row,
  Section,
  TextButton,
  ToolButton,
  type Choice,
} from "../controls";

export const maskOps = (): Choice<MaskOp>[] => [
  { value: "only", label: t("Keep only this") },
  { value: "cut", label: t("Take away") },
  { value: "add", label: t("Bring back") },
];

const nameOf = (kind: MaskStep["kind"]) =>
  ({
    rectangle: t("Rectangle"),
    ellipse: t("Ellipse"),
    lasso: t("Lasso"),
    brush: t("Eraser"),
    wand: t("Magic wand"),
    subject: t("Subject"),
  })[kind];

/** Lines of the eraser that follow each other are one row. */
type Line = { step: MaskStep; first: number; count: number };

function linesOf(steps: MaskStep[]): Line[] {
  const lines: Line[] = [];
  steps.forEach((step, first) => {
    const last = lines.at(-1);
    if (step.kind === "brush" && last?.step.kind === "brush" && last.step.op === step.op) {
      last.count++;
    } else {
      lines.push({ step, first, count: 1 });
    }
  });
  return lines;
}

/** What is hidden of a layer. The numbers do the same as the pointer on the stage. */
export function MaskSection({ layer, disabled }: { layer: Art; disabled: boolean }) {
  const { editor, pixels } = useDesk();

  function change(label: string, make: (steps: MaskStep[]) => MaskStep[], merge = false) {
    pixels.change(label, layer.id, ({ mask = [] }) => ({ mask: make(mask) }), merge);
  }
  function add(kind: AreaStep["kind"]) {
    const area = { x: 0.1, y: 0.1, width: 0.8, height: 0.8 };
    pixels.addStep(t("Mask"), layer, { op: "only", kind, area });
  }

  return (
    <Section title={t("Mask")} open>
      {layer.type === "image" && (
        <div className="flex flex-wrap gap-1">
          <TextButton disabled={disabled} onClick={() => pixels.removeBackground()}>
            {t("Remove background")}
          </TextButton>
          <TextButton
            disabled={disabled || !!editor.busy.value}
            onClick={() => void pixels.cutOut()}
          >
            {t("Cut out the subject")}
          </TextButton>
        </div>
      )}
      {linesOf(layer.mask ?? []).map((line) => (
        <Step
          key={line.first}
          line={line}
          disabled={disabled}
          onEdit={(settings, merge) =>
            change(
              t("Change the mask"),
              (steps) =>
                steps.map((step, at) =>
                  at === line.first ? ({ ...step, ...settings } as MaskStep) : step,
                ),
              merge,
            )
          }
          onRemove={() =>
            change(t("Change the mask"), (steps) =>
              steps.filter((_, at) => at < line.first || at >= line.first + line.count),
            )
          }
        />
      ))}
      <div className="flex flex-wrap gap-1">
        <TextButton disabled={disabled} onClick={() => add("rectangle")}>
          {t("Add a rectangle")}
        </TextButton>
        <TextButton disabled={disabled} onClick={() => add("ellipse")}>
          {t("Add an ellipse")}
        </TextButton>
        {layer.mask && (
          <TextButton disabled={disabled} onClick={() => change(t("Remove the mask"), () => [])}>
            {t("Remove the mask")}
          </TextButton>
        )}
      </div>
    </Section>
  );
}

function Step({
  line: { step, count },
  disabled,
  onEdit,
  onRemove,
}: {
  line: Line;
  disabled: boolean;
  onEdit: (settings: Partial<MaskStep>, merge?: boolean) => void;
  onRemove: () => void;
}) {
  const name = nameOf(step.kind);
  const fields = [
    { field: "x", label: t("Left (%)"), min: -100 },
    { field: "y", label: t("Top (%)"), min: -100 },
    { field: "width", label: t("Width (%)"), min: 1 },
    { field: "height", label: t("Height (%)"), min: 1 },
  ] as const;
  return (
    <>
      <div className="flex items-center gap-1.5 text-sm">
        <span className="flex-1">
          {step.op === "add" && step.kind === "brush" ? t("Brought back") : name}
          {count > 1 && ` (${t("{count} strokes", { count })})`}
        </span>
        {step.kind !== "brush" && (
          <Choose
            className="w-auto"
            aria-label={t("What {name} does", { name })}
            value={step.op}
            options={maskOps()}
            disabled={disabled}
            onChange={(op) => onEdit({ op })}
          />
        )}
        <ToolButton
          icon={X}
          label={t("Remove {name}", { name })}
          disabled={disabled}
          onClick={onRemove}
        />
      </div>
      {step.kind === "wand" && (
        <>
          <NumberField
            label={t("Tolerance")}
            min={0}
            max={100}
            slider
            value={step.wand.tolerance}
            disabled={disabled}
            onChange={(tolerance, merge) => onEdit({ wand: { ...step.wand, tolerance } }, merge)}
          />
          <Check
            label={t("Everywhere in the picture")}
            checked={step.wand.everywhere}
            disabled={disabled}
            onChange={(everywhere) => onEdit({ wand: { ...step.wand, everywhere } })}
          />
        </>
      )}
      {"area" in step && (
        <Row two>
          {fields.map(({ field, label, min }) => (
            <NumberField
              key={field}
              label={label}
              min={min}
              max={200}
              value={step.area[field] * 100}
              disabled={disabled}
              onChange={(value) => onEdit({ area: { ...step.area, [field]: value / 100 } })}
            />
          ))}
        </Row>
      )}
    </>
  );
}
