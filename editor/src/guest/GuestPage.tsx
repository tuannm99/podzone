import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Input,
  Spinner,
} from "@metap/ui";
import { useLocale } from "@metap/platform-ui";
import { effect } from "@preact/signals-react";
import { useSignals } from "@preact/signals-react/runtime";
import { useQuery } from "@tanstack/react-query";
import { Timer } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { baseDomain, originOf, toAddress } from "../address";
import { listBlanks } from "../api";
import { messageOf } from "../state/signals";
import { t } from "../texts";
import { cn } from "../ui/cn";
import { makeDesk } from "../ui/context";
import { Note } from "../ui/controls";
import { DesignEditor, usePanel } from "../ui/DesignEditor";
import { PictureGrid, UploadPicture } from "../ui/Pictures";
import { GuestHome } from "./GuestHome";
import { GuestPreviews } from "./GuestPreviews";
import { giveTo, isUsed } from "./handOver";
import { Page } from "./Page";
import { KEEP_MS } from "./storage";

const WARN_SECONDS = 5 * 60;

function useKeptUntil(home: GuestHome): string {
  const { locale } = useLocale();
  return new Date(home.endsAt.value + KEEP_MS).toLocaleString(locale, {
    dateStyle: "short",
    timeStyle: "short",
  });
}

