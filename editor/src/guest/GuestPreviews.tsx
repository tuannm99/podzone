import { useRef } from "react";
import { capital, nameOfColor, nameOfView } from "../names";
import { t } from "../texts";
import { useDesk } from "../ui/context";
import { Choose, Field, Note, TextButton } from "../ui/controls";
import { ViewThumb, type ThumbHandle } from "../ui/ViewThumb";

const SIZE = 1000;

/** Every photo of the product with the design, drawn in the browser, small and with a mark. */
export function GuestPreviews() {
  const { editor } = useDesk();
  return (
    <div className="flex flex-col gap-3">
      <Field label={t("Color of the product")} className="max-w-56">
        <Choose
          value={editor.colorName.value}
          options={(editor.template.value?.colors ?? []).map(({ name }) => ({
            value: name,
            label: nameOfColor(name),
          }))}
          onChange={(name) => (editor.colorName.value = name)}
        />
      </Field>
      <Note>{t("Small and with a mark. A store makes large photos and the print files.")}</Note>
      <ul className="grid grid-cols-2 gap-3">
        {editor.views.value.map(({ view }) => (
          <Preview key={view.name} name={view.name} />
        ))}
      </ul>
    </div>
  );
}

function Preview({ name }: { name: string }) {
  const thumb = useRef<ThumbHandle>(null);
  async function download() {
    const picture = await thumb.current?.picture();
    if (!picture) return;
    const link = document.createElement("a");
    link.href = URL.createObjectURL(picture);
    link.download = `${name}.jpg`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
  }
  return (
    <li className="flex flex-col gap-1 text-xs">
      <ViewThumb ref={thumb} view={name} size={SIZE} mark="podzone" />
      <div className="flex items-center justify-between gap-2">
        {capital(nameOfView(name))}
        <TextButton onClick={() => void download()}>{t("Download")}</TextButton>
      </div>
    </li>
  );
}
