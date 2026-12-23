import { useAuth, useRecords } from "@metap/platform-ui";
import { Alert, Button, Select, Spinner, buttonVariants } from "@metap/ui";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { messageOf } from "../state/signals";
import { toLogin } from "../store/ProductPage";
import { t } from "../texts";
import { Note } from "../ui/controls";
import { takeFrom } from "./handOver";
import { Page } from "./Page";
import { trialStorage, type TrialWork } from "./storage";
import { takeOver } from "./takeOver";

/** In a workspace: makes a product out of the trial that opened this window. */
export function TakeOverPage() {
  const { status } = useAuth();
  // Null when there is none.
  const [work, setWork] = useState<TrialWork | null>();
  useEffect(() => {
    const look = async () => setWork((await trialStorage.work().catch(() => undefined)) ?? null);
    void look();
    const opener = window.opener as Window | null;
    return opener ? takeFrom(opener, () => void look()) : undefined;
  }, []);

  if (work === undefined || status === "unknown") return <Spinner />;
  return (
    <Page title={t("The design of your trial")}>
      {!work ? (
        <Note>
          {window.opener
            ? t("Waiting for the design…")
            : t("There is no design from a trial here. Send it from the page of the trial.")}
        </Note>
      ) : status === "anonymous" ? (
        <>
          <p>{t("“{name}” is here. Sign in to put it in a store.", { name: work.name })}</p>
          <a className={buttonVariants()} href={toLogin()}>
            {t("Sign in")}
          </a>
        </>
      ) : (
        <ChooseStore work={work} />
      )}
    </Page>
  );
}

function ChooseStore({ work }: { work: TrialWork }) {
  const navigate = useNavigate();
  const { data: stores, error } = useRecords<{ name: string }>("pod.stores", {}, 100);
  const [picked, setPicked] = useState<string>();
  const [progress, setProgress] = useState("");
  const [failure, setFailure] = useState("");
  const storeId = picked ?? work.taken?.storeId ?? stores?.[0]?.id ?? "";

  async function take() {
    setFailure("");
    try {
      const productId = await takeOver(work, storeId, setProgress);
      navigate(`/products/${productId}`, { replace: true });
    } catch (error) {
      setFailure(messageOf(error));
      setProgress("");
    }
  }
  if (error) return <Alert variant="destructive">{messageOf(error)}</Alert>;
  if (!stores) return <Spinner />;
  if (stores.length === 0) {
    return (
      <>
        <p>{t("You need a store first.")}</p>
        <a className={buttonVariants()} href="/records/pod.stores/new">
          {t("Make a store")}
        </a>
      </>
    );
  }
  return (
    <>
      <p>{t("Make a product out of “{name}”.", { name: work.name })}</p>
      <div className="w-full max-w-sm">
        <Select
          label={t("Store")}
          options={stores.map((store) => ({ value: store.id, label: store.data.name }))}
          value={storeId}
          disabled={!!progress}
          onValueChange={setPicked}
        />
      </div>
      {failure && <Alert variant="destructive">{failure}</Alert>}
      {progress && <Note role="status">{progress}</Note>}
      <Button loading={!!progress} onClick={() => void take()}>
        {t("Add it to this store")}
      </Button>
    </>
  );
}
