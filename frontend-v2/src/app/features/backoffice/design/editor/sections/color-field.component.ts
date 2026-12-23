import { Component, inject, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { EditorService } from '../editor.service';

export type ColorChange = { color: string; merge: boolean };

type EyeDropper = { open(): Promise<{ sRGBHex: string }> };
type WithEyeDropper = { EyeDropper?: new () => EyeDropper };

// A color with a picker, its number, one from the screen, and those of the design.
@Component({
  selector: 'app-color-field',
  imports: [MatIconModule],
  template: `
    <div class="color">
      <input
        #picker
        class="color__picker"
        type="color"
        [attr.aria-label]="label()"
        [value]="color()"
        [disabled]="disabled()"
        (input)="picked.emit({ color: picker.value, merge: true })"
      />
      <input
        #text
        class="page__control"
        type="text"
        maxlength="7"
        spellcheck="false"
        [attr.aria-label]="label() + ' as a number'"
        [value]="color()"
        [disabled]="disabled()"
        (change)="typed(text)"
      />
      @if (eyeDropper) {
        <button
          type="button"
          class="icon-button"
          aria-label="Take a color from the screen"
          title="Take a color from the screen"
          [disabled]="disabled()"
          (click)="fromScreen()"
        >
          <mat-icon>colorize</mat-icon>
        </button>
      }
    </div>
    @if (editor.usedColors().length > 1) {
      <div class="color__used" role="group" aria-label="Colors of the design">
        @for (used of editor.usedColors(); track used) {
          <button
            type="button"
            class="color__swatch"
            [style.background-color]="used"
            [attr.aria-label]="used"
            [title]="used"
            [disabled]="disabled()"
            (click)="picked.emit({ color: used, merge: false })"
          ></button>
        }
      </div>
    }
  `,
  styleUrls: ['../../../page.scss', './section.scss'],
})
export class ColorField {
  readonly label = input('Color');
  readonly color = input.required<string>();
  readonly disabled = input(false);
  readonly picked = output<ColorChange>();
  protected readonly editor = inject(EditorService);
  // Not every browser has it.
  protected readonly eyeDropper = (window as WithEyeDropper).EyeDropper;

  protected typed(input: HTMLInputElement) {
    const text = input.value.trim().toLowerCase().replace(/^#?/, '#');
    const color = text.length === 4 ? text.replace(/[0-9a-f]/g, '$&$&') : text;
    if (/^#[0-9a-f]{6}$/.test(color)) this.picked.emit({ color, merge: false });
    input.value = this.color();
  }

  protected async fromScreen() {
    try {
      const { sRGBHex } = await new this.eyeDropper!().open();
      this.picked.emit({ color: sRGBHex.toLowerCase(), merge: false });
    } catch {
      // Closed with Escape.
    }
  }
}
