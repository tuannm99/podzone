import { ApiErrorMessage, useCanAccessEntity, useRecords } from "@metap/platform-ui";
import { Badge, buttonVariants, EmptyState, SectionCard } from "@metap/ui";
import { Loading } from "../Loading";
import { useText } from "../useText";
import { DesignImages } from "./images";

const REVISIONS = "pod.revisions";

/** What is printed on a product. Work on it happens in the design editor, an app of its own. */
export function ProductDesign({ product }: { product: string }) {
  const text = useText();
  const mayDesign = useCanAccessEntity("pod.designs", "update");
  const newest = { sort: "-createdAt" };
  const last = useRecords(REVISIONS, { productId: product }, 1, true, newest);
  const approved = useRecords(REVISIONS, { productId: product, status: "approved" }, 1);
  const error = last.error ?? approved.error;
  if (error) return <ApiErrorMessage error={error} />;
  if (!last.data || !approved.data) return <Loading />;

  const inUse = approved.data[0];
  const shown = inUse ?? last.data[0];
  const link = (
    <a
      href={`/editor/products/${product}`}
      className={buttonVariants({ variant: "default", size: "sm" })}
    >
      {text(mayDesign ? "openEditor" : "viewDesign")}
    </a>
  );
  if (!shown) {
    return <EmptyState title={text("noDesign")} description={text("noDesignHint")} action={link} />;
  }
  let note: "designInUse" | "newerDesign" | "designNotApproved" = "designNotApproved";
  if (inUse) note = last.data[0]?.id === inUse.id ? "designInUse" : "newerDesign";
  return (
    <SectionCard title={text("design")} actions={link}>
      <p className="mb-4 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        {inUse ? <Badge variant="success">{text("approved")}</Badge> : null}
        {text(note)}
      </p>
      <DesignImages revision={shown.id} />
    </SectionCard>
  );
}
