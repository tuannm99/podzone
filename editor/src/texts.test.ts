import { expect, it } from "vitest";
import { setLanguage, t } from "./texts";
import { vi } from "./vi";

it("fills in the values in both languages", () => {
  expect(t("Delete {name}", { name: "a.png" })).toBe("Delete a.png");
  setLanguage("vi");
  expect(t("Delete {name}", { name: "a.png" })).toBe("Xoá a.png");
  setLanguage("en");
});

it("has the same values in both languages", () => {
  const values = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort();
  for (const [english, vietnamese] of Object.entries(vi)) {
    expect(values(vietnamese), english).toEqual(values(english));
  }
});
