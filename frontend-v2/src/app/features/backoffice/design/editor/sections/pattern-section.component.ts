import { Component, inject, input } from '@angular/core';

import type { Art } from '../core/document';
import type { Pattern } from '../core/settings';
import { PixelTools } from '../pixel-tools.service';
import { NumberField } from './number-field.component';

// How a layer goes on outside of its box, or stays in that of another one.
@Component({
  selector: 'app-pattern-section',
  imports: [NumberField],
  template: `
    <details class="section" [open]="!!layer().pattern || !!layer().clip">
      <summary class="section__title">Pattern and clipping</summary>
      <label class="section__check">
        <input
          #repeat
          type="checkbox"
          [checked]="!!layer().pattern"
          [disabled]="disabled()"
          (change)="set(repeat.checked ? first : undefined)"
        />
        Repeat over the whole print area
      </label>
      @if (layer().pattern; as pattern) {
        <div class="section__row">
          <app-number-field
            label="Gap across"
            [min]="0"
            [max]="1000"
            [value]="pattern.gapX"
            [disabled]="disabled()"
            (changed)="set({ ...pattern, gapX: $event.value })"
          />
          <app-number-field
            label="Gap down"
            [min]="0"
            [max]="1000"
            [value]="pattern.gapY"
            [disabled]="disabled()"
            (changed)="set({ ...pattern, gapY: $event.value })"
          />
          <app-number-field
            label="Shift (%)"
            [min]="0"
            [max]="100"
            [value]="pattern.shift * 100"
            [disabled]="disabled()"
            (changed)="set({ ...pattern, shift: $event.value / 100 })"
          />
        </div>
      }
      <label class="section__check">
        <input
          #clip
          type="checkbox"
          [checked]="!!layer().clip"
          [disabled]="disabled()"
          (change)="setClip(clip.checked)"
        />
        Show only on the layer below
      </label>
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class PatternSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  private readonly pixels = inject(PixelTools);
  protected readonly first: Pattern = { gapX: 10, gapY: 10, shift: 0.5 };

  protected set(pattern: Pattern | undefined) {
    this.pixels.change('Pattern', this.layer().id, () => ({ pattern }));
  }

  protected setClip(clip: boolean) {
    this.pixels.change('Clip', this.layer().id, () => ({ clip: clip || undefined }));
  }
}
