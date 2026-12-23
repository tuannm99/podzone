import { SHAPES, type Line, type Shape } from "../../core/art";
import type { ShapeLayer } from "../../core/document";
import { nameOfShape } from "../../names";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Check, Choose, Field, NumberField, Row, Section } from "../controls";
import { FillField, LineField } from "../fields";

const BORDER: Line = { width: 2, color: "#1a1a1a" };

export function ShapeSection({ layer, disabled }: { layer: ShapeLayer; disabled: boolean }) {
  const { editor, pen } = useDesk();
  const { shape } = layer;
  const set = (label: string, settings: Partial<Shape>, merge = false) =>
    editor.changeShape(label, layer, settings, merge);

  // The line of an open path is around it, so the box grows with the line and not the path.
  function setBorder(border: Line | null, merge: boolean) {
    if (shape.path && !shape.path.closed) pen.setWidth(layer, border, merge);
    else set(t("Border"), { border }, merge);
  }

  return (
    <Section title={t("Shape")} open>
      <Row>
        {shape.path ? (
          <Check
            className="col-span-2"
            label={t("Closed path")}
            checked={shape.path.closed}
            disabled={disabled}
            onChange={(closed) => pen.close(closed)}
          />
        ) : (
          <Field label={t("Kind")} className="col-span-2">
            <Choose
              value={shape.kind}
              options={SHAPES.map((kind) => ({ value: kind, label: nameOfShape(kind) }))}
              disabled={disabled}
              onChange={(kind) => set(t("Kind of shape"), { kind })}
            />
          </Field>
        )}
        {shape.kind === "rectangle" && (
          <NumberField
            label={t("Corners (mm)")}
            min={0}
            max={1000}
            step={0.5}
            value={shape.corner}
            disabled={disabled}
            onChange={(corner) => set(t("Corners"), { corner })}
          />
        )}
        {(shape.kind === "polygon" || shape.kind === "star") && (
          <NumberField
            label={shape.kind === "star" ? t("Points") : t("Sides")}
            min={3}
            max={24}
            value={shape.points}
            disabled={disabled}
            onChange={(value) =>
              set(shape.kind === "star" ? t("Points") : t("Sides"), { points: Math.round(value) })
            }
          />
        )}
      </Row>
      {shape.kind === "star" && (
        <NumberField
          label={t("Inner size (%)")}
          min={5}
          max={95}
          slider
          value={shape.inner * 100}
          disabled={disabled}
          onChange={(value, merge) => set(t("Inner size"), { inner: value / 100 }, merge)}
        />
      )}
      <FillField
        fill={shape.fill}
        optional
        disabled={disabled}
        onChange={(fill, merge) => set(t("Fill"), { fill }, merge)}
      />
      {shape.kind !== "line" && (
        <LineField
          label={t("Border")}
          line={shape.border}
          initial={BORDER}
          max={100}
          disabled={disabled}
          onChange={setBorder}
        />
      )}
    </Section>
  );
}
