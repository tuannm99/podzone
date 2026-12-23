import { Component, computed, inject, input, model, output, viewChild } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../../shared/ui/loading-block/loading-block.component';
import { reorder } from './core/commands';
import { EditorService, type SaveState } from './editor.service';
import { LayersPanel } from './layers-panel.component';
import { PenTool } from './pen-tool.service';
import { PixelTools } from './pixel-tools.service';
import { PropertiesPanel } from './properties-panel.component';
import { Stage } from './stage.component';
import { StageToolbar } from './stage-toolbar.component';
import { ViewsPanel } from './views-panel.component';

export type Panel = 'pictures' | 'layers' | 'settings' | 'history' | 'photos' | 'images';

const SAVE_TEXTS: Record<SaveState, string> = {
  saved: 'Saved',
  waiting: 'Not saved yet',
  saving: 'Saving…',
  failed: 'Not saved',
  'changed-elsewhere': 'Not saved',
};

const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};

// The design editor (PZEP-0028). It fills the window. The page around it provides the services and
// fills in where the pictures come from, the way back, and what can be made of the design.
@Component({
  selector: 'app-design-editor',
  imports: [
    Button,
    ErrorAlert,
    LayersPanel,
    LoadingBlock,
    MatIconModule,
    PropertiesPanel,
    Stage,
    StageToolbar,
    ViewsPanel,
  ],
  providers: [PixelTools, PenTool],
  templateUrl: './design-editor.component.html',
  styleUrls: ['../../page.scss', './design-editor.component.scss'],
  host: {
    '(document:keydown)': 'onKey($event)',
    '(document:keyup)': 'onKeyUp($event)',
    '(window:blur)': 'stage()?.panning?.set(false)',
    '(window:beforeunload)': 'onUnload($event)',
  },
})
export class DesignEditor {
  protected readonly editor = inject(EditorService);
  private readonly pixels = inject(PixelTools);
  private readonly pen = inject(PenTool);
  // What went wrong before the design could be opened.
  readonly problem = input<string>();
  // The name of what is in the drawer.
  readonly drawer = input.required<string>();
  // Whether the server makes photos of the design.
  readonly makesPhotos = input(true);
  readonly retry = output();
  protected readonly stage = viewChild(Stage);

  // On a narrow screen one panel at a time covers the lower half. The images are always a drawer.
  readonly panel = model<Panel | ''>('');
  protected readonly panels = computed<{ name: Panel; label: string; icon: string }[]>(() => [
    { name: 'pictures', label: 'Pictures', icon: 'image' },
    { name: 'settings', label: 'Settings', icon: 'tune' },
    { name: 'layers', label: 'Layers', icon: 'layers' },
    { name: 'history', label: 'History', icon: 'history' },
    { name: 'photos', label: 'Photos', icon: 'photo_library' },
    { name: 'images', label: this.drawer(), icon: 'collections' },
  ]);

  protected readonly loadError = computed(
    () => this.problem() ?? this.editor.opened.error()?.message,
  );
  protected readonly saveText = computed(() => SAVE_TEXTS[this.editor.saveState()]);
  protected readonly steps = computed(() =>
    this.editor
      .history()
      .steps.map(({ label }, at) => ({ label, at }))
      .reverse(),
  );

  protected togglePanel(name: Panel) {
    this.panel.update((open) => (open === name ? '' : name));
  }

  protected onRetry() {
    this.retry.emit();
    if (this.editor.opened.error()) this.editor.opened.reload();
  }

  // An input keeps the focus otherwise, and then the shortcuts are for its text.
  protected leaveInputs() {
    const active = document.activeElement;
    if (active instanceof HTMLElement && active !== document.body) active.blur();
  }

  // So that Space moves the view and does not press the button that was clicked last.
  protected leaveButtons() {
    if (document.activeElement?.matches('button, a, [type=checkbox]')) this.leaveInputs();
  }

  // Whether the page can be left. Saves first.
  async leave(): Promise<boolean> {
    this.leaveInputs();
    if (!this.editor.unsaved() || (await this.editor.save())) return true;
    return window.confirm('Your last changes could not be saved. Leave without them?');
  }

  protected onUnload(event: BeforeUnloadEvent) {
    if (!this.editor.unsaved()) return;
    void this.editor.save();
    event.preventDefault();
  }

  protected onKeyUp(event: KeyboardEvent) {
    if (event.key === ' ') this.stage()?.panning.set(false);
  }

