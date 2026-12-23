import { useSignals } from "@preact/signals-react/runtime";
import { Button, Spinner } from "@metap/ui";
import {
  History,
  Image,
  Images,
  Layers,
  Redo2,
  SlidersHorizontal,
  SquareStack,
  Undo2,
  X,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Editor } from "../state/editor";
import { t } from "../texts";
import { cn } from "./cn";
import { DeskContext, useDesk, type Desk } from "./context";
import { ToolButton } from "./controls";
import { LayersPanel } from "./LayersPanel";
import { PropertiesPanel } from "./PropertiesPanel";
import { leaveButtons, leaveInputs, listenToKeys } from "./shortcuts";
import { StageView } from "./StageView";
import { ToolBar } from "./ToolBar";
import { ToolOptions } from "./ToolOptions";
import { ViewsPanel } from "./ViewsPanel";

export type PanelName = "pictures" | "layers" | "settings" | "history" | "photos" | "drawer";

/** Whether the page can be left. Saves first. */
export async function leaveEditor(editor: Editor): Promise<boolean> {
  leaveInputs();
  if (!editor.unsaved.peek() || (await editor.save())) return true;
  return window.confirm(t("Your last changes could not be saved. Leave without them?"));
}

/**
 * The design editor (PZEP-0028). It fills the window. The page around it says where the work comes from,
 * and adds the pictures, the way back and what can be made of the design.
 */
export function DesignEditor({
  desk,
  back,
  actions,
  notices,
  pictures,
  drawer,
  makesPhotos,
  panel,
  onPanel,
}: {
  desk: Desk;
  back?: ReactNode;
  actions?: ReactNode;
  notices?: ReactNode;
  pictures: ReactNode;
  drawer: { title: string; content: ReactNode };
  /** Whether the server makes photos of the design. */
  makesPhotos: boolean;
  /** On a narrow screen one panel at a time covers the lower half. The last one is always a drawer. */
  panel: PanelName | "";
  onPanel: (panel: PanelName | "") => void;
}) {
  useSignals();
  const { editor } = desk;
  const { value: opened, error } = editor.opened;

  useEffect(() => editor.start(), [editor]);
  const isOpen = !!opened;
  const latest = useRef({ panel, onPanel });
  useEffect(() => {
    latest.current = { panel, onPanel };
  });
  useEffect(() => {
    if (!isOpen) return;
    return listenToKeys(desk, () => {
      const wasOpen = !!latest.current.panel;
      if (wasOpen) latest.current.onPanel("");
      return wasOpen;
    });
  }, [desk, isOpen]);
  useEffect(() => {
    const leaving = (event: BeforeUnloadEvent) => {
      if (!editor.unsaved.peek()) return;
      void editor.save();
      event.preventDefault();
    };
    window.addEventListener("beforeunload", leaving);
    return () => window.removeEventListener("beforeunload", leaving);
  }, [editor]);

  if (error) {
    return (
      <div className="flex flex-col items-start gap-4 p-8">
        <p role="alert" className="text-destructive">
          {error.message}
        </p>
        <div className="flex items-center gap-3">
          <Button onClick={() => editor.opened.reload()}>{t("Try again")}</Button>
          {back}
        </div>
      </div>
    );
  }
  if (!opened) {
    return (
      <div className="flex items-center gap-3 p-8">
        <Spinner label="" />
        {t("Opening the editor…")}
      </div>
    );
  }

  const toggle = (name: PanelName) => onPanel(panel === name ? "" : name);
  const panels: { name: PanelName; label: string; icon: LucideIcon }[] = [
    { name: "pictures", label: t("Pictures"), icon: Image },
    { name: "settings", label: t("Settings"), icon: SlidersHorizontal },
    { name: "layers", label: t("Layers"), icon: Layers },
    { name: "history", label: t("History"), icon: History },
    { name: "photos", label: t("Photos"), icon: SquareStack },
    { name: "drawer", label: drawer.title, icon: Images },
  ];
  const shown = { panel, panels };
  return (
    <DeskContext value={desk}>
      <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
        <Header back={back} actions={actions}>
          <Button
            variant="outline"
            size="sm"
            className="hidden lg:inline-flex"
            aria-expanded={panel === "drawer"}
            onClick={() => toggle("drawer")}
          >
            {drawer.title}
          </Button>
        </Header>
        <Notices>{notices}</Notices>
        <ToolBar />
        <ToolOptions />
        <main className="editor-body">
          <div
            className="stage-place flex min-h-0 min-w-0"
            onPointerDownCapture={leaveInputs}
            onPointerEnter={leaveButtons}
          >
            <StageView className="flex-1" />
          </div>
          <Panel name="pictures" {...shown}>
            {pictures}
          </Panel>
          <Panel name="settings" {...shown}>
            <PropertiesPanel />
          </Panel>
          <Panel name="layers" {...shown}>
            <LayersPanel />
          </Panel>
          <Panel name="history" {...shown}>
            <Steps />
          </Panel>
          <Panel name="photos" {...shown} plain>
            <ViewsPanel choose={makesPhotos} />
          </Panel>
          {panel === "drawer" && (
            <aside
              className="absolute inset-y-0 right-0 w-full max-w-[34rem] overflow-y-auto border-l border-border bg-background p-3 shadow-lg"
              aria-label={drawer.title}
            >
              <div className="mb-2 flex items-center justify-between">
                <h2 className="font-medium">{drawer.title}</h2>
                <ToolButton icon={X} label={t("Close")} onClick={() => onPanel("")} />
              </div>
              {drawer.content}
            </aside>
          )}
        </main>
        <nav className="flex border-t border-border lg:hidden" aria-label={t("Panels")}>
          {panels.map(({ name, label, icon: Icon }) => (
            <button
              key={name}
              type="button"
              className="flex min-w-0 flex-1 flex-col items-center gap-0.5 py-1.5 text-[11px] aria-pressed:bg-primary/10 aria-pressed:text-primary"
              aria-pressed={panel === name}
              onClick={() => toggle(name)}
            >
              <Icon className="h-5 w-5" aria-hidden />
              {label}
            </button>
          ))}
        </nav>
      </div>
    </DeskContext>
  );
}

