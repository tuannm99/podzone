import { Component, computed, input, output } from '@angular/core';

export type NumberChange = { value: number; merge: boolean };

// A number, with a slider when both ends are given and it is asked for.
@Component({
  selector: 'app-number-field',
  template: `
    <label class="page__field">
      {{ label() }}
      <input
        #number
        class="page__control"
        type="number"
        [attr.min]="min()"
        [attr.max]="max()"
        [step]="step()"
        [value]="shown()"
        [disabled]="disabled()"
        (change)="typed(number)"
      />
    </label>
    @if (slider()) {
      <input
        #range
        class="section__slider"
        type="range"
        [attr.aria-label]="label()"
        [min]="min()"
        [max]="max()"
        [step]="step()"
        [value]="shown()"
        [disabled]="disabled()"
        (input)="moved(range)"
      />
    }
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class NumberField {
  readonly label = input.required<string>();
  readonly value = input.required<number>();
  readonly min = input.required<number>();
  readonly max = input.required<number>();
  readonly step = input(1);
  readonly slider = input(false);
  readonly disabled = input(false);
  readonly changed = output<NumberChange>();

  protected readonly shown = computed(() => Math.round(this.value() * 100) / 100);

  protected typed(input: HTMLInputElement) {
    const value = Number(input.value);
    if (input.value.trim() && Number.isFinite(value)) {
      this.changed.emit({
        value: Math.min(Math.max(value, this.min()), this.max()),
        merge: false,
      });
    }
    // The value may have been out of range.
    input.value = String(this.shown());
  }

  protected moved(input: HTMLInputElement) {
    this.changed.emit({ value: Number(input.value), merge: true });
  }
}
