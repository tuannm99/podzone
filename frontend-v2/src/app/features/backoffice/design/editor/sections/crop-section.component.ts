import { Component, computed, inject, input } from '@angular/core';

import { cropTo } from '../core/commands';
import type { Art } from '../core/document';
import { MAX_CROP, noCrop, type Crop } from '../core/settings';
import { EditorService } from '../editor.service';
import { NumberField } from './number-field.component';

const SIDES: { side: keyof Crop; other: keyof Crop; label: string }[] = [
  { side: 'left', other: 'right', label: 'Left (%)' },
  { side: 'right', other: 'left', label: 'Right (%)' },
  { side: 'top', other: 'bottom', label: 'Top (%)' },
  { side: 'bottom', other: 'top', label: 'Bottom (%)' },
];

@Component({
  selector: 'app-crop-section',
  imports: [NumberField],
  template: `
    <details class="section">
      <summary class="section__title">Crop</summary>
      <div class="section__row section__row--two">
        @for (item of sides; track item.side) {
          <app-number-field
            [label]="item.label"
            [min]="0"
            [max]="(most - crop()[item.other]) * 100"
            [step]="0.5"
            [value]="crop()[item.side] * 100"
            [disabled]="disabled()"
            (changed)="set(item.side, $event.value / 100)"
          />
        }
      </div>
      @if (layer().crop) {
        <button type="button" class="page__toggle" [disabled]="disabled()" (click)="reset()">
          Show the whole picture
        </button>
      }
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class CropSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  private readonly editor = inject(EditorService);
  protected readonly sides = SIDES;
  protected readonly most = MAX_CROP;
  protected readonly crop = computed(() => this.layer().crop ?? noCrop);

  protected set(side: keyof Crop, value: number) {
    this.commit({ ...this.crop(), [side]: value });
  }

  protected reset() {
    this.commit(noCrop);
  }

  private commit(crop: Crop) {
    const { id } = this.layer();
    this.editor.change('Crop', (place, _, area) => cropTo(place, id, crop, area));
  }
}
