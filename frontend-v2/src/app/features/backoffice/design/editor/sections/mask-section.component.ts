import { Component, computed, inject, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { Art } from '../core/document';
import type { AreaStep, MaskOp, MaskStep } from '../core/settings';
import { EditorService } from '../editor.service';
import { PixelTools } from '../pixel-tools.service';
import { NumberField } from './number-field.component';

export const MASK_OPS: { op: MaskOp; label: string }[] = [
  { op: 'only', label: 'Keep only this' },
  { op: 'cut', label: 'Take away' },
  { op: 'add', label: 'Bring back' },
];
const NAMES: Record<MaskStep['kind'], string> = {
  rectangle: 'Rectangle',
  ellipse: 'Ellipse',
  lasso: 'Lasso',
  brush: 'Eraser',
  wand: 'Magic wand',
  subject: 'Subject',
};
const AREA_FIELDS = [
  { field: 'x', label: 'Left (%)', min: -100 },
  { field: 'y', label: 'Top (%)', min: -100 },
  { field: 'width', label: 'Width (%)', min: 1 },
  { field: 'height', label: 'Height (%)', min: 1 },
] as const;

// Lines of the eraser that follow each other are one row.
type Row = { step: MaskStep; first: number; count: number };

// What is hidden of a layer. The numbers do the same as the pointer on the stage.
@Component({
  selector: 'app-mask-section',
  imports: [MatIconModule, NumberField],
  template: `
    <details class="section" open>
      <summary class="section__title">Mask</summary>
      @if (layer().type === 'image') {
        <button
          type="button"
          class="page__toggle"
          [disabled]="disabled()"
          (click)="pixels.removeBackground()"
        >
          Remove background
        </button>
        <button
          type="button"
          class="page__toggle"
          [disabled]="disabled() || !!editor.busy()"
          (click)="pixels.cutOut()"
        >
          Cut out the subject
        </button>
      }
      @for (row of rows(); track row.first) {
        <div class="section__step">
          <span class="section__name">
            {{
              row.step.op === 'add' && row.step.kind === 'brush'
                ? 'Brought back'
                : names[row.step.kind]
            }}
            @if (row.count > 1) {
              ({{ row.count }} strokes)
            }
          </span>
          @if (row.step.kind !== 'brush') {
            <select
              #op
              class="page__control"
              [attr.aria-label]="'What ' + names[row.step.kind] + ' does'"
              [disabled]="disabled()"
              (change)="edit(row, { op: $any(op.value) })"
            >
              @for (item of ops; track item.op) {
                <option [value]="item.op" [selected]="item.op === row.step.op">
                  {{ item.label }}
                </option>
              }
            </select>
          }
          <button
            type="button"
            class="icon-button"
            [attr.aria-label]="'Remove ' + names[row.step.kind]"
            [disabled]="disabled()"
            (click)="remove(row)"
          >
            <mat-icon>close</mat-icon>
          </button>
        </div>
        @if (row.step.kind === 'wand') {
          @let wand = row.step.wand;
          <app-number-field
            label="Tolerance"
            [min]="0"
            [max]="100"
            [slider]="true"
            [value]="wand.tolerance"
            [disabled]="disabled()"
            (changed)="edit(row, { wand: { ...wand, tolerance: $event.value } }, $event.merge)"
          />
          <label class="section__check">
            <input
              #everywhere
              type="checkbox"
              [checked]="wand.everywhere"
              [disabled]="disabled()"
              (change)="edit(row, { wand: { ...wand, everywhere: everywhere.checked } })"
            />
            Everywhere in the picture
          </label>
        } @else if (
          row.step.kind === 'rectangle' ||
          row.step.kind === 'ellipse' ||
          row.step.kind === 'subject'
        ) {
          @let area = row.step.area;
          <div class="section__row section__row--two">
            @for (item of areaFields; track item.field) {
              <app-number-field
                [label]="item.label"
                [min]="item.min"
                [max]="200"
                [value]="area[item.field] * 100"
                [disabled]="disabled()"
                (changed)="setArea(row, item.field, $event.value / 100)"
              />
            }
          </div>
        }
      }
      <div class="section__tools">
        <button
          type="button"
          class="page__toggle"
          [disabled]="disabled()"
          (click)="add('rectangle')"
        >
          Add a rectangle
        </button>
        <button type="button" class="page__toggle" [disabled]="disabled()" (click)="add('ellipse')">
          Add an ellipse
        </button>
        @if (layer().mask) {
          <button type="button" class="page__toggle" [disabled]="disabled()" (click)="clear()">
            Remove the mask
          </button>
        }
      </div>
    </details>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class MaskSection {
  readonly layer = input.required<Art>();
  readonly disabled = input(false);
  protected readonly editor = inject(EditorService);
  protected readonly pixels = inject(PixelTools);
  protected readonly ops = MASK_OPS;
  protected readonly names = NAMES;
  protected readonly areaFields = AREA_FIELDS;

  protected readonly rows = computed(() => {
    const rows: Row[] = [];
    (this.layer().mask ?? []).forEach((step, first) => {
      const last = rows.at(-1);
      if (step.kind === 'brush' && last?.step.kind === 'brush' && last.step.op === step.op) {
        last.count++;
      } else {
        rows.push({ step, first, count: 1 });
      }
    });
    return rows;
  });

  protected add(kind: AreaStep['kind']) {
    const area = { x: 0.1, y: 0.1, width: 0.8, height: 0.8 };
    this.pixels.addStep('Mask', this.layer(), { op: 'only', kind, area });
  }

  protected edit({ first }: Row, settings: Partial<MaskStep>, merge = false) {
    this.change(
      'Change the mask',
      (steps) =>
        steps.map((step, at) => (at === first ? ({ ...step, ...settings } as MaskStep) : step)),
      merge,
    );
  }

  protected setArea(row: Row, field: keyof AreaStep['area'], value: number) {
    if (!('area' in row.step)) return;
    this.edit(row, { area: { ...row.step.area, [field]: value } });
  }

  protected remove({ first, count }: Row) {
    this.change('Change the mask', (steps) =>
      steps.filter((_, at) => at < first || at >= first + count),
    );
  }

  protected clear() {
    this.change('Remove the mask', () => []);
  }

  private change(label: string, make: (steps: MaskStep[]) => MaskStep[], merge = false) {
    const id = this.layer().id;
    this.pixels.change(label, id, ({ mask = [] }) => ({ mask: make(mask) }), merge);
  }
}
