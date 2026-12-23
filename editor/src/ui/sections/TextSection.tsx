import { AlignCenter, AlignLeft, AlignRight, Italic } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { FONTS, MAX_ARC, MAX_TEXT, fontOf, withFont, type Line, type Text } from "../../core/art";
import { scaleBy } from "../../core/commands";
import type { TextLayer } from "../../core/document";
import { t } from "../../texts";
import { useDesk } from "../context";
import { Choose, Field, NumberField, Row, Section, ToolButton } from "../controls";
import { FillField, LineField } from "../fields";

const POINT_MM = 25.4 / 72;
const OUTLINE: Line = { width: 0.05, color: "#ffffff" };

export function TextSection({ layer, disabled }: { layer: TextLayer; disabled: boolean }) {
  const { editor } = useDesk();
  const { text } = layer;
  const font = fontOf(text.font);
  // In points, as in other programs.
  const layout = editor.fonts.get(text)?.layout;
  const size = layout ? layer.height / layout.height / POINT_MM : 0;
  const weights: Record<number, string> = {
    400: t("Regular"),
    700: t("Bold"),
    800: t("Extra bold"),
    900: t("Heavy"),
  };
  const alignments = [
    { align: "left", label: t("Lines to the left"), icon: AlignLeft },
    { align: "center", label: t("Lines in the middle"), icon: AlignCenter },
    { align: "right", label: t("Lines to the right"), icon: AlignRight },
  ] as const;

  const set = (label: string, settings: Partial<Text>, merge = false) =>
    editor.changeText(label, layer.id, (old) => ({ ...old, ...settings }), merge);

  function setSize(points: number) {
    if (!size) return;
    editor.change(t("Size"), (place, ids, area) => scaleBy(place, ids, layer, points / size, area));
  }

  return (
    <Section title={t("Text")} open>
      <Content layer={layer} disabled={disabled} />
      <Row>
        <Field label={t("Font")} className="col-span-2">
          <Choose
            value={text.font}
            options={FONTS.map(({ id, name }) => ({ value: id, label: name }))}
            disabled={disabled}
            onChange={(id) => editor.changeText(t("Font"), layer.id, (old) => withFont(old, id))}
          />
        </Field>
        <NumberField
          label={t("Size (pt)")}
          min={1}
          max={5000}
          value={size}
          disabled={disabled}
          onChange={setSize}
        />
        {font.weights.length > 1 && (
          <Field label={t("Weight")} className="col-span-2">
            <Choose
              value={String(text.weight)}
              options={font.weights.map((weight) => ({
                value: String(weight),
                label: weights[weight] ?? String(weight),
              }))}
              disabled={disabled}
              onChange={(weight) => set(t("Weight"), { weight: Number(weight) })}
            />
          </Field>
        )}
        {font.italic && (
          <ToolButton
            icon={Italic}
            label={t("Italic")}
            pressed={text.italic}
            disabled={disabled}
            onClick={() => set(t("Italic"), { italic: !text.italic })}
          />
        )}
      </Row>
      <div className="flex gap-1" role="group" aria-label={t("Alignment of the lines")}>
        {alignments.map(({ align, label, icon }) => (
          <ToolButton
            key={align}
            icon={icon}
            label={label}
            pressed={text.align === align}
            disabled={disabled}
            onClick={() => set(t("Align the lines"), { align })}
          />
        ))}
      </div>
      <Row two>
        <NumberField
          label={t("Spacing (%)")}
          min={-20}
          max={200}
          value={text.letterSpacing * 100}
          disabled={disabled}
          onChange={(value) => set(t("Letter spacing"), { letterSpacing: value / 100 })}
        />
        <NumberField
          label={t("Line height")}
          min={0.5}
          max={3}
          step={0.05}
          value={text.lineHeight}
          disabled={disabled}
          onChange={(lineHeight) => set(t("Line height"), { lineHeight })}
        />
      </Row>
      <NumberField
        label={t("Arc (°)")}
        min={-MAX_ARC}
        max={MAX_ARC}
        slider
        value={text.arc}
        disabled={disabled}
        onChange={(arc, merge) => set(t("Arc"), { arc }, merge)}
      />
      <FillField
        label={t("Color of the text")}
        fill={text.fill}
        disabled={disabled}
        onChange={(fill, merge) => fill && set(t("Color"), { fill }, merge)}
      />
      <LineField
        label={t("Outline")}
        unit={t("% of the size")}
        line={text.outline}
        initial={OUTLINE}
        factor={100}
        min={0.5}
        step={0.5}
        max={50}
        disabled={disabled}
        onChange={(outline, merge) => set(t("Outline"), { outline }, merge)}
      />
    </Section>
  );
}

/** What is typed shows at once, also while its font is loading. An empty text is not kept. */
function Content({ layer, disabled }: { layer: TextLayer; disabled: boolean }) {
  const { editor } = useDesk();
  const [typed, setTyped] = useState<string>();
  const ref = useRef<HTMLTextAreaElement>(null);
  const wanted = editor.textToType.value === layer.id;
  useEffect(() => {
    if (!wanted) return;
    editor.textToType.value = "";
    ref.current?.select();
  }, [wanted, editor]);
  return (
    <textarea
      ref={ref}
      className="min-h-16 w-full resize-y rounded-md border border-input bg-background px-2 py-1.5 text-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
      aria-label={t("Text")}
      maxLength={MAX_TEXT}
      value={typed ?? layer.text.content}
      disabled={disabled}
      onChange={(event) => {
        const content = event.target.value;
        setTyped(content);
        editor.changeText(t("Type"), layer.id, (text) => ({ ...text, content }), true);
      }}
      onBlur={() => setTyped(undefined)}
    />
  );
}
