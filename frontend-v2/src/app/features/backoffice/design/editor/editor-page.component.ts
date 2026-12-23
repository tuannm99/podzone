import { Component, computed, inject, signal, viewChild } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { RouterLink, type CanDeactivateFn } from '@angular/router';

import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../../shared/ui/loading-block/loading-block.component';
import { ProductService } from '../../product-page/product.service';
import { DesignImages } from '../design-images.component';
import { RevisionService } from '../revision.service';
import { reorder } from './core/commands';
import { EditorService, type SaveState } from './editor.service';
import { LayersPanel } from './layers-panel.component';
import { LibraryPanel } from './library-panel.component';
import { LibraryService } from './library.service';
import { Pictures } from './pictures';
import { PropertiesPanel } from './properties-panel.component';
import { Stage } from './stage.component';
import { StageToolbar } from './stage-toolbar.component';
import { ViewsPanel } from './views-panel.component';

type Panel = 'pictures' | 'layers' | 'settings' | 'history' | 'photos' | 'images';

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

// The design editor of one product (PZEP-0028). It fills the window.
@Component({
  selector: 'app-editor-page',
  imports: [
    Button,
    DesignImages,
    ErrorAlert,
    LayersPanel,
    LibraryPanel,
    LoadingBlock,
    MatIconModule,
    PropertiesPanel,
    RouterLink,
    Stage,
    StageToolbar,
    ViewsPanel,
  ],
  providers: [ProductService, RevisionService, Pictures, EditorService, LibraryService],
  templateUrl: './editor-page.component.html',
  styleUrls: ['../../page.scss', './editor-page.component.scss'],
  host: {
    '(document:keydown)': 'onKey($event)',
    '(document:keyup)': 'onKeyUp($event)',
    '(window:blur)': 'stage()?.panning?.set(false)',
    '(window:beforeunload)': 'onUnload($event)',
  },
})
export class EditorPage {
  protected readonly editor = inject(EditorService);
  protected readonly revisions = inject(RevisionService);
  protected readonly products = inject(ProductService);
  protected readonly stage = viewChild(Stage);

  // On a narrow screen one panel at a time covers the lower half. The images are always a drawer.
  protected readonly panel = signal<Panel | ''>('');
  protected readonly panels: { name: Panel; label: string; icon: string }[] = [
    { name: 'pictures', label: 'Pictures', icon: 'image' },
    { name: 'settings', label: 'Settings', icon: 'tune' },
    { name: 'layers', label: 'Layers', icon: 'layers' },
    { name: 'history', label: 'History', icon: 'history' },
    { name: 'photos', label: 'Photos', icon: 'photo_library' },
    { name: 'images', label: 'Images', icon: 'collections' },
  ];

  protected readonly back = computed(() => {
    const scope = this.products.scope();
    return ['/t', scope?.tenantId ?? '', 'backoffice', 'products', this.products.productId()];
  });
  protected readonly backParams = computed(() => ({
    storeId: this.products.scope()?.storeId,
    tab: 'design',
  }));
  protected readonly loadError = computed(
    () =>
      this.products.product.error()?.message ??
      this.revisions.saved.error()?.message ??
      this.editor.opened.error()?.message,
  );
  protected readonly ready = computed(
    () => this.editor.opened.hasValue() && !!this.editor.product(),
  );
  protected readonly saveText = computed(() => SAVE_TEXTS[this.editor.saveState()]);
  protected readonly imagesBlocked = computed(() =>
    this.editor.outdated() ? 'These images do not show your last changes. Generate again.' : '',
  );
  protected readonly steps = computed(() =>
    this.editor
      .history()
      .steps.map(({ label }, at) => ({ label, at }))
      .reverse(),
  );

  protected togglePanel(name: Panel) {
    this.panel.update((open) => (open === name ? '' : name));
  }

  protected retry() {
    if (this.products.product.error()) this.products.product.reload();
    if (this.revisions.saved.error()) this.revisions.saved.reload();
    if (this.editor.opened.error()) this.editor.opened.reload();
  }

  protected async generate() {
    if (await this.editor.generate()) this.panel.set('images');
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
      case 'Delete':
      case 'Backspace':
        return () => editor.remove();
      case 'Escape':
        return () => {
          if (stage.cancel()) return;
          if (this.panel()) this.panel.set('');
          else editor.select([]);
        };
      case 'v':
      case 'V':
        return () => stage.tool.set('move');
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

export const leaveEditor: CanDeactivateFn<EditorPage> = (page) => page.leave();
