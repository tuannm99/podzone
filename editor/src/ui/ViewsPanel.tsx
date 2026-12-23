import { capital, nameOfView } from "../names";
import { t } from "../texts";
import { cn } from "./cn";
import { useDesk } from "./context";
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
            <button
              type="button"
              className={cn(
                "block w-full rounded-lg border-2 border-transparent focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring",
                stage.shownView.value === view.name && "border-primary",
              )}
              aria-label={t("Show: {name}", { name: label })}
              onClick={() => stage.showView(view)}
            >
              <ViewThumb view={view.name} />
            </button>
            <label className="flex items-center gap-1 pt-0.5">
              {choose && (
                <input
                  type="checkbox"
                  className="accent-primary"
                  checked={chosen}
                  disabled={!shown || fixed || editor.readOnly.value}
                  onChange={(event) => editor.chooseView(view.name, event.target.checked)}
                />
              )}
              {label}
            </label>
          </li>
        );
      })}
    </ul>
  );
}
