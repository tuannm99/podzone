import { ColorInput, CommitInput } from "@metap/ui";
import { Pipette, X } from "lucide-react";
import { MAX_STOPS, colorsOfFill, solid, type Fill, type Line } from "../core/art";
import { t } from "../texts";
import { useDesk } from "./context";
import {
  Check,
  Choose,
  Field,
  NumberField,
  Row,
  TextButton,
  ToolButton,
  type Choice,
} from "./controls";

type EyeDropper = { open(): Promise<{ sRGBHex: string }> };
// Not every browser has it.
const { EyeDropper } = globalThis as { EyeDropper?: new () => EyeDropper };

/** `#rrggbb` from what somebody typed, such as `FFF`. */
export function colorIn(typed: string): string | undefined {
  const text = typed.trim().toLowerCase().replace(/^#?/, "#");
  const color = text.length === 4 ? text.replace(/[0-9a-f]/g, "$&$&") : text;
  return /^#[0-9a-f]{6}$/.test(color) ? color : undefined;
}

/** A color with a picker, its number, one from the screen, and those of the design. */
export function ColorField({
  label = t("Color"),
  color,
  disabled,
  onChange,
}: {
  label?: string;
  color: string;
  disabled?: boolean;
  onChange: (color: string, merge: boolean) => void;
}) {
  const { editor } = useDesk();
  const used = editor.usedColors.value;
  async function fromScreen() {
    try {
      const { sRGBHex } = await new EyeDropper!().open();
      onChange(sRGBHex.toLowerCase(), false);
    } catch {
      // Closed with Escape.
    }
  }
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1.5">
      <div className="flex items-center gap-1.5">
        <ColorInput
          density="compact"
          aria-label={label}
          value={color}
          disabled={disabled}
          onValueChange={(value) => onChange(value, true)}
        />
        <div className="min-w-0 flex-1">
          <CommitInput
            density="compact"
            maxLength={7}
            spellCheck={false}
            aria-label={t("{label} as a number", { label })}
            value={color}
            disabled={disabled}
            onCommit={(text) => {
              const typed = colorIn(text);
              if (typed) onChange(typed, false);
            }}
          />
        </div>
        {EyeDropper && (
          <ToolButton
            icon={Pipette}
            label={t("Take a color from the screen")}
            disabled={disabled}
            onClick={() => void fromScreen()}
          />
        )}
      </div>
      {used.length > 1 && (
        <div className="flex flex-wrap gap-1" role="group" aria-label={t("Colors of the design")}>
          {used.map((one) => (
            <button
              key={one}
              type="button"
              className="h-6 w-6 rounded-full border border-border focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
              style={{ backgroundColor: one }}
              aria-label={one}
              title={one}
              disabled={disabled}
              onClick={() => onChange(one, false)}
            />
          ))}
        </div>
      )}
    </div>
  );
}

type Kind = Fill["kind"] | "none";

/** One color or a gradient. */
export function FillField({
  label = t("Fill"),
  fill,
  optional = false,
  disabled,
  onChange,
}: {
  label?: string;
  fill: Fill | null;
  optional?: boolean;
  disabled?: boolean;
  onChange: (fill: Fill | null, merge: boolean) => void;
}) {
  const kinds: Choice<Kind>[] = [
    { value: "solid", label: t("One color") },
    { value: "linear", label: t("Gradient") },
    { value: "radial", label: t("Gradient from the middle") },
  ];
  if (optional) kinds.unshift({ value: "none", label: t("None") });

  function changeKind(kind: Kind) {
    const [first = "#1a1a1a", second] = colorsOfFill(fill);
    if (kind === "none") return onChange(null, false);
    if (kind === "solid") return onChange(solid(first), false);
    const stops =
      fill && fill.kind !== "solid"
        ? fill.stops
        : [
            { at: 0, color: first },
            { at: 1, color: second ?? (first === "#ffffff" ? "#1a1a1a" : "#ffffff") },
          ];
    onChange({ kind, angle: 90, stops }, false);
  }

  // The colors have equal distances.
  function changeStops(change: (colors: string[]) => string[]) {
    if (!fill || fill.kind === "solid") return;
    const colors = change(fill.stops.map((stop) => stop.color));
    const stops = colors.map((color, at) => ({ at: at / (colors.length - 1), color }));
    onChange({ ...fill, stops }, false);
  }

  return (
    <>
      <Field label={label}>
        <Choose
          value={fill?.kind ?? "none"}
          options={kinds}
          disabled={disabled}
          onChange={changeKind}
        />
      </Field>
      {fill?.kind === "solid" && (
        <ColorField
          label={label}
          color={fill.color}
          disabled={disabled}
          onChange={(color, merge) => onChange(solid(color), merge)}
        />
      )}
      {fill && fill.kind !== "solid" && (
        <>
          {fill.stops.map((stop, index) => (
            <div key={index} className="flex items-start gap-1">
              <ColorField
                label={t("{label}, color {number}", { label, number: index + 1 })}
                color={stop.color}
                disabled={disabled}
                onChange={(color, merge) =>
                  onChange(
                    {
                      ...fill,
                      stops: fill.stops.map((one, at) => (at === index ? { ...one, color } : one)),
                    },
                    merge,
                  )
                }
              />
              {fill.stops.length > 2 && (
                <ToolButton
                  icon={X}
                  label={t("Remove color {number}", { number: index + 1 })}
                  disabled={disabled}
                  onClick={() => changeStops((colors) => colors.filter((_, at) => at !== index))}
                />
              )}
            </div>
          ))}
          <Row two>
            {fill.kind === "linear" && (
              <NumberField
                label={t("Angle (°)")}
                min={-360}
                max={360}
                value={fill.angle}
                disabled={disabled}
                onChange={(angle) => onChange({ ...fill, angle }, false)}
              />
            )}
            {fill.stops.length < MAX_STOPS && (
              <TextButton
                disabled={disabled}
                onClick={() => changeStops((colors) => [...colors, colors[0]])}
              >
                {t("Add a color")}
              </TextButton>
            )}
          </Row>
        </>
      )}
    </>
  );
}

/** An outline or a border that can be switched off. */
export function LineField({
  label,
  line,
  initial,
  factor = 1,
  unit = "mm",
  min = 0.1,
  max,
  step = 0.1,
  disabled,
  onChange,
}: {
  label: string;
  line: Line | null;
  initial: Line;
  /** Shown numbers are the width times this factor. */
  factor?: number;
  unit?: string;
  min?: number;
  max: number;
  step?: number;
  disabled?: boolean;
  onChange: (line: Line | null, merge: boolean) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Check
        label={label}
        checked={!!line}
        disabled={disabled}
        onChange={(present) => onChange(present ? initial : null, false)}
      />
      {line && (
        <>
          <NumberField
            label={`${label} (${unit})`}
            min={min}
            max={max}
            step={step}
            slider
            value={line.width * factor}
            disabled={disabled}
            onChange={(value, merge) => onChange({ ...line, width: value / factor }, merge)}
          />
          <ColorField
            label={t("{label}, color", { label })}
            color={line.color}
            disabled={disabled}
            onChange={(color, merge) => onChange({ ...line, color }, merge)}
          />
        </>
      )}
    </div>
  );
}
