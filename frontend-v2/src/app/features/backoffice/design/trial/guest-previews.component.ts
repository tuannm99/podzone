import { Component, inject } from '@angular/core';

import { Button } from '../../../../shared/ui/button/button.component';
import { humanize } from '../../order.types';
import { words } from '../mockup.types';
import { EditorService } from '../editor/editor.service';
import { ViewThumb } from '../editor/view-thumb.component';

const SIZE = 1000;

// Every photo of the product with the design, drawn in the browser. The mockups of a store are
// larger and have no mark.
@Component({
  selector: 'app-guest-previews',
  imports: [Button, ViewThumb],
  template: `
    <h2 class="page__section-title">Previews</h2>
    <label class="page__field previews__color">
      Color of the product
      <select
        class="page__control"
        [value]="editor.colorName()"
        (change)="editor.colorName.set($any($event.target).value)"
      >
        @for (color of editor.template()?.colors ?? []; track color.name) {
          <option [value]="color.name" [selected]="color.name === editor.colorName()">
            {{ color.name }}
          </option>
        }
      </select>
    </label>
    <p class="page__note">
      Small and with a mark. A store makes large mockups and the print files.
    </p>
    <ul class="previews">
      @for (item of editor.views(); track item.view.name) {
        @let label = humanize(words(item.view.name));
        <li>
          <app-view-thumb #thumb [view]="item.view" [size]="size" mark="podzone" />
          <div class="page__header">
            {{ label }}
            <app-button variant="stroked" (buttonClick)="download(thumb, item.view.name)"
              >Download</app-button
            >
          </div>
        </li>
      }
    </ul>
  `,
  styleUrl: '../../page.scss',
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
    }
    .previews__color {
      max-width: 14rem;
    }
    .previews {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
      gap: 1rem;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .previews app-view-thumb {
      display: block;
      margin-bottom: 0.5rem;
    }
  `,
})
export class GuestPreviews {
  protected readonly editor = inject(EditorService);
  protected readonly size = SIZE;
  protected readonly words = words;
  protected readonly humanize = humanize;

  protected async download(thumb: ViewThumb, name: string) {
    const picture = await thumb.picture();
    if (!picture) return;
    const link = document.createElement('a');
    link.href = URL.createObjectURL(picture);
    link.download = `${name}.jpg`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
  }
}
