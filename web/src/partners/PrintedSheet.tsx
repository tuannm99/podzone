import { useLocale } from "@metap/platform-ui";
import { useEffect } from "react";
import { createPortal } from "react-dom";
import { countryName } from "../orders/draft";
import { useText } from "../useText";
import type { SheetWork } from "./sheet";

/** Prints one page for each piece of work. The screen shows nothing of it. */
export function PrintedSheet({ work, onDone }: { work: SheetWork[]; onDone: () => void }) {
  const text = useText();
  const { locale } = useLocale();
  useEffect(() => {
    window.addEventListener("afterprint", onDone);
    window.print();
    return () => window.removeEventListener("afterprint", onDone);
    // Printing starts once, when the sheet appears.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return createPortal(
    <div className="printed-sheet bg-white text-sm text-black">
      {work.map(({ address, ...one }) => (
        <section key={one.id} className="break-after-page p-8">
          <p className="text-xs">
            {text("reference")}: {one.id}
          </p>
          <h1 className="mt-4 text-xs uppercase">{text("shipTo")}</h1>
          <address className="mt-1 whitespace-pre-line text-lg not-italic">
            {[
              one.customerName,
              address.line1,
              address.line2,
              [address.city, address.region, address.postalCode].filter(Boolean).join(", "),
              countryName(address.country, locale),
              address.phone,
            ]
              .filter(Boolean)
              .join("\n")}
          </address>
          {one.shipBy ? (
            <p className="mt-4">
              {text("shipBy")}: {new Date(one.shipBy).toLocaleDateString(locale)}
            </p>
          ) : null}
          {/* For paper: black lines and no colors of the app. */}
          {/* oxlint-disable-next-line react/forbid-elements */}
          <table className="mt-6 w-full border-collapse text-left">
            <thead>
              <tr className="border-b border-black">
                <th className="py-2 font-medium">SKU</th>
                <th className="py-2 font-medium">{text("products")}</th>
                <th className="py-2 text-right font-medium">{text("quantity")}</th>
              </tr>
            </thead>
            <tbody>
              {one.lines.map((line) => (
                <tr key={line.sku} className="border-b border-gray-300">
                  <td className="py-2">{line.sku}</td>
                  <td className="py-2">
                    {[line.title, line.color, line.size].filter(Boolean).join(" / ")}
                  </td>
                  <td className="py-2 text-right text-lg font-medium">{line.quantity}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ))}
    </div>,
    document.body,
  );
}