function timeLeft(home: GuestHome): string {
  const seconds = home.secondsLeft.value;
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

/** The editor for people without an account (PZEP-0028). */
export function GuestPage() {
  useSignals();
  const [home] = useState(() => new GuestHome());
  const [resumed, setResumed] = useState(false);
  useEffect(() => home.tick(), [home]);
  useEffect(() => {
    void home.resume().then(() => setResumed(true));
  }, [home]);

  if (!resumed) return <Spinner />;
  if (home.late.value) return <Late home={home} />;
  if (!home.session.value) return <Welcome home={home} />;
  if (!home.chosen.value) return <ChooseProduct home={home} />;
  return <GuestEditor home={home} />;
}

function Welcome({ home }: { home: GuestHome }) {
  return (
    <Page title={t("Design a product")}>
      <p>
        {t(
          "Try the editor for 30 minutes, without an account. Put your pictures on a product and see it on every photo.",
        )}
      </p>
      <Note>
        {t(
          "Your pictures are not uploaded. They stay in this browser, for a day after the trial, until a store of yours takes the design over.",
        )}
      </Note>
      <Button onClick={() => void home.start()}>{t("Start")}</Button>
    </Page>
  );
}

function Late({ home }: { home: GuestHome }) {
  useSignals();
  const until = useKeptUntil(home);
  return (
    <Page title={t("Design a product")}>
      <p>
        {t("Your trial is over. The design “{name}” is in this browser until {time}.", {
          name: home.session.value?.name ?? "",
          time: until,
        })}
      </p>
      <div className="flex flex-wrap items-center gap-3">
        {isUsed(home.session.value?.document) && <HandOver />}
        <Button variant="outline" onClick={() => void home.start()}>
          {t("Start again and delete it")}
        </Button>
      </div>
    </Page>
  );
}

function ChooseProduct({ home }: { home: GuestHome }) {
  useSignals();
  const { data, error, refetch } = useQuery({ queryKey: ["blanks"], queryFn: listBlanks });
  return (
    <Page title={t("What do you want to print on?")}>
      <Note>{t("{time} left", { time: timeLeft(home) })}</Note>
      {error && (
        <>
          <Alert variant="destructive">{messageOf(error)}</Alert>
          <Button variant="outline" onClick={() => void refetch()}>
            {t("Try again")}
          </Button>
        </>
      )}
      {!data && !error && <Spinner />}
      {data?.length === 0 && <p>{t("There is no blank product to design on yet.")}</p>}
      <ul className="grid w-full grid-cols-2 gap-4 sm:grid-cols-3">
        {data?.map((blank) => (
          <li key={blank.id}>
            <button
              type="button"
              className="flex w-full flex-col gap-2 rounded-xl border border-border p-2 text-left text-sm hover:border-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
              onClick={() => home.choose(blank)}
            >
              <img
                className="aspect-square w-full rounded-lg bg-muted object-contain"
                src={blank.photoUrl}
                crossOrigin="anonymous"
                alt=""
              />
              {blank.name}
            </button>
          </li>
        ))}
      </ul>
    </Page>
  );
}

function GuestEditor({ home }: { home: GuestHome }) {
  useSignals();
  const [desk] = useState(() => makeDesk(home));
  const [panel, setPanel] = usePanel();
  const until = useKeptUntil(home);
  const { editor } = desk;
  useEffect(
    () =>
      effect(() => {
        if (home.ended.value && home.canEdit) void editor.save().finally(() => home.close());
      }),
    [home, editor],
  );
  const short = home.secondsLeft.value <= WARN_SECONDS;
  return (
    <DesignEditor
      desk={desk}
      makesPhotos={false}
      panel={panel}
      onPanel={setPanel}
      actions={
        <>
          <span
            className={cn(
              "flex items-center gap-1 text-sm tabular-nums",
              short && "text-destructive",
            )}
            title={t("The time that is left")}
          >
            <Timer className="h-4 w-4" aria-hidden />
            {timeLeft(home)}
          </span>
          <HandOver disabled={!isUsed(editor.work.value.document)} before={() => editor.save()} />
        </>
      }
      notices={
        short && (
          <p
            className="bg-warning/15 px-3 py-2 text-sm"
            role={home.ended.value ? "alert" : "status"}
          >
            {home.ended.value
              ? t(
                  "The trial is over, so the design can no longer be changed. This browser keeps it until {time}, and a store of yours can take it over.",
                  { time: until },
                )
              : t(
                  "The trial ends in a few minutes. Your design stays in this browser for a day after that, and a store of yours can take it over.",
                )}
          </p>
        )
      }
      pictures={
        <>
          <UploadPicture />
          {home.pictures.value.length === 0 && (
            <Note>
              {t(
                "A PNG of at most 20 MB, a photo (JPEG or WebP), or a Photoshop file (PSD) with its layers. It stays in this browser.",
              )}
            </Note>
          )}
          <PictureGrid pictures={home.pictures.value} />
        </>
      }
      drawer={{ title: t("Previews"), content: <GuestPreviews /> }}
    />
  );
}

/** Asks for the workspace that should get the design. */
function HandOver({ disabled, before }: { disabled?: boolean; before?: () => Promise<unknown> }) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<"" | "sending" | "sent" | "failed">("");
  const address = toAddress(typed, baseDomain);

  async function send(event: FormEvent) {
    event.preventDefault();
    if (!address) return;
    setState("sending");
    const given = await giveTo(originOf(`${address}.${baseDomain}`)).catch(() => false);
    setState(given ? "sent" : "failed");
  }
  return (
    <>
      <Button
        size="sm"
        disabled={disabled}
        onClick={() => {
          setState("");
          setOpen(true);
          void before?.();
        }}
      >
        {t("Put it in my store")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Put it in my store")}</DialogTitle>
          </DialogHeader>
          {state === "sent" ? (
            <p>{t("Your workspace has the design now. Go on in the window that opened.")}</p>
          ) : (
            <form className="flex flex-col gap-4 pt-2" onSubmit={(event) => void send(event)}>
              <Input
                label={t("Address of your workspace")}
                autoCapitalize="none"
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
                helperText={address ? `${address}.${baseDomain}` : undefined}
              />
              {state === "failed" && (
                <Alert variant="destructive">
                  {t("The workspace did not take the design. Check the address and try again.")}
                </Alert>
              )}
              <div className="flex flex-wrap items-center justify-between gap-3">
                <a
                  className="text-sm text-primary hover:underline"
                  href="/signup"
                  target="_blank"
                  rel="noopener"
                >
                  {t("I have none yet")}
                </a>
                <Button type="submit" disabled={!address} loading={state === "sending"}>
                  {t("Send it there")}
                </Button>
              </div>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
