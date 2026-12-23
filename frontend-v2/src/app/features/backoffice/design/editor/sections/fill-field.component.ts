import { Component, computed, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { MAX_STOPS, colorsOfFill, solid, type Fill } from '../core/art';
import { ColorField, type ColorChange } from './color-field.component';
import { NumberField } from './number-field.component';

export type FillChange = { fill: Fill | null; merge: boolean };

// One color or a gradient.
@Component({
  selector: 'app-fill-field',
  imports: [ColorField, MatIconModule, NumberField],
  template: `
    <label class="page__field">
      {{ label() }}
      <select
        #kinds
        class="page__control"
        [disabled]="disabled()"
        (change)="changeKind(kinds.value)"
      >
        @if (optional()) {
          <option value="none" [selected]="kind() === 'none'">None</option>
        }
        <option value="solid" [selected]="kind() === 'solid'">One color</option>
        <option value="linear" [selected]="kind() === 'linear'">Gradient</option>
        <option value="radial" [selected]="kind() === 'radial'">Gradient from the middle</option>
      </select>
    </label>
    @if (fill(); as value) {
      @if (value.kind === 'solid') {
        <app-color-field
          [label]="label()"
          [color]="value.color"
          [disabled]="disabled()"
          (picked)="setColor(0, $event)"
        />
      } @else {
        @for (stop of value.stops; track $index) {
          <div class="section__tools">
            <app-color-field
              [label]="label() + ', color ' + ($index + 1)"
              [color]="stop.color"
              [disabled]="disabled()"
              (picked)="setColor($index, $event)"
            />
            @if (value.stops.length > 2) {
              <button
                type="button"
                class="icon-button"
                [attr.aria-label]="'Remove color ' + ($index + 1)"
                [disabled]="disabled()"
                (click)="removeStop($index)"
              >
                <mat-icon>close</mat-icon>
              </button>
            }
          </div>
        }
        <div class="section__row">
          @if (value.kind === 'linear') {
            <app-number-field
              label="Angle (°)"
              [min]="-360"
              [max]="360"
              [value]="value.angle"
              [disabled]="disabled()"
              (changed)="setAngle($event.value)"
            />
          }
          @if (value.stops.length < maxStops) {
            <button
              type="button"
              class="page__toggle section__two"
              [disabled]="disabled()"
              (click)="addStop()"
            >
              Add a color
            </button>
          }
        </div>
      }
    }
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class FillField {
  readonly label = input('Fill');
  readonly fill = input.required<Fill | null>();
  readonly optional = input(false);
  readonly disabled = input(false);
  readonly changed = output<FillChange>();

  protected readonly maxStops = MAX_STOPS;
  protected readonly kind = computed(() => this.fill()?.kind ?? 'none');

  protected changeKind(kind: string) {
    const [first = '#1a1a1a', second] = colorsOfFill(this.fill());
    if (kind === 'none') this.emit(null);
    else if (kind === 'solid') this.emit(solid(first));
    else {
      const old = this.fill();
      const stops =
        old && old.kind !== 'solid'
          ? old.stops
          : [
              { at: 0, color: first },
              { at: 1, color: second ?? (first === '#ffffff' ? '#1a1a1a' : '#ffffff') },
            ];
      this.emit({ kind: kind as 'linear' | 'radial', angle: 90, stops });
    }
  }

  protected setColor(index: number, { color, merge }: ColorChange) {
    const fill = this.fill();
    if (!fill || fill.kind === 'solid') this.emit(solid(color), merge);
    else {
      const stops = fill.stops.map((stop, at) => (at === index ? { ...stop, color } : stop));
      this.emit({ ...fill, stops }, merge);
    }
  }

  protected setAngle(angle: number) {
    const fill = this.fill();
    if (fill && fill.kind !== 'solid') this.emit({ ...fill, angle });
  }

  protected addStop() {
    this.changeStops((colors) => [...colors, colors[0]]);
  }

  protected removeStop(index: number) {
    this.changeStops((colors) => colors.filter((_, at) => at !== index));
  }

  // The colors have equal distances.
  private changeStops(change: (colors: string[]) => string[]) {
    const fill = this.fill();
    if (!fill || fill.kind === 'solid') return;
    const colors = change(fill.stops.map((stop) => stop.color));
    const stops = colors.map((color, at) => ({ at: at / (colors.length - 1), color }));
    this.emit({ ...fill, stops });
  }

  private emit(fill: Fill | null, merge = false) {
    this.changed.emit({ fill, merge });
  }
}
