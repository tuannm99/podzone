import {
  AlignCenterHorizontal,
  AlignCenterVertical,
  AlignEndHorizontal,
  AlignEndVertical,
  AlignHorizontalDistributeCenter,
  AlignStartHorizontal,
  AlignStartVertical,
  AlignVerticalDistributeCenter,
  FlipHorizontal2,
  FlipVertical2,
  Maximize,
  X,
  type LucideIcon,
} from "lucide-react";
import { Slider } from "@metap/ui";
import { useState } from "react";
import { distribute, flip, moveBy, scaleBy, setBox, turnBy, type Edge } from "../core/commands";
import { BLENDS, findLayer, type Art, type Box, type Guide, type Layer } from "../core/document";
import { round } from "../core/geometry";
import { capital, nameOfBlend, nameOfPlace } from "../names";
import { coverOf } from "../state/editor";
import { t } from "../texts";
import { useDesk } from "./context";
import { Check, Choose, Field, Note, NumberInput, TextButton, ToolButton } from "./controls";
import { AdjustSection } from "./sections/AdjustSection";
import { CropSection } from "./sections/CropSection";
import { EffectsSection } from "./sections/EffectsSection";
import { MaskSection } from "./sections/MaskSection";
import { PatternSection } from "./sections/PatternSection";
import { ShapeSection } from "./sections/ShapeSection";
import { TextSection } from "./sections/TextSection";
import { WarpSection } from "./sections/WarpSection";

/** Numbers and settings of what is selected, or of the side when nothing is. */
export function PropertiesPanel() {
  const { editor } = useDesk();
  const box = editor.settledBox.value;
  const art = editor.settledSingle.value;
  // Opacity and blend mode are settings of the selected layers, not of what is in them.
  const [id] = editor.selection.value;
  const first = id ? findLayer(editor.settled.value.layers, id) : undefined;
  return (
    <div className="flex flex-col gap-3">
      {box && <BoxFields box={box} />}
      {box && <Arrange />}
      {/* The sections of another layer start afresh. */}
      {art && <Sections key={art.id} art={art} />}
      {first ? <LayerFields layer={first} /> : <SideFields />}
    </div>
  );
}

function useFixed() {
  const { editor } = useDesk();
  return editor.readOnly.value || editor.locked.value;
}

function BoxFields({ box }: { box: Box }) {
  const { editor } = useDesk();
  const [proportional, setProportional] = useState(true);
  const fixed = useFixed();
  const single = editor.settledSingle.value;
  // The position is that of the center, from the top left of the print area.
  const fields: { field: keyof Box; label: string }[] = [
    { field: "x", label: "X (mm)" },
    { field: "y", label: "Y (mm)" },
    { field: "rotation", label: t("Angle (°)") },
    { field: "width", label: t("Width (mm)") },
    { field: "height", label: t("Height (mm)") },
  ];
  function edit(field: keyof Box, value: number) {
    const by = value - box[field];
    editor.change(t("Change a number"), (place, ids, area) => {
      switch (field) {
        case "x":
          return moveBy(place, ids, { x: by, y: 0 }, area);
        case "y":
          return moveBy(place, ids, { x: 0, y: by }, area);
        case "rotation":
          return turnBy(place, ids, box, by, area);
        default: {
          const size = Math.max(value, 1);
          return single && !proportional
            ? setBox(place, single.id, { [field]: size }, area)
            : scaleBy(place, ids, box, size / box[field], area);
        }
      }
    });
  }
  return (
    <div className="grid grid-cols-3 items-end gap-2">
      {fields.map(({ field, label }) => (
        <Field key={field} label={label}>
          <NumberInput
            step={0.1}
            value={round(box[field])}
            disabled={fixed}
            onDone={(value) => edit(field, value)}
          />
        </Field>
      ))}
      {single && (
        <Check
          className="text-xs"
          label={t("Keep ratio")}
          checked={proportional}
          onChange={setProportional}
        />
      )}
    </div>
  );
}

