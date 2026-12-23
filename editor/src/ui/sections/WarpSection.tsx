import { useState } from "react";
import type { Art } from "../../core/document";
import { flatWarp } from "../../core/settings";
import { WARPS, moveControl } from "../../core/warp";
import { nameOfWarp } from "../../names";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Choose, Field, NumberField, Row, Section, TextButton } from "../controls";

const POINTS = Array.from({ length: 16 }, (_, index) => index);

/** How a layer is bent. The warp tool moves the same points on the stage. */
export function WarpSection({ layer, disabled }: { layer: Art; disabled: boolean }) {
  const { pixels } = useDesk();
  const [point, setPoint] = useState(0);
  const warp = layer.warp ?? flatWarp;
  const at = { x: warp[point * 2], y: warp[point * 2 + 1] };
  function move(to: { x: number; y: number }) {
    const moved = moveControl(warp, point, to);
    pixels.change(t("Warp"), layer.id, () => ({ warp: moved }));
  }
  return (
    <Section title={t("Warp")}>
      <Row two>
        <Field label={t("Form")}>
          <Choose
            value={layer.warp ? pixels.warpKind.value : ""}
            placeholder={t("None")}
            options={WARPS.map((kind) => ({ value: kind, label: nameOfWarp(kind) }))}
            disabled={disabled}
            onChange={(kind) => pixels.warp(kind, pixels.bend.value)}
          />
        </Field>
        <NumberField
          label={t("Bend (%)")}
          min={-100}
          max={100}
          slider
          value={pixels.bend.value}
          disabled={disabled}
          onChange={(bend, merge) => pixels.warp(pixels.warpKind.value, bend, merge)}
        />
      </Row>
      <Row>
        <Field label={t("Point")}>
          <Choose
            value={String(point)}
            options={POINTS.map((index) => ({
              value: String(index),
              label: t("Row {row}, column {column}", {
                row: Math.floor(index / 4) + 1,
                column: (index % 4) + 1,
              }),
            }))}
            disabled={disabled}
            onChange={(index) => setPoint(Number(index))}
          />
        </Field>
        <NumberField
          label="X (%)"
          min={-100}
          max={200}
          value={at.x * 100}
          disabled={disabled}
          onChange={(value) => move({ x: value / 100, y: at.y })}
        />
        <NumberField
          label="Y (%)"
          min={-100}
          max={200}
          value={at.y * 100}
          disabled={disabled}
          onChange={(value) => move({ x: at.x, y: value / 100 })}
        />
      </Row>
      {layer.warp && (
        <TextButton disabled={disabled} onClick={() => pixels.unwarp()}>
          {t("Remove the warp")}
        </TextButton>
      )}
    </Section>
  );
}
