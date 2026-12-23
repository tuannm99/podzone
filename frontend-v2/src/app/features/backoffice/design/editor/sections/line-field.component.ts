import { Component, input, output } from '@angular/core';

import type { Line } from '../core/art';
import { ColorField } from './color-field.component';
import { NumberField } from './number-field.component';

export type LineChange = { line: Line | null; merge: boolean };

// An outline or a border that can be switched off.
@Component({
  selector: 'app-line-field',
  imports: [ColorField, NumberField],
  template: `
    <label class="section__check">
      <input
        #present
        type="checkbox"
        [checked]="!!line()"
        [disabled]="disabled()"
        (change)="changed.emit({ line: present.checked ? initial() : null, merge: false })"
      />
      {{ label() }}
    </label>
    @if (line(); as value) {
      <app-number-field
        [label]="label() + ' (' + unit() + ')'"
        [min]="smallest()"
        [max]="max()"
        [step]="step()"
        [slider]="true"
        [value]="value.width * factor()"
        [disabled]="disabled()"
        (changed)="
          changed.emit({
            line: { width: $event.value / factor(), color: value.color },
            merge: $event.merge,
          })
        "
      />
      <app-color-field
        [label]="label() + ' color'"
        [color]="value.color"
        [disabled]="disabled()"
        (picked)="
          changed.emit({
            line: { width: value.width, color: $event.color },
            merge: $event.merge,
          })
        "
      />
    }
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class LineField {
  readonly label = input.required<string>();
  readonly line = input.required<Line | null>();
  readonly initial = input.required<Line>();
  // Shown numbers are the width times this factor.
  readonly factor = input(1);
  readonly unit = input('mm');
  readonly smallest = input(0.1);
  readonly max = input.required<number>();
  readonly step = input(0.1);
  readonly disabled = input(false);
  readonly changed = output<LineChange>();
}