  protected onKey(event: KeyboardEvent) {
    const stage = this.stage();
    const target = event.target;
    if (!stage || event.defaultPrevented) return;
    if (target instanceof Element && target.matches('input, select, textarea')) {
      // Enter confirms a number, and the next key is for the design again.
      if (event.key === 'Enter' && target.matches('[type=number]')) this.leaveInputs();
      if (!target.matches('[type=checkbox]')) return;
    }
    // Space presses a button that has the focus.
    if (event.key === ' ') {
      if (target instanceof Element && target.closest('button, a, input')) return;
      stage.panning.set(true);
      event.preventDefault();
      return;
    }
    const run = event.ctrlKey || event.metaKey ? this.withControl(event) : this.alone(event);
    if (!run) return;
    event.preventDefault();
    run();
  }

  private withControl({ code, shiftKey }: KeyboardEvent): (() => void) | undefined {
    const { editor } = this;
    const shift = (label: string, by: 1 | -1) => () => {
      if (editor.selection().length === 0) return;
      editor.commit(label, reorder(editor.place(), editor.selection(), by));
    };
    switch (code) {
      case 'KeyZ':
        if (this.pen.drawing()) return () => this.pen.back();
        return () => (shiftKey ? editor.redo() : editor.undo());
      case 'KeyY':
        return () => editor.redo();
      case 'KeyA':
        return () => editor.selectAll();
      case 'KeyJ':
        return () => editor.duplicate();
      case 'KeyG':
        return () => (shiftKey ? editor.ungroup() : editor.group());
      case 'BracketRight':
        return shift('Move up', 1);
      case 'BracketLeft':
        return shift('Move down', -1);
      case 'Digit0':
        return () => this.stage()?.fit();
      default:
        return undefined;
    }
  }

  private alone({ key, shiftKey, altKey }: KeyboardEvent): (() => void) | undefined {
    if (altKey) return undefined;
    const { editor } = this;
    const stage = this.stage()!;
    const arrow = ARROWS[key];
    if (arrow) {
      if (editor.selection().length === 0) return undefined;
      const step = shiftKey ? 10 : 1;
      return () => editor.nudge(arrow[0] * step, arrow[1] * step);
    }
    switch (key) {
      case 'Enter':
        return this.pen.drawing() ? () => this.pen.finish(false) : undefined;
      case 'Delete':
      case 'Backspace':
        if (this.pen.drawing()) return () => this.pen.back();
        return () => editor.remove();
      case 'Escape':
        return () => {
          if (stage.cancel()) return;
          if (this.pen.drawing()) {
            this.pen.finish(false);
            return;
          }
          if (stage.tool() !== 'move') stage.tool.set('move');
          else if (this.panel()) this.panel.set('');
          else editor.select([]);
        };
      case 'v':
      case 'V':
        return () => stage.tool.set('move');
      case 't':
      case 'T':
        return () => !editor.readOnly() && stage.tool.set('text');
      case 'u':
      case 'U':
        return () => !editor.readOnly() && stage.tool.set('shape');
      case 'c':
      case 'C':
        return () => !editor.readOnly() && stage.tool.set('crop');
      case 'b':
      case 'B':
        return () => !editor.readOnly() && stage.tool.set('brush');
      case 'e':
      case 'E':
        return () => !editor.readOnly() && stage.tool.set('eraser');
      case 'w':
      case 'W':
        return () => !editor.readOnly() && stage.tool.set('wand');
      case 'm':
      case 'M':
        return () => !editor.readOnly() && stage.tool.set('mask');
      case 'p':
      case 'P':
        return () => !editor.readOnly() && stage.tool.set('pen');
      case 'j':
      case 'J':
      case 's':
      case 'S':
        return () => {
          if (editor.readOnly()) return;
          this.pixels.retouchKind.set(key.toLowerCase() === 'j' ? 'heal' : 'clone');
          stage.tool.set('retouch');
        };
      case 'r':
      case 'R':
        return () => !editor.readOnly() && stage.tool.set('warp');
      case '[':
        return () => this.pixels.resize(1 / 1.2);
      case ']':
        return () => this.pixels.resize(1.2);
      case 'h':
      case 'H':
        return () => stage.tool.set('hand');
      case '+':
      case '=':
        return () => stage.zoomTo(stage.zoom() * 1.25);
      case '-':
        return () => stage.zoomTo(stage.zoom() / 1.25);
      default:
        return undefined;
    }
  }
}
