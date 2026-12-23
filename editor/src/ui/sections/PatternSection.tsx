import type { Art } from "../../core/document";
import type { Pattern } from "../../core/settings";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Check, NumberField, Row, Section } from "../controls";

const FIRST: Pattern = { gapX: 10, gapY: 10, shift: 0.5 };

/** How a layer goes on outside of its box, or stays in that of another one. */
export function PatternSection({ layer, disabled }: { layer: Art; disabled: boolean }) {
  const { pixels } = useDesk();
  const { pattern, clip } = layer;
  const set = (next: Pattern | undefined) =>
    pixels.change(t("Pattern"), layer.id, () => ({ pattern: next }));
  return (
    <Section title={t("Pattern and clipping")} open={!!pattern || !!clip}>
      <Check
        label={t("Repeat over the whole print area")}
        checked={!!pattern}
        disabled={disabled}
        onChange={(on) => set(on ? FIRST : undefined)}
      />
      {pattern && (
        <Row>
          <NumberField
            label={t("Gap across")}
            min={0}
            max={1000}
            value={pattern.gapX}
            disabled={disabled}
            onChange={(gapX) => set({ ...pattern, gapX })}
          />
          <NumberField
            label={t("Gap down")}
            min={0}
            max={1000}
            value={pattern.gapY}
            disabled={disabled}
            onChange={(gapY) => set({ ...pattern, gapY })}
          />
          <NumberField
            label={t("Shift (%)")}
            min={0}
            max={100}
            value={pattern.shift * 100}
            disabled={disabled}
            onChange={(value) => set({ ...pattern, shift: value / 100 })}
          />
        </Row>
      )}
      <Check
        label={t("Show only on the layer below")}
        checked={!!clip}
        disabled={disabled}
        onChange={(on) => pixels.change(t("Clip"), layer.id, () => ({ clip: on || undefined }))}
      />
    </Section>
  );
}
