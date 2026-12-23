import { CdkDrag, CdkDragHandle, CdkDropList, type CdkDragDrop } from '@angular/cdk/drag-drop';
import { Component, computed, inject, signal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { drop, reorder } from './core/commands';
import { MAX_NAME, subtree, type Layer } from './core/document';
import { EditorService } from './editor.service';

type Row = { layer: Layer; depth: number };

// The layers of the shown side, the topmost first.
@Component({
  selector: 'app-layers-panel',
  imports: [CdkDrag, CdkDragHandle, CdkDropList, MatIconModule],
  templateUrl: './layers-panel.component.html',
  styleUrl: './layers-panel.component.scss',
})
export class LayersPanel {
  protected readonly editor = inject(EditorService);
  protected readonly kinds = { text: 'title', shape: 'category', paint: 'brush' };
  protected readonly maxName = MAX_NAME;
  private readonly closed = signal<ReadonlySet<string>>(new Set());
  protected readonly renaming = signal('');

  protected readonly rows = computed<Row[]>(() => {
    const closed = this.closed();
    const list = (layers: Layer[], depth: number): Row[] =>
      [...layers]
        .reverse()
        .flatMap((layer) => [
          { layer, depth },
          ...(layer.type === 'group' && !closed.has(layer.id) ? list(layer.layers, depth + 1) : []),
        ]);
    return list(this.editor.place().layers, 0);
  });
  protected readonly selected = computed(() => new Set(this.editor.selection()));
  // Moving and deleting need a selection that is not locked.
  protected readonly fixed = computed(
    () => this.editor.readOnly() || this.editor.selection().length === 0,
  );

  protected previewOf(layer: Layer): string {
    return layer.type === 'image' ? (this.editor.designs()[layer.designId]?.previewUrl ?? '') : '';
  }

  protected isOpen(id: string): boolean {
    return !this.closed().has(id);
  }

  protected toggleOpen(id: string) {
    this.closed.update((closed) => {
      const next = new Set(closed);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }

  // With Shift or Ctrl the layer joins the selection or leaves it.
  protected pick(id: string, event: MouseEvent) {
    const selection = this.editor.selection();
    if (!event.shiftKey && !event.ctrlKey && !event.metaKey) this.editor.select([id]);
    else if (selection.includes(id)) this.editor.select(selection.filter((item) => item !== id));
    else this.editor.select([...selection, id]);
  }

  protected rename(layer: Layer, name: string) {
    this.renaming.set('');
    const text = name.trim().slice(0, MAX_NAME);
    if (text && text !== layer.name) this.editor.configure('Rename', [layer.id], { name: text });
  }

  protected shift(by: 1 | -1) {
    const ids = this.editor.selection();
    this.editor.commit(by === 1 ? 'Move up' : 'Move down', reorder(this.editor.place(), ids, by));
  }

  protected dropped({ previousIndex, currentIndex }: CdkDragDrop<unknown>) {
    const rows = this.rows();
    const { layer } = rows[previousIndex];
    const inside = new Set(subtree(layer).map((item) => item.id));
    const rest = rows.filter((row) => !inside.has(row.layer.id));
    // The rows of a group move with it, so the position counts only the others.
    const before = rows.slice(0, currentIndex + (currentIndex > previousIndex ? 1 : 0));
    const above = rest[before.filter((row) => !inside.has(row.layer.id)).length - 1]?.layer;
    const target = !above
      ? 'top'
      : above.type === 'group' && this.isOpen(above.id)
        ? { into: above.id }
        : { below: above.id };
    const place = drop(this.editor.place(), layer.id, target);
    if (place !== this.editor.place()) this.editor.commit('Change the order', place);
  }
}
