/** Parts of a condition in the query language of metap. */

export const quoted = (value: string) => `"${value.replace(/["\\]/g, "\\$&")}"`;

export const oneOf = (field: string, values: string[]) =>
  `${field} IN (${values.map(quoted).join(", ")})`;

/** Joins conditions. Those that are undefined are left out. */
export const all = (...conditions: (string | undefined)[]) =>
  conditions.filter(Boolean).join(" AND ");

/** Splits a long list, so that the address of a request stays short. */
export function chunks<T>(values: T[], size: number): T[][] {
  return Array.from({ length: Math.ceil(values.length / size) }, (_, index) =>
    values.slice(index * size, (index + 1) * size),
  );
}
