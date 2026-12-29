import { listRecords, type ApiRecord } from "@metap/platform-ui";

/** Every list gives this many in one page. */
const PAGE = 100;

/** All records that a condition finds, page by page. */
export async function everyRecord<T>(
  entity: string,
  jql: string,
  expand?: string[],
  sort?: string,
) {
  const found: ApiRecord<T>[] = [];
  let cursor: string | undefined;
  do {
    const { data, page } = await listRecords<T>(entity, {
      jql,
      expand,
      sort,
      limit: PAGE,
      cursor,
    });
    found.push(...data);
    cursor = page?.nextCursor ?? undefined;
  } while (cursor);
  return found;
}