function Panel({
  name,
  panel,
  panels,
  plain = false,
  children,
}: {
  name: PanelName;
  panel: PanelName | "";
  panels: { name: PanelName; label: string }[];
  /** Without a heading. */
  plain?: boolean;
  children: ReactNode;
}) {
  const label = panels.find((one) => one.name === name)?.label;
  return (
    <section
      className={cn("editor-panel", panel === name && "editor-panel--open")}
      data-panel={name}
      aria-label={label}
    >
      {!plain && <h2 className="text-sm font-medium">{label}</h2>}
      {children}
    </section>
  );
}

function Header({
  back,
  actions,
  children,
}: {
  back: ReactNode;
  actions: ReactNode;
  children: ReactNode;
}) {
  const { editor } = useDesk();
  const history = editor.history.value;
  const readOnly = editor.readOnly.value;
  const state = {
    saved: t("Saved"),
    waiting: t("Not saved yet"),
    saving: t("Saving…"),
    failed: t("Not saved"),
    "changed-elsewhere": t("Not saved"),
  }[editor.saveState.value];
  return (
    <header className="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-border px-3 py-1.5">
      {back}
      <h1 className="min-w-10 flex-1 truncate font-medium">{editor.title.value}</h1>
      {editor.canEdit.value ? (
        <>
          <span className="text-xs text-muted-foreground" role="status">
            {state}
          </span>
          <ToolButton
            icon={Undo2}
            label={t("Undo")}
            hint={`${t("Undo")} (Ctrl+Z)`}
            disabled={readOnly || history.at === 0}
            onClick={() => editor.undo()}
          />
          <ToolButton
            icon={Redo2}
            label={t("Redo")}
            hint={`${t("Redo")} (Ctrl+Shift+Z)`}
            disabled={readOnly || history.at === history.steps.length - 1}
            onClick={() => editor.redo()}
          />
        </>
      ) : (
        <span className="text-xs text-muted-foreground">{t("Read only")}</span>
      )}
      {children}
      {actions}
    </header>
  );
}

export function Notice({ role, children }: { role: "alert" | "status"; children: ReactNode }) {
  return (
    <div
      role={role}
      className={cn(
        "flex flex-wrap items-center gap-2 px-3 py-2 text-sm",
        role === "alert" ? "bg-destructive/10 text-destructive" : "bg-muted",
      )}
    >
      {children}
    </div>
  );
}

function Notices({ children }: { children: ReactNode }) {
  const { editor } = useDesk();
  const state = editor.saveState.value;
  const hint = editor.progress.value || (editor.canEdit.value ? editor.cannotGenerate.value : "");
  return (
    <div>
      {children}
      {state === "changed-elsewhere" && (
        <Notice role="alert">
          {t(
            "This design was changed in another window or by somebody else. Which one should stay?",
          )}
          <Button variant="outline" size="sm" onClick={() => editor.loadOther()}>
            {t("Load the other one")}
          </Button>
          <Button variant="outline" size="sm" onClick={() => void editor.keepMine()}>
            {t("Keep mine")}
          </Button>
        </Notice>
      )}
      {state === "failed" && (
        <Notice role="alert">
          {t("Your last changes are not saved: {reason}", { reason: editor.saveError.value })}
          <Button variant="outline" size="sm" onClick={() => void editor.save()}>
            {t("Try again")}
          </Button>
        </Notice>
      )}
      {editor.failure.value && <Notice role="alert">{editor.failure.value}</Notice>}
      {editor.note.value && (
        <Notice role="status">
          {editor.note.value}
          <Button variant="outline" size="sm" onClick={() => (editor.note.value = "")}>
            {t("Close")}
          </Button>
        </Notice>
      )}
      {hint && (
        <p
          className="bg-muted px-3 py-1.5 text-sm text-muted-foreground"
          role={editor.progress.value ? "status" : undefined}
        >
          {hint}
        </p>
      )}
    </div>
  );
}

/** The steps of the history, the last one first. */
function Steps() {
  const { editor } = useDesk();
  const { steps, at } = editor.history.value;
  const readOnly = editor.readOnly.value;
  return (
    <ol className="flex flex-col">
      {steps
        .map(({ label }, index) => (
          <li key={index}>
            <button
              type="button"
              className="min-h-8 w-full rounded-md px-2 text-left text-sm enabled:hover:bg-accent aria-[current]:bg-primary/10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
              style={index > at ? { opacity: 0.55 } : undefined}
              aria-current={index === at ? "step" : undefined}
              disabled={readOnly}
              onClick={() => editor.goTo(index)}
            >
              {label}
            </button>
          </li>
        ))
        .reverse()}
    </ol>
  );
}

/** For the page: which panel is open. */
export function usePanel() {
  return useState<PanelName | "">("");
}
