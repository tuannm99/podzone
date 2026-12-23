import { Component, computed, inject, signal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { humanize } from '../../order.types';
import { words } from '../mockup.types';
import { distribute, flip, moveBy, scaleBy, setBox, turnBy, type Edge } from './core/commands';
import { BLENDS, findLayer, type Blend, type Guide, type Place } from './core/document';
import { round } from './core/geometry';
import { EditorService, coverOf } from './editor.service';
import { AdjustSection } from './sections/adjust-section.component';
import { CropSection } from './sections/crop-section.component';
import { EffectsSection } from './sections/effects-section.component';
import { MaskSection } from './sections/mask-section.component';
import { PatternSection } from './sections/pattern-section.component';
import { ShapeSection } from './sections/shape-section.component';
import { TextSection } from './sections/text-section.component';
import { WarpSection } from './sections/warp-section.component';

type Field = 'x' | 'y' | 'width' | 'height' | 'rotation';

// The position is that of the center, from the top left of the print area.
const FIELDS: { field: Field; label: string }[] = [
  { field: 'x', label: 'X (mm)' },
  { field: 'y', label: 'Y (mm)' },
  { field: 'rotation', label: 'Angle (°)' },
  { field: 'width', label: 'Width (mm)' },
  { field: 'height', label: 'Height (mm)' },
];

const EDGES: { edge: Edge; label: string; icon: string }[] = [
  { edge: 'left', label: 'Align left', icon: 'align_horizontal_left' },
  { edge: 'center', label: 'Align center', icon: 'align_horizontal_center' },
  { edge: 'right', label: 'Align right', icon: 'align_horizontal_right' },
  { edge: 'top', label: 'Align top', icon: 'align_vertical_top' },
  { edge: 'middle', label: 'Align middle', icon: 'align_vertical_center' },
  { edge: 'bottom', label: 'Align bottom', icon: 'align_vertical_bottom' },
];

// Numbers and settings of what is selected, or of the side when nothing is.
@Component({
  selector: 'app-properties-panel',
  imports: [
    AdjustSection,
    CropSection,
    EffectsSection,
    MaskSection,
    MatIconModule,
    PatternSection,
    ShapeSection,
    TextSection,
    WarpSection,
  ],
  templateUrl: './properties-panel.component.html',
  styleUrls: ['../../page.scss', './properties-panel.component.scss'],
})
export class PropertiesPanel {
  protected readonly editor = inject(EditorService);

  protected readonly fields = FIELDS;
  protected readonly edges = EDGES;
  protected readonly blends = BLENDS;
  protected readonly words = words;
  protected readonly humanize = humanize;
  protected readonly round = round;
  protected readonly Infinity = Infinity;
  protected readonly proportional = signal(true);

  protected readonly fixed = computed(() => this.editor.readOnly() || this.editor.locked());
  // Opacity and blend mode are settings of the selected layers, not of what is in them.
  protected readonly first = computed(() => {
    const [id] = this.editor.selection();
    return id ? findLayer(this.editor.place().layers, id) : undefined;
  });
  protected readonly quality = computed(() => {
    const layer = this.editor.single();
    const area = this.editor.area();
    // Text and shapes are sharp in every size.
    const dpi = layer?.type === 'image' ? this.editor.quality(layer) : Infinity;
    return layer && { dpi, coverage: coverOf(layer, area) };
  });
  protected readonly otherSides = computed(() =>
    (this.editor.template()?.sides ?? []).filter(
      (side) =>
        side.name !== this.editor.sideName() && this.editor.conflicts(side.name).length === 0,
    ),
  );

  private numberIn(input: HTMLInputElement): number | undefined {
    const value = Number(input.value);
    return input.value.trim() && Number.isFinite(value) ? value : undefined;
  }

  protected edit(field: Field, input: HTMLInputElement) {
    const value = this.numberIn(input);
    const box = this.editor.box();
    const single = this.editor.single();
    if (value === undefined || !box) return;
    const by = value - box[field];
    this.editor.change('Edit ' + field, (place, ids, area) => {
      switch (field) {
        case 'x':
          return moveBy(place, ids, { x: by, y: 0 }, area);
        case 'y':
          return moveBy(place, ids, { x: 0, y: by }, area);
        case 'rotation':
          return turnBy(place, ids, box, by, area);
        default: {
          const size = Math.max(value, 1);
          return single && !this.proportional()
            ? setBox(place, single.id, { [field]: size }, area)
            : scaleBy(place, ids, box, size / box[field], area);
        }
      }
    });
    // The value may have been out of range.
    input.value = String(round(this.editor.box()?.[field] ?? value));
  }

  protected flip(axis: 'x' | 'y') {
    this.editor.change('Flip', (place, ids, area) => flip(place, ids, axis, area));
  }

  protected distribute(axis: 'x' | 'y') {
    this.editor.change('Distribute', (place, ids, area) => distribute(place, ids, axis, area));
  }

  protected setOpacity(input: HTMLInputElement) {
    const value = this.numberIn(input);
    if (value === undefined) return;
    const opacity = Math.min(Math.max(Math.round(value), 0), 100) / 100;
    this.editor.configure('Opacity', this.editor.selection(), { opacity }, true);
  }

  protected setBlend(blend: string) {
    this.editor.configure('Blend mode', this.editor.selection(), { blend: blend as Blend });
  }

  protected copy(select: HTMLSelectElement) {
    const side = select.value;
    select.value = '';
    if (side) this.editor.copyTo(side);
  }

  // ---- Guides.

  private changeGuides(label: string, change: (guides: Guide[]) => Guide[]) {
    const place: Place = this.editor.place();
    this.editor.commit(label, { ...place, guides: change(place.guides) });
  }

  protected addGuide(axis: Guide['axis']) {
    const { width, height } = this.editor.area();
    const at = round((axis === 'x' ? width : height) / 2);
    this.changeGuides('Add a guide', (guides) => [...guides, { axis, at }]);
  }

  protected moveGuide(index: number, input: HTMLInputElement) {
    const value = this.numberIn(input);
    const { width, height } = this.editor.area();
    if (value === undefined) return;
    this.changeGuides('Move a guide', (guides) =>
      guides.map((guide, position) =>
        position === index
          ? {
              ...guide,
              at: round(Math.min(Math.max(value, 0), guide.axis === 'x' ? width : height)),
            }
          : guide,
      ),
    );
  }

  protected removeGuide(index: number) {
    this.changeGuides('Remove a guide', (guides) =>
      guides.filter((_, position) => position !== index),
    );
  }
}