function Arrange() {
  const { editor } = useDesk();
  const fixed = useFixed();
  const few = editor.selection.value.length < 3;
  const edges: { edge: Edge; label: string; icon: LucideIcon }[] = [
    { edge: "left", label: t("Align left"), icon: AlignStartVertical },
    { edge: "center", label: t("Align center"), icon: AlignCenterVertical },
    { edge: "right", label: t("Align right"), icon: AlignEndVertical },
    { edge: "top", label: t("Align top"), icon: AlignStartHorizontal },
    { edge: "middle", label: t("Align middle"), icon: AlignCenterHorizontal },
    { edge: "bottom", label: t("Align bottom"), icon: AlignEndHorizontal },
  ];
  const flipIt = (axis: "x" | "y") =>
    editor.change(t("Flip"), (place, ids, area) => flip(place, ids, axis, area));
  const distributeIt = (axis: "x" | "y") =>
    editor.change(t("Distribute"), (place, ids, area) => distribute(place, ids, axis, area));
  return (
    <div className="flex flex-wrap gap-0.5" role="group" aria-label={t("Arrange")}>
      {edges.map(({ edge, label, icon }) => (
        <ToolButton
          key={edge}
          icon={icon}
          label={label}
          disabled={fixed}
          onClick={() => editor.align(edge)}
        />
      ))}
      <ToolButton
        icon={AlignHorizontalDistributeCenter}
        label={t("Distribute horizontally")}
        disabled={fixed || few}
        onClick={() => distributeIt("x")}
      />
      <ToolButton
        icon={AlignVerticalDistributeCenter}
        label={t("Distribute vertically")}
        disabled={fixed || few}
        onClick={() => distributeIt("y")}
      />
      <ToolButton
        icon={FlipHorizontal2}
        label={t("Flip horizontally")}
        disabled={fixed}
        onClick={() => flipIt("x")}
      />
      <ToolButton
        icon={FlipVertical2}
        label={t("Flip vertically")}
        disabled={fixed}
        onClick={() => flipIt("y")}
      />
      <ToolButton
        icon={Maximize}
        label={t("Fit to the print area")}
        disabled={fixed || !editor.settledSingle.value}
        onClick={() => editor.fit()}
      />
    </div>
  );
}

function Sections({ art }: { art: Art }) {
  const props = { disabled: useFixed() };
  return (
    <>
      {art.type === "text" && <TextSection layer={art} {...props} />}
      {art.type === "shape" && <ShapeSection layer={art} {...props} />}
      {art.type === "image" && <CropSection layer={art} {...props} />}
      <MaskSection layer={art} {...props} />
      <AdjustSection layer={art} {...props} />
      <WarpSection layer={art} {...props} />
      <EffectsSection layer={art} {...props} />
      <PatternSection layer={art} {...props} />
    </>
  );
}

function LayerFields({ layer }: { layer: Layer }) {
  const { editor } = useDesk();
  const readOnly = editor.readOnly.value;
  const sides = (editor.template.value?.sides ?? []).filter(
    ({ name }) => name !== editor.sideName.value && editor.conflicts(name).length === 0,
  );
  const percent = Math.round(layer.opacity * 100);
  const setOpacity = (value: number) =>
    editor.configure(
      t("Opacity"),
      editor.selection.value,
      { opacity: Math.round(value) / 100 },
      true,
    );
  return (
    <>
      <div className="grid grid-cols-3 items-end gap-2 border-t border-border pt-3">
        <Field label={t("Opacity (%)")}>
          <NumberInput min={0} max={100} value={percent} disabled={readOnly} onDone={setOpacity} />
        </Field>
        <Field label={t("Blend mode")} className="col-span-2">
          <Choose
            value={layer.blend}
            options={BLENDS.map((blend) => ({ value: blend, label: nameOfBlend(blend) }))}
            disabled={readOnly}
            onChange={(blend) =>
              editor.configure(t("Blend mode"), editor.selection.value, { blend })
            }
          />
        </Field>
        <div className="col-span-3">
          <Slider
            aria-label={t("Opacity")}
            min={0}
            max={100}
            value={percent}
            disabled={readOnly}
            onValueChange={setOpacity}
          />
        </div>
        {sides.length > 0 && (
          <Field label={t("Copy to another side")} className="col-span-3">
            <Choose
              value=""
              placeholder={t("Choose a side")}
              options={sides.map(({ name }) => ({
                value: name,
                label: capital(nameOfPlace(name)),
              }))}
              disabled={readOnly}
              onChange={(side) => editor.copyTo(side)}
            />
          </Field>
        )}
      </div>
      {editor.locked.value && (
        <Note>{t("This layer is locked. Unlock it to move or delete it.")}</Note>
      )}
      <Quality />
    </>
  );
}

