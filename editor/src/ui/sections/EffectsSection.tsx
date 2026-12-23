import type { Line } from "../../core/art";
import type { Art } from "../../core/document";
import { noEffects, type Effects, type Glow, type Shadow } from "../../core/settings";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Check, NumberField, Row, Section } from "../controls";
import { ColorField, LineField } from "../fields";

const OUTLINE: Line = { width: 2, color: "#ffffff" };
const SHADOW: Shadow = { x: 2, y: 2, blur: 2, color: "#000000", opacity: 0.5 };
const GLOW: Glow = { size: 4, color: "#ffd166", opacity: 0.9 };

export function EffectsSection({ layer, disabled }: { layer: Art; disabled: boolean }) {
  const { pixels } = useDesk();
  const now = layer.effects ?? noEffects;
  const { shadow, glow } = now;
  function set(settings: Partial<Effects>, merge = false) {
    const effects = { ...now, ...settings };
    pixels.change(t("Effects"), layer.id, () => ({ effects }), merge);
  }
  return (
    <Section title={t("Effects")}>
      <LineField
        label={t("Outline around it")}
        line={now.outline}
        initial={OUTLINE}
        max={20}
        disabled={disabled}
        onChange={(outline, merge) => set({ outline }, merge)}
      />
      <Check
        label={t("Shadow")}
        checked={!!shadow}
        disabled={disabled}
        onChange={(on) => set({ shadow: on ? SHADOW : null })}
      />
      {shadow && (
        <>
          <Row>
            <NumberField
              label={t("Right (mm)")}
              min={-100}
              max={100}
              step={0.5}
              value={shadow.x}
              disabled={disabled}
              onChange={(x) => set({ shadow: { ...shadow, x } })}
            />
            <NumberField
              label={t("Down (mm)")}
              min={-100}
              max={100}
              step={0.5}
              value={shadow.y}
              disabled={disabled}
              onChange={(y) => set({ shadow: { ...shadow, y } })}
            />
            <NumberField
              label={t("Soft (mm)")}
              min={0}
              max={100}
              step={0.5}
              value={shadow.blur}
              disabled={disabled}
              onChange={(blur) => set({ shadow: { ...shadow, blur } })}
            />
          </Row>
          <NumberField
            label={t("Shadow opacity (%)")}
            min={0}
            max={100}
            slider
            value={shadow.opacity * 100}
            disabled={disabled}
            onChange={(value, merge) => set({ shadow: { ...shadow, opacity: value / 100 } }, merge)}
          />
          <ColorField
            label={t("Shadow color")}
            color={shadow.color}
            disabled={disabled}
            onChange={(color, merge) => set({ shadow: { ...shadow, color } }, merge)}
          />
        </>
      )}
      <Check
        label={t("Glow")}
        checked={!!glow}
        disabled={disabled}
        onChange={(on) => set({ glow: on ? GLOW : null })}
      />
      {glow && (
        <>
          <NumberField
            label={t("Glow (mm)")}
            min={0.5}
            max={30}
            step={0.5}
            slider
            value={glow.size}
            disabled={disabled}
            onChange={(size, merge) => set({ glow: { ...glow, size } }, merge)}
          />
          <NumberField
            label={t("Glow opacity (%)")}
            min={0}
            max={100}
            slider
            value={glow.opacity * 100}
            disabled={disabled}
            onChange={(value, merge) => set({ glow: { ...glow, opacity: value / 100 } }, merge)}
          />
          <ColorField
            label={t("Glow color")}
            color={glow.color}
            disabled={disabled}
            onChange={(color, merge) => set({ glow: { ...glow, color } }, merge)}
          />
        </>
      )}
      <NumberField
        label={t("Blur (mm)")}
        min={0}
        max={20}
        step={0.1}
        slider
        value={now.blur}
        disabled={disabled}
        onChange={(blur, merge) => set({ blur }, merge)}
      />
    </Section>
  );
}
