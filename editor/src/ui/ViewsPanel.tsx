import { SelectableItem } from "@metap/ui";
import { capital, nameOfView } from "../names";
import { t } from "../texts";
import { useDesk } from "./context";
import { Check } from "./controls";
import { ViewThumb } from "./ViewThumb";

/** The photos of the product. With `choose` somebody says which the server makes. */
export function ViewsPanel({ choose }: { choose: boolean }) {
  const { editor, stage } = useDesk();
  return (
    <ul className="flex gap-2">
      {editor.views.value.map(({ view, chosen, shown, fixed }) => {
        const label = capital(nameOfView(view.name));
        return (
          <li key={view.name} className="w-[6.5rem] flex-none text-xs">
            <SelectableItem
              variant="tile"
              selected={stage.shownView.value === view.name}
              aria-label={t("Show: {name}", { name: label })}
              onPointerEnter={() => stage.expectView(view)}
              onPointerLeave={() => stage.expectView(undefined)}
              onClick={() => stage.showView(view)}
            >
              <ViewThumb view={view.name} />
            </SelectableItem>
            {choose ? (
              <Check
                className="min-h-6"
                label={label}
                checked={chosen}
                disabled={!shown || fixed || editor.readOnly.value}
                onChange={(checked) => editor.chooseView(view.name, checked)}
              />
            ) : (
              <span className="block pt-0.5">{label}</span>
            )}
          </li>
        );
      })}
    </ul>
  );
}
