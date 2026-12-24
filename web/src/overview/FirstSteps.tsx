import { useCanAccessEntity, useNavigationAdapter, useRecords } from "@metap/platform-ui";
import { buttonVariants, SectionCard } from "@metap/ui";
import { useText } from "../useText";
import type { Text } from "../texts";

const STEPS: { entity: string; done: Record<string, string>; title: Text; hint: Text }[] = [
  { entity: "pod.stores", done: {}, title: "stepStore", hint: "stepStoreHint" },
  {
    entity: "pod.partners",
    done: { status: "active" },
    title: "stepPartner",
    hint: "stepPartnerHint",
  },
  {
    entity: "pod.products",
    done: { status: "active" },
    title: "stepProduct",
    hint: "stepProductHint",
  },
  { entity: "pod.orders", done: {}, title: "stepOrder", hint: "stepOrderHint" },
];

/** What a new workspace needs before the first order, with the next step to take. */
export function FirstSteps() {
  const text = useText();
  return (
    <SectionCard title={text("firstSteps")}>
      <ol className="flex flex-col divide-y divide-border">
        {STEPS.map((step, index) => (
          <Step key={step.entity} number={index + 1} {...step} />
        ))}
      </ol>
    </SectionCard>
  );
}

function Step({ number, entity, done, title, hint }: (typeof STEPS)[number] & { number: number }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayMake = useCanAccessEntity(entity, "create");
  const { data: made } = useRecords(entity, done, 1);
  const { data: any } = useRecords(entity, {}, 1);
  const isDone = (made ?? []).length > 0;
  // A product that is still a draft is opened, not made again.
  const started = !isDone && (any ?? []).length > 0;
  return (
    <li className="flex items-center gap-4 py-3">
      <span
        className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-sm ${
          isDone ? "bg-success text-success-foreground" : "border border-border"
        }`}
      >
        {isDone ? "✓" : number}
      </span>
      <div className="flex-1">
        <p className="text-sm font-medium">{text(title)}</p>
        <p className="text-xs text-muted-foreground">{text(hint)}</p>
      </div>
      {!isDone && mayMake && made ? (
        <nav.Link
          to={started ? nav.toRecordList(entity) : nav.toNewRecord(entity)}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          {text("open")}
        </nav.Link>
      ) : null}
    </li>
  );
}
