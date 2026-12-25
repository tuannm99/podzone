import type { ReactNode } from "react";
import { SHAPES } from "../core/art";
import { WARPS } from "../core/warp";
import { nameOfShape, nameOfWarp } from "../names";
import type { MaskKind } from "../state/pixelTools";
import { t } from "../texts";
import { Check, Choose, NumberInput, TextButton, type Choice } from "./controls";
import { useDesk } from "./context";
import { ColorField } from "./fields";
import { maskOps } from "./sections/MaskSection";

function Option({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex flex-none items-center gap-1.5">
      {label}
      {children}
    </label>
  );
}

const numbers = "w-20";

/** The settings of the tool. Always there, so that the design does not jump when a tool is chosen. */
export function ToolOptions() {
  return (
    <div className="flex min-h-[3.25rem] items-center gap-3 overflow-x-auto whitespace-nowrap border-b border-border px-3 py-1.5 text-sm text-muted-foreground">
      <OptionsOfTool />
    </div>
  );
}

function OptionsOfTool() {
  const { editor, stage, pixels } = useDesk();
  switch (stage.tool.value) {
    case "move":
      return t("Click selects, Shift adds, a double click goes into a group or a text.");
    case "hand":
      return t("Drag to look around.");
    case "text":
      return (
        <>
          <span>{t("Click on the product where the text should be, or")}</span>
          <TextButton
            onClick={() => {
              void editor.addText();
              stage.tool.value = "move";
            }}
          >
            {t("Add it in the middle")}
          </TextButton>
        </>
      );
    case "shape":
      return (
        <>
          <Option label={t("Shape")}>
            <Choose
              className="w-auto"
              value={stage.shapeKind.value}
              options={SHAPES.map((kind) => ({ value: kind, label: nameOfShape(kind) }))}
              onChange={(kind) => (stage.shapeKind.value = kind)}
            />
          </Option>
          <span>{t("Drag on the product, or")}</span>
          <TextButton
            onClick={() => {
              editor.addShape(stage.shapeKind.value);
              stage.tool.value = "move";
            }}
          >
            {t("Add it in the middle")}
          </TextButton>
        </>
      );
    case "pen":
      return <PenOptions />;
    case "crop":
      return editor.settledSingle.value?.type === "image"
        ? t("Drag the edges of the picture. The rest is hidden and can come back.")
        : t("Click on a picture to crop it.");
    case "brush":
      return (
        <>
          <LineOptions />
          <Option label={t("Opacity (%)")}>
            <NumberInput
              className={numbers}
              min={1}
              max={100}
              value={pixels.opacity.value * 100}
              onDone={(value) => (pixels.opacity.value = value / 100)}
            />
          </Option>
          <div className="flex-none">
            <ColorField
              label={t("Color of the brush")}
              color={pixels.brushColor()}
              onChange={(color) => (pixels.color.value = color)}
            />
          </div>
        </>
      );
    case "eraser":
      return (
        <>
          <LineOptions />
          <Check
            label={t("Bring back (Alt)")}
            checked={pixels.restore.value}
            onChange={(restore) => (pixels.restore.value = restore)}
          />
        </>
      );
    case "wand":
      return (
        <>
          <Option label={t("Tolerance")}>
            <NumberInput
              className={numbers}
              min={0}
              max={100}
              value={pixels.tolerance.value}
              onDone={(value) => (pixels.tolerance.value = value)}
            />
          </Option>
          <Check
            label={t("Everywhere")}
            checked={pixels.everywhere.value}
            onChange={(everywhere) => (pixels.everywhere.value = everywhere)}
          />
          <TextButton onClick={() => pixels.removeBackground()}>
            {t("Remove background")}
          </TextButton>
          <TextButton disabled={!!editor.busy.value} onClick={() => void pixels.cutOut()}>
            {t("Cut out the subject")}
          </TextButton>
          <span>{t("Click on a color of a picture to take it away. Alt brings it back.")}</span>
        </>
      );
    case "mask":
      return <MaskOptions />;
    case "retouch":
      return <RetouchOptions />;
    case "warp":
      return <WarpOptions />;
  }
}

function LineOptions() {
  const { pixels } = useDesk();
  return (
    <>
      <Option label={t("Size (mm)")}>
        <NumberInput
          className={numbers}
          min={0.5}
          max={200}
          step={0.5}
          title={t("[ and ] make it smaller and larger")}
          value={pixels.size.value}
          onDone={(value) => (pixels.size.value = value)}
        />
      </Option>
      <Option label={t("Hardness (%)")}>
        <NumberInput
          className={numbers}
          min={0}
          max={100}
          value={pixels.hardness.value * 100}
          onDone={(value) => (pixels.hardness.value = value / 100)}
        />
      </Option>
    </>
  );
}

