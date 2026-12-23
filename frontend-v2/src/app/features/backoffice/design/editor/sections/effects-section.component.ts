import { Component, computed, inject, input } from '@angular/core';

import type { Line } from '../core/art';
import type { Art } from '../core/document';
import { noEffects, type Effects, type Glow, type Shadow } from '../core/settings';
import { PixelTools } from '../pixel-tools.service';
import { ColorField } from './color-field.component';
import { LineField } from './line-field.component';
import { NumberField } from './number-field.component';

@Component({
  selector: 'app-effects-section',
  imports: [ColorField, LineField, NumberField],
  template: `
    @let now = effects();
    <details class="section">
      <summary class="section__title">Effects</summary>
      <app-line-field
        label="Outline around it"
        [line]="now.outline"
        [initial]="outline"
        [max]="20"
        [disabled]="disabled()"
        (changed)="set({ outline: $event.line }, $event.merge)"
      />
      <label class="section__check">
        <input
          #shade
          type="checkbox"
          [checked]="!!now.shadow"
          [disabled]="disabled()"
          (change)="set({ shadow: shade.checked ? firstShadow : null })"
        />
        Shadow
      </label>
      @if (now.shadow; as shadow) {
        <div class="section__row">
          <app-number-field
            label="Right (mm)"
            [min]="-100"
            [max]="100"
            [step]="0.5"
            [value]="shadow.x"
            [disabled]="disabled()"
            (changed)="set({ shadow: { ...shadow, x: $event.value } })"
          />
          <app-number-field
            label="Down (mm)"
            [min]="-100"
            [max]="100"
            [step]="0.5"
            [value]="shadow.y"
            [disabled]="disabled()"
            (changed)="set({ shadow: { ...shadow, y: $event.value } })"
          />
          <app-number-field
            label="Soft (mm)"
            [min]="0"
            [max]="100"
            [step]="0.5"
            [value]="shadow.blur"
            [disabled]="disabled()"
            (changed)="set({ shadow: { ...shadow, blur: $event.value } })"
          />
        </div>
        <app-number-field
          label="Shadow opacity (%)"
          [min]="0"
          [max]="100"
          [slider]="true"
          [value]="shadow.opacity * 100"
          [disabled]="disabled()"
          (changed)="set({ shadow: { ...shadow, opacity: $event.value / 100 } }, $event.merge)"
        />
        <app-color-field
          label="Shadow color"
          [color]="shadow.color"
          [disabled]="disabled()"
          (picked)="set({ shadow: { ...shadow, color: $event.color } }, $event.merge)"
        />
      }
      <label class="section__check">
        <input
          #shine
          type="checkbox"
          [checked]="!!now.glow"
          [disabled]="disabled()"
          (change)="set({ glow: shine.checked ? firstGlow : null })"
        />
        Glow
      </label>
      @if (now.glow; as glow) {
        <app-number-field
          label="Glow (mm)"
          [min]="0.5"
          [max]="30"
          [step]="0.5"
          [slider]="true"
          [value]="glow.size"
          [disabled]="disabled()"
          (changed)="set({ glow: { ...glow, size: $event.value } }, $event.merge)"
        />
        <app-number-field
          label="Glow opacity (%)"
          [min]="0"
          [max]="100"
          [slider]="true"
          [value]="glow.opacity * 100"
          [disabled]="disabled()"
          (changed)="set({ glow: { ...glow, opacity: $event.value / 100 } }, $event.merge)"
        />
        <app-color-field
          label="Glow color"
          [color]="glow.color"
          [disabled]="disabled()"
          (picked)="set({ glow: { ...glow, color: $event.color } }, $event.merge)"
        />
      }
      <app-number-field
        label="Blur (mm)"
        [min]="0"
        [max]="20"
        [step]="0.1"
        [slider]="true"
        [value]="now.blur"
        [disabled]="disabled()"
        (changed)="set({ blur: $event.value }, $event.merge)"
      />
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class EffectsSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  private readonly pixels = inject(PixelTools);
  protected readonly outline: Line = { width: 2, color: '#ffffff' };
  protected readonly firstShadow: Shadow = { x: 2, y: 2, blur: 2, color: '#000000', opacity: 0.5 };
  protected readonly firstGlow: Glow = { size: 4, color: '#ffd166', opacity: 0.9 };
  protected readonly effects = computed(() => this.layer().effects ?? noEffects);

  protected set(settings: Partial<Effects>, merge = false) {
    const effects = { ...this.effects(), ...settings };
    this.pixels.change('Effects', this.layer().id, () => ({ effects }), merge);
  }
}
