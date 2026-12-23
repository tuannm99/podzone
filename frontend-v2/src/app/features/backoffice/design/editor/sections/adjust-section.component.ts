import { Component, computed, inject, input } from '@angular/core';

import type { Art } from '../core/document';
import { noAdjust, type Adjust } from '../core/settings';
import { PixelTools } from '../pixel-tools.service';
import { ColorField } from './color-field.component';
import { NumberField, type NumberChange } from './number-field.component';

const SLIDERS = [
  { field: 'brightness', label: 'Brightness', min: -100, max: 100, step: 1 },
  { field: 'contrast', label: 'Contrast', min: -100, max: 100, step: 1 },
  { field: 'saturation', label: 'Saturation', min: -100, max: 100, step: 1 },
  { field: 'hue', label: 'Hue (°)', min: -180, max: 180, step: 1 },
  { field: 'gamma', label: 'Middle tones', min: 0.1, max: 5, step: 0.05 },
] as const;

@Component({
  selector: 'app-adjust-section',
  imports: [ColorField, NumberField],
  template: `
    @let now = adjust();
    <details class="section">
      <summary class="section__title">Adjust colors</summary>
      @for (item of sliders; track item.field) {
        <app-number-field
          [label]="item.label"
          [min]="item.min"
          [max]="item.max"
          [step]="item.step"
          [slider]="true"
          [value]="now[item.field]"
          [disabled]="disabled()"
          (changed)="setField(item.field, $event)"
        />
      }
      <div class="section__row section__row--two">
        <app-number-field
          label="Black from"
          [min]="0"
          [max]="now.white - 1"
          [value]="now.black"
          [disabled]="disabled()"
          (changed)="set({ black: $event.value })"
        />
        <app-number-field
          label="White from"
          [min]="now.black + 1"
          [max]="255"
          [value]="now.white"
          [disabled]="disabled()"
          (changed)="set({ white: $event.value })"
        />
      </div>
      <label class="section__check">
        <input
          #invert
          type="checkbox"
          [checked]="now.invert"
          [disabled]="disabled()"
          (change)="set({ invert: invert.checked })"
        />
        Invert
      </label>
      <label class="section__check">
        <input
          #overlay
          type="checkbox"
          [checked]="!!now.overlay"
          [disabled]="disabled()"
          (change)="set({ overlay: overlay.checked ? { color: '#d62828', amount: 1 } : null })"
        />
        Color overlay
      </label>
      @if (now.overlay; as over) {
        <app-color-field
          label="Color of the overlay"
          [color]="over.color"
          [disabled]="disabled()"
          (picked)="set({ overlay: { color: $event.color, amount: over.amount } }, $event.merge)"
        />
        <app-number-field
          label="Amount (%)"
          [min]="0"
          [max]="100"
          [slider]="true"
          [value]="over.amount * 100"
          [disabled]="disabled()"
          (changed)="
            set({ overlay: { color: over.color, amount: $event.value / 100 } }, $event.merge)
          "
        />
      }
      <div class="section__tools">
        <button
          type="button"
          class="page__toggle"
          [disabled]="disabled()"
          (click)="set({ saturation: -100 })"
        >
          Black and white
        </button>
        @if (layer().adjust) {
          <button type="button" class="page__toggle" [disabled]="disabled()" (click)="set(none)">
            Original colors
          </button>
        }
      </div>
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class AdjustSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  private readonly pixels = inject(PixelTools);
  protected readonly sliders = SLIDERS;
  protected readonly none = noAdjust;
  protected readonly adjust = computed(() => this.layer().adjust ?? noAdjust);

  protected setField(field: (typeof SLIDERS)[number]['field'], { value, merge }: NumberChange) {
    this.set({ [field]: value }, merge);
  }

  protected set(settings: Partial<Adjust>, merge = false) {
    const adjust = { ...this.adjust(), ...settings };
    this.pixels.change('Adjust colors', this.layer().id, () => ({ adjust }), merge);
  }
}
