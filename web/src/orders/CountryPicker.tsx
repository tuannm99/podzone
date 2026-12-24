import { useLocale } from "@metap/platform-ui";
import { Autocomplete } from "@metap/ui";
import { useMemo } from "react";
import { useText } from "../useText";
import { COUNTRIES, countryName } from "./draft";

export function CountryPicker({
  label,
  value,
  onChange,
  error,
}: {
  label: string;
  value: string;
  onChange: (code: string) => void;
  error?: string;
}) {
  const text = useText();
  const { locale } = useLocale();
  const options = useMemo(
    () =>
      COUNTRIES.map((code) => ({
        value: code,
        label: `${countryName(code, locale)} (${code})`,
      })).sort((a, b) => a.label.localeCompare(b.label, locale)),
    [locale],
  );
  return (
    <Autocomplete
      label={label}
      placeholder={text("typeToSearch")}
      options={options}
      value={value || undefined}
      onValueChange={(code) => onChange(code ?? "")}
      error={error}
    />
  );
}
