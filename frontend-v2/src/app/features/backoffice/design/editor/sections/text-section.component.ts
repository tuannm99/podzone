import {
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  viewChild,
} from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { FONTS, MAX_ARC, MAX_TEXT, fontOf, withFont, type Line, type Text } from '../core/art';
import { scaleBy } from '../core/commands';
import type { TextLayer } from '../core/document';
import { EditorService } from '../editor.service';
import { FillField } from './fill-field.component';
import { LineField } from './line-field.component';
import { NumberField } from './number-field.component';

const POINT_MM = 25.4 / 72;
const WEIGHTS: Record<number, string> = {
  400: 'Regular',
  700: 'Bold',
  800: 'Extra bold',
  900: 'Black',
};

@Component({
  selector: 'app-text-section',
  imports: [FillField, LineField, MatIconModule, NumberField],
  templateUrl: './text-section.component.html',
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class TextSection {
  readonly layer = input.required<TextLayer>();
  readonly disabled = input(false);
  protected readonly editor = inject(EditorService);
  private readonly content = viewChild.required<ElementRef<HTMLTextAreaElement>>('content');

  protected readonly fonts = FONTS;
  protected readonly weights = WEIGHTS;
  protected readonly maxText = MAX_TEXT;
  protected readonly maxArc = MAX_ARC;
  protected readonly outline: Line = { width: 0.05, color: '#ffffff' };
  protected readonly alignments = [
    { align: 'left', label: 'Lines to the left', icon: 'format_align_left' },
    { align: 'center', label: 'Lines in the middle', icon: 'format_align_center' },
    { align: 'right', label: 'Lines to the right', icon: 'format_align_right' },
  ] as const;

  protected readonly font = computed(() => fontOf(this.layer().text.font));
  // In points, as in other programs.
  protected readonly size = computed(() => {
    const { text, height } = this.layer();
    const layout = this.editor.fonts.get(text)?.layout;
    return layout ? height / layout.height / POINT_MM : 0;
  });

  constructor() {
    const injector = inject(Injector);
    effect(() => {
      if (this.editor.textToType() !== this.layer().id) return;
      this.editor.textToType.set('');
      afterNextRender(() => this.content().nativeElement.select(), { injector });
    });
  }

  protected set(label: string, settings: Partial<Text>, merge = false) {
    this.editor.changeText(label, this.layer().id, (text) => ({ ...text, ...settings }), merge);
  }

  protected typed(area: HTMLTextAreaElement) {
    this.set('Type', { content: area.value }, true);
  }

  protected left(area: HTMLTextAreaElement) {
    // An empty text is not kept.
    area.value = this.layer().text.content;
  }

  protected setFont(id: string) {
    this.editor.changeText('Font', this.layer().id, (text) => withFont(text, id));
  }

  protected setSize(points: number) {
    const factor = points / this.size();
    if (!Number.isFinite(factor)) return;
    this.editor.change('Size', (place, ids, area) =>
      scaleBy(place, ids, this.layer(), factor, area),
    );
  }
}
