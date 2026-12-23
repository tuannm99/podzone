import { Component, computed, inject, input, signal } from '@angular/core';

import type { Art } from '../core/document';
import { flatWarp } from '../core/settings';
import { WARPS, moveControl, type WarpKind } from '../core/warp';
import { PixelTools } from '../pixel-tools.service';
import { NumberField } from './number-field.component';

// How a layer is bent. The warp tool moves the same points on the stage.
@Component({
  selector: 'app-warp-section',
  imports: [NumberField],
  template: `
    <details class="section">
      <summary class="section__title">Warp</summary>
      <div class="section__row section__row--two">
        <label class="page__field">
          Form
          <select
            #kinds
            class="page__control"
            [disabled]="disabled()"
            (change)="pixels.warp($any(kinds.value), pixels.bend())"
          >
            <option value="" disabled [selected]="!layer().warp">None</option>
            @for (kind of forms; track kind) {
              <option [value]="kind" [selected]="!!layer().warp && kind === pixels.warpKind()">
                {{ kind }}
              </option>
            }
          </select>
        </label>
        <app-number-field
          label="Bend (%)"
          [min]="-100"
          [max]="100"
          [slider]="true"
          [value]="pixels.bend()"
          [disabled]="disabled()"
          (changed)="pixels.warp(pixels.warpKind(), $event.value, $event.merge)"
        />
      </div>
      <div class="section__row">
        <label class="page__field section__two">
          Point
          <select
            #points
            class="page__control"
            [disabled]="disabled()"
            (change)="point.set(+points.value)"
          >
            @for (item of all; track item) {
              <option [value]="item" [selected]="item === point()">
                Row {{ rowOf(item) }}, column {{ (item % 4) + 1 }}
              </option>
            }
          </select>
        </label>
        <app-number-field
          label="X (%)"
          [min]="-100"
          [max]="200"
          [value]="at().x * 100"
          [disabled]="disabled()"
          (changed)="move({ x: $event.value / 100, y: at().y })"
        />
        <app-number-field
          label="Y (%)"
          [min]="-100"
          [max]="200"
          [value]="at().y * 100"
          [disabled]="disabled()"
          (changed)="move({ x: at().x, y: $event.value / 100 })"
        />
      </div>
      @if (layer().warp) {
        <button
          type="button"
          class="page__toggle"
          [disabled]="disabled()"
          (click)="pixels.unwarp()"
        >
          Remove the warp
        </button>
      }
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class WarpSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  protected readonly pixels = inject(PixelTools);
  protected readonly forms: readonly WarpKind[] = WARPS;
  protected readonly all = Array.from({ length: 16 }, (_, index) => index);
  protected readonly rowOf = (point: number) => Math.floor(point / 4) + 1;
  protected readonly point = signal(0);

  private readonly warp = computed(() => this.layer().warp ?? flatWarp);
  protected readonly at = computed(() => {
    const index = this.point() * 2;
    return { x: this.warp()[index], y: this.warp()[index + 1] };
  });

  protected move(to: { x: number; y: number }) {
    const warp = moveControl(this.warp(), this.point(), to);
    this.pixels.change('Warp', this.layer().id, () => ({ warp }));
  }
}
