import { cropTo } from "../../core/commands";
import type { ImageLayer } from "../../core/document";
import { MAX_CROP, noCrop, type Crop } from "../../core/settings";
import { t } from "../../texts";
import { useDesk } from "../context";
import { NumberField, Row, Section, TextButton } from "../controls";

export function CropSection({ layer, disabled }: { layer: ImageLayer; disabled: boolean }) {
  const { editor } = useDesk();
  const crop = layer.crop ?? noCrop;
  const sides: { side: keyof Crop; other: keyof Crop; label: string }[] = [
    { side: "left", other: "right", label: t("Left (%)") },
    { side: "right", other: "left", label: t("Right (%)") },
    { side: "top", other: "bottom", label: t("Top (%)") },
    { side: "bottom", other: "top", label: t("Bottom (%)") },
  ];
  const commit = (next: Crop) =>
    editor.change(t("Crop"), (place, _, area) => cropTo(place, layer.id, next, area));
  return (
    <Section title={t("Crop")}>
      <Row two>
        {sides.map(({ side, other, label }) => (
          <NumberField
            key={side}
            label={label}
            min={0}
            max={(MAX_CROP - crop[other]) * 100}
            step={0.5}
            value={crop[side] * 100}
            disabled={disabled}
            onChange={(value) => commit({ ...crop, [side]: value / 100 })}
          />
        ))}
      </Row>
      {layer.crop && (
        <TextButton disabled={disabled} onClick={() => commit(noCrop)}>
          {t("Show the whole picture")}
        </TextButton>
      )}
    </Section>
  );
}