/** What the printer will say about the layer. */
function Quality() {
  const { editor } = useDesk();
  const layer = editor.settledSingle.value;
  if (!layer) return null;
  const cover = coverOf(layer, editor.area.value);
  // Text and shapes are sharp in every size.
  const dpi = layer.type === "image" ? editor.quality(layer) : Infinity;
  const [least, good] = [editor.minDpi.value, editor.warnDpi.value];
  return (
    <div role="status" className="flex flex-col gap-1">
      {cover === "outside" && (
        <Note className="text-destructive">{t("This layer is outside the print area.")}</Note>
      )}
      {cover === "cut" && <Note>{t("What is outside the print area will not be printed.")}</Note>}
      {dpi < least ? (
        <Note className="text-destructive">
          {t(
            "{dpi} DPI is too low to print. Make the picture smaller or use a larger file. It needs {least} DPI.",
            { dpi, least },
          )}
        </Note>
      ) : dpi < good ? (
        <Note>
          {t("{dpi} DPI. The print may look soft; {good} DPI or more is better.", { dpi, good })}
        </Note>
      ) : (
        dpi < Infinity && <Note>{t("{dpi} DPI. Good for printing.", { dpi })}</Note>
      )}
    </div>
  );
}

/** Of the shown side, when nothing is selected. */
function SideFields() {
  const { editor } = useDesk();
  const readOnly = editor.readOnly.value;
  const area = editor.area.value;
  const place = editor.settled.value;
  const changeGuides = (label: string, guides: Guide[]) =>
    editor.commit(label, { ...place, guides });
  const add = (axis: Guide["axis"]) =>
    changeGuides(t("Add a guide"), [
      ...place.guides,
      { axis, at: round((axis === "x" ? area.width : area.height) / 2) },
    ]);
  return (
    <>
      <Note>
        {t("Print area: {width} × {height} mm. Select a layer to change it.", {
          width: round(area.width),
          height: round(area.height),
        })}
      </Note>
      {editor.templates.value.length > 1 && (
        <Field label={t("Blank product")}>
          <Choose
            value={editor.template.value?.id ?? ""}
            options={editor.templates.value.map(({ id, name }) => ({ value: id, label: name }))}
            disabled={readOnly || !!editor.busy.value}
            onChange={(id) => void editor.chooseTemplate(id)}
          />
        </Field>
      )}
      <div className="flex flex-wrap gap-1" role="group" aria-label={t("Guides")}>
        <TextButton disabled={readOnly} onClick={() => add("x")}>
          {t("Vertical guide")}
        </TextButton>
        <TextButton disabled={readOnly} onClick={() => add("y")}>
          {t("Horizontal guide")}
        </TextButton>
      </div>
      {place.guides.map((guide, index) => (
        <div key={index} className="flex items-end gap-1">
          <Field
            className="flex-1"
            label={guide.axis === "x" ? t("From the left (mm)") : t("From the top (mm)")}
          >
            <NumberInput
              step={0.1}
              min={0}
              max={guide.axis === "x" ? area.width : area.height}
              value={guide.at}
              disabled={readOnly}
              onDone={(at) =>
                changeGuides(
                  t("Move a guide"),
                  place.guides.map((one, position) =>
                    position === index ? { ...one, at: round(at) } : one,
                  ),
                )
              }
            />
          </Field>
          <ToolButton
            icon={X}
            label={t("Remove the guide")}
            disabled={readOnly}
            onClick={() =>
              changeGuides(
                t("Remove a guide"),
                place.guides.filter((_, position) => position !== index),
              )
            }
          />
        </div>
      ))}
    </>
  );
}
