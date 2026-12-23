import { Component, inject, input } from '@angular/core';

import { SHAPES, type Line, type Shape, type ShapeKind } from '../core/art';
import type { ShapeLayer } from '../core/document';
import { EditorService } from '../editor.service';
import { PenTool } from '../pen-tool.service';
import { FillField } from './fill-field.component';
import { LineField } from './line-field.component';
import { NumberField } from './number-field.component';

@Component({
  selector: 'app-shape-section',
  imports: [FillField, LineField, NumberField],
  template: `
    @let shape = layer().shape;
    <fieldset class="section">
      <legend class="section__title">Shape</legend>
      <div class="section__row">
        @if (shape.path; as path) {
          <label class="section__check section__two">
            <input
              #closed
              type="checkbox"
              [checked]="path.closed"
              [disabled]="disabled()"
              (change)="pen.close(closed.checked)"
            />
            Closed path
          </label>
        } @else {
          <label class="page__field section__two">
            Kind
            <select
              #kinds
              class="page__control"
              [disabled]="disabled()"
              (change)="setKind(kinds.value)"
            >
              @for (kind of kindsOfShape; track kind) {
                <option [value]="kind" [selected]="kind === shape.kind">{{ kind }}</option>
              }
            </select>
          </label>
        }
        @switch (shape.kind) {
          @case ('rectangle') {
            <app-number-field
              label="Corners (mm)"
              [min]="0"
              [max]="1000"
              [step]="0.5"
              [value]="shape.corner"
              [disabled]="disabled()"
              (changed)="set('Corners', { corner: $event.value })"
            />
          }
          @case ('polygon') {
            <app-number-field
              label="Sides"
              [min]="3"
              [max]="24"
              [value]="shape.points"
              [disabled]="disabled()"
              (changed)="set('Sides', { points: round($event.value) })"
            />
          }
          @case ('star') {
            <app-number-field
              label="Points"
              [min]="3"
              [max]="24"
              [value]="shape.points"
              [disabled]="disabled()"
              (changed)="set('Points', { points: round($event.value) })"
            />
          }
        }
      </div>
      @if (shape.kind === 'star') {
        <app-number-field
          label="Inner size (%)"
          [min]="5"
          [max]="95"
          [slider]="true"
          [value]="shape.inner * 100"
          [disabled]="disabled()"
          (changed)="set('Inner size', { inner: $event.value / 100 }, $event.merge)"
        />
      }
      <app-fill-field
        [fill]="shape.fill"
        [optional]="true"
        [disabled]="disabled()"
        (changed)="set('Fill', { fill: $event.fill }, $event.merge)"
      />
      @if (shape.kind !== 'line') {
        <app-line-field
          label="Border"
          [line]="shape.border"
          [initial]="border"
          [max]="100"
          [disabled]="disabled()"
          (changed)="setBorder($event.line, $event.merge)"
        />
      }
    </fieldset>
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class ShapeSection {
  readonly layer = input.required<ShapeLayer>();
  readonly disabled = input(false);
  private readonly editor = inject(EditorService);
  protected readonly pen = inject(PenTool);
  protected readonly kindsOfShape = SHAPES;
  protected readonly border: Line = { width: 2, color: '#1a1a1a' };
  protected readonly round = Math.round;

  protected set(label: string, settings: Partial<Shape>, merge = false) {
    this.editor.changeShape(label, this.layer(), settings, merge);
  }

  // The line of an open path is around it, so the box grows with the line and not the path.
  protected setBorder(border: Line | null, merge: boolean) {
    const { shape } = this.layer();
    if (shape.path && !shape.path.closed) this.pen.setWidth(this.layer(), border, merge);
    else this.set('Border', { border }, merge);
  }

  protected setKind(kind: string) {
    this.set('Kind of shape', { kind: kind as ShapeKind });
  }
}
