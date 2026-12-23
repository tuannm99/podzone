import type { Art } from "../../core/document";
import { noAdjust, type Adjust } from "../../core/settings";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Check, NumberField, Row, Section, TextButton } from "../controls";
import { ColorField } from "../fields";

export function AdjustSection({ layer, disabled }: { layer: Art; disabled: boolean }) {
  const { pixels } = useDesk();
  const now = layer.adjust ?? noAdjust;
  const { overlay } = now;
  const sliders = [
    { field: "brightness", label: t("Brightness"), min: -100, max: 100, step: 1 },
    { field: "contrast", label: t("Contrast"), min: -100, max: 100, step: 1 },
    { field: "saturation", label: t("Saturation"), min: -100, max: 100, step: 1 },
    { field: "hue", label: t("Hue (°)"), min: -180, max: 180, step: 1 },
    { field: "gamma", label: t("Middle tones"), min: 0.1, max: 5, step: 0.05 },
  ] as const;
  function set(settings: Partial<Adjust>, merge = false) {
    const adjust = { ...now, ...settings };
    pixels.change(t("Adjust colors"), layer.id, () => ({ adjust }), merge);
  }
  return (
    <Section title={t("Adjust colors")}>
      {sliders.map(({ field, ...slider }) => (
        <NumberField
          key={field}
          {...slider}
          slider
          value={now[field]}
          disabled={disabled}
          onChange={(value, merge) => set({ [field]: value }, merge)}
        />
      ))}
      <Row two>
        <NumberField
          label={t("Black from")}
          min={0}
          max={now.white - 1}
          value={now.black}
          disabled={disabled}
          onChange={(black) => set({ black })}
        />
        <NumberField
          label={t("White from")}
          min={now.black + 1}
          max={255}
          value={now.white}
          disabled={disabled}
          onChange={(white) => set({ white })}
        />
      </Row>
      <Check
        label={t("Invert")}
        checked={now.invert}
        disabled={disabled}
        onChange={(invert) => set({ invert })}
      />
      <Check
        label={t("Color overlay")}
        checked={!!overlay}
        disabled={disabled}
        onChange={(on) => set({ overlay: on ? { color: "#d62828", amount: 1 } : null })}
      />
      {overlay && (
        <>
          <ColorField
            label={t("Color of the overlay")}
            color={overlay.color}
            disabled={disabled}
            onChange={(color, merge) => set({ overlay: { ...overlay, color } }, merge)}
          />
          <NumberField
            label={t("Amount (%)")}
            min={0}
            max={100}
            slider
            value={overlay.amount * 100}
            disabled={disabled}
            onChange={(value, merge) =>
              set({ overlay: { ...overlay, amount: value / 100 } }, merge)
            }
          />
        </>
      )}
      <div className="flex flex-wrap gap-1">
        <TextButton disabled={disabled} onClick={() => set({ saturation: -100 })}>
          {t("Black and white")}
        </TextButton>
        {layer.adjust && (
          <TextButton disabled={disabled} onClick={() => set(noAdjust)}>
            {t("Original colors")}
          </TextButton>
        )}
      </div>
    </Section>
  );
}
