import { useTranslation } from "react-i18next";
import type { Text } from "./texts";

export function useText() {
  const { t } = useTranslation();
  return (key: Text, values: Record<string, string> = {}) => t(`podzone.${key}`, values);
}