function PenOptions() {
  const { pen } = useDesk();
  return (
    <>
      <Option label={t("Make")}>
        <Choose
          className="w-auto"
          value={pen.purpose.value}
          options={[
            { value: "shape", label: t("a shape") },
            { value: "mask", label: t("a mask of the selected layer") },
          ]}
          onChange={(purpose) => (pen.purpose.value = purpose)}
        />
      </Option>
      {pen.purpose.value === "shape" ? (
        <Option label={t("Line (mm)")}>
          <NumberInput
            className={numbers}
            min={0.1}
            max={50}
            step={0.1}
            value={pen.width.value}
            onDone={(value) => (pen.width.value = value)}
          />
        </Option>
      ) : (
        <MaskDoes />
      )}
      {pen.drawing.value ? (
        <>
          <TextButton onClick={() => pen.finish(false)}>{t("Finish (Enter)")}</TextButton>
          <TextButton onClick={() => pen.finish(true)}>{t("Close")}</TextButton>
          <span>{t("Drag for a curve. Click on the first point to close.")}</span>
        </>
      ) : (
        <span>
          {pen.path.value
            ? t(
                "Drag the points. Click on the line adds one, a double click bends or straightens one, and Alt removes it.",
              )
            : t("Click for corners, drag for curves.")}
        </span>
      )}
    </>
  );
}

function MaskDoes() {
  const { pixels } = useDesk();
  return (
    <Option label={t("Do")}>
      <Choose
        className="w-auto"
        value={pixels.maskOp.value}
        options={maskOps()}
        onChange={(op) => (pixels.maskOp.value = op)}
      />
    </Option>
  );
}

function MaskOptions() {
  const { pixels } = useDesk();
  const kinds: Choice<MaskKind>[] = [
    { value: "rectangle", label: t("Rectangle") },
    { value: "ellipse", label: t("Ellipse") },
    { value: "lasso", label: t("Lasso") },
    { value: "subject", label: t("Subject") },
  ];
  return (
    <>
      <Option label={t("With")}>
        <Choose
          className="w-auto"
          value={pixels.maskKind.value}
          options={kinds}
          onChange={(kind) => (pixels.maskKind.value = kind)}
        />
      </Option>
      <MaskDoes />
      <span>
        {pixels.maskKind.value === "subject"
          ? t("Drag a box around the subject of a photo.")
          : t("Drag over the selected layer.")}
      </span>
    </>
  );
}

function RetouchOptions() {
  const { pixels } = useDesk();
  return (
    <>
      <Option label={t("Do")}>
        <Choose
          className="w-auto"
          value={pixels.retouchKind.value}
          options={[
            { value: "heal", label: t("Heal") },
            { value: "clone", label: t("Clone") },
          ]}
          onChange={(kind) => (pixels.retouchKind.value = kind)}
        />
      </Option>
      <LineOptions />
      {pixels.hasSource() && (
        <TextButton onClick={() => pixels.forgetSource()}>{t("Forget the source")}</TextButton>
      )}
      <span>
        {pixels.retouchKind.value === "heal"
          ? t("Draw over a mistake. Alt and a click choose what to repair it with.")
          : t("Hold Alt and click on the part to copy from, then draw.")}
      </span>
    </>
  );
}

function WarpOptions() {
  const { editor, pixels } = useDesk();
  const layer = editor.settledSingle.value;
  return (
    <>
      <Option label={t("Form")}>
        <Choose
          className="w-auto"
          value={layer?.warp ? pixels.warpKind.value : ""}
          placeholder={t("None")}
          options={WARPS.map((kind) => ({ value: kind, label: nameOfWarp(kind) }))}
          onChange={(kind) => pixels.warp(kind, pixels.bend.value)}
        />
      </Option>
      <Option label={t("Bend (%)")}>
        <NumberInput
          className={numbers}
          min={-100}
          max={100}
          step={5}
          value={pixels.bend.value}
          onDone={(bend) => pixels.warp(pixels.warpKind.value, bend)}
        />
      </Option>
      <TextButton onClick={() => pixels.unwarp()}>{t("Straighten")}</TextButton>
      <span>{layer ? t("Drag the points of the net.") : t("Click on a layer to bend it.")}</span>
    </>
  );
}
