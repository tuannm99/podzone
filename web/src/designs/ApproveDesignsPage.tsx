import {
  ApiErrorMessage,
  invokeAction,
  useCanAccessEntity,
  useNavigationAdapter,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Badge,
  Button,
  buttonVariants,
  Checkbox,
  EmptyState,
  PageHeader,
  SectionCard,
} from "@metap/ui";
import { useQueries, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Loading } from "../Loading";
import { everyRecord } from "../everyRecord";
import { all, chunks, oneOf } from "../jql";
import { Results, useMany } from "../many";
import { BackLink } from "../orders/parts";
import { useText } from "../useText";
import { DesignImages, imagesOf, Needs } from "./images";
import { waitingRevisions } from "./waiting";

const REVISIONS = "pod.revisions";
const PRODUCTS = "pod.products";
const AT_ONCE = 10;

type Revision = { title: string; productId: string };

/** All designs that nobody has approved yet, to look at them and approve many at once. */
export function ApproveDesignsPage() {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayApprove = useCanAccessEntity(REVISIONS, "update");
  const { busy, run, each, results } = useMany();
  const [shown, setShown] = useState(AT_ONCE);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const { data, error } = useQuery({
    queryKey: ["records", REVISIONS, "waiting"],
    enabled: mayApprove,
    queryFn: readWaiting,
  });
  const visible = data?.waiting.slice(0, shown) ?? [];
  const images = useQueries({ queries: visible.map(({ id }) => imagesOf(id)) });

  if (!mayApprove) return <EmptyState title={text("nothingForYou")} />;

  const isReady = (index: number) => images[index]?.data?.needs.length === 0;
  const ready = visible.filter((_, index) => isReady(index));
  const picked = ready.filter((one) => chosen.has(one.id));

  const choose = (id: string, on: boolean) =>
    setChosen((before) => {
      const next = new Set(before);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });

  const approve = () =>
    run(() =>
      each(
        picked.map((one) => ({ id: one.data.productId, revision: one.id, title: one.data.title })),
        async ({ revision }) => {
          await invokeAction(REVISIONS, "approve", { id: revision, input: {} });
          return text("approved");
        },
        ({ title }) => title,
      ),
    );

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(PRODUCTS)}>{text("products")}</BackLink>
      <PageHeader
        className="mb-0"
        title={text("approveDesigns")}
        description={text("approveDesignsHint")}
        actions={
          <>
            <Button
              variant="outline"
              disabled={busy || ready.length === picked.length}
              onClick={() => setChosen(new Set(ready.map((one) => one.id)))}
            >
              {text("chooseReady")}
            </Button>
            <Button loading={busy} disabled={picked.length === 0} onClick={() => void approve()}>
              {text("approveMany", { number: String(picked.length) })}
            </Button>
          </>
        }
      />
      <Results entity={PRODUCTS} results={results} />
      {error ? <ApiErrorMessage error={error} /> : null}
      {!data && !error ? <Loading /> : null}
      {data?.waiting.length === 0 ? (
        <EmptyState title={text("noDesignWaits")} description={text("noDesignWaitsHint")} />
      ) : null}
      {visible.map(({ id, data: { title, productId } }, index) => {
        const answer = images[index]?.data;
        const waits = answer?.images.some((image) => image.status === "queued");
        return (
          <SectionCard
            key={id}
            title={title}
            actions={
              <div className="flex items-center gap-3">
                {data?.replaces.has(productId) ? (
                  <Badge variant="outline">{text("replacesOne")}</Badge>
                ) : null}
                <a
                  href={`/editor/products/${productId}`}
                  className={buttonVariants({ variant: "outline", size: "sm" })}
                >
                  {text("openEditor")}
                </a>
                <Checkbox
                  aria-label={text("chooseOne", { name: title })}
                  checked={isReady(index) && chosen.has(id)}
                  disabled={busy || !isReady(index)}
                  onCheckedChange={(on) => choose(id, on === true)}
                />
              </div>
            }
          >
            {answer && !waits && answer.needs.length > 0 ? <Needs needs={answer.needs} /> : null}
            <DesignImages revision={id} />
          </SectionCard>
        );
      })}
      {data && data.waiting.length > shown ? (
        <Button variant="outline" onClick={() => setShown(shown + AT_ONCE)}>
          {text("showMore")}
        </Button>
      ) : null}
    </div>
  );
}

type Waiting = {
  waiting: ApiRecord<Revision>[];
  /** Products that have an approved design already. */
  replaces: Set<string>;
};

async function readWaiting(): Promise<Waiting> {
  const made = await everyRecord<Revision>(REVISIONS, 'status = "made"', ["productId"]);
  const approved: ApiRecord<Revision>[] = [];
  for (const products of chunks([...new Set(made.map((one) => one.data.productId))], 25)) {
    approved.push(
      ...(await everyRecord<Revision>(
        REVISIONS,
        all('status = "approved"', oneOf("productId", products)),
      )),
    );
  }
  const isArchived = (one: ApiRecord<Revision>) =>
    (one.expanded?.productId?.data as { status?: string } | undefined)?.status === "archived";
  return {
    waiting: waitingRevisions(made, approved).filter((one) => !isArchived(one)),
    replaces: new Set(approved.map((one) => one.data.productId)),
  };
}
