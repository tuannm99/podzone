import { Component, inject } from '@angular/core';

import { EditorService } from '../editor/editor.service';
import { UploadPicture } from '../editor/upload-picture.component';
import { GuestHome } from './guest-home';

// The pictures of the visitor. They are only in this browser.
@Component({
  selector: 'app-guest-pictures',
  imports: [UploadPicture],
  template: `
    <app-upload-picture #upload />
    @if (home.pictures().length === 0) {
      <p class="page__note">
        A PNG of at most 20 MB, a photo (JPEG or WebP), or a Photoshop file (PSD) with its layers.
        It stays in this browser.
      </p>
    }
    <ul class="library">
      @for (item of home.pictures(); track item.id) {
        <li>
          <button
            type="button"
            class="library__item"
            [disabled]="upload.blocked()"
            [title]="item.name"
            (click)="editor.addDesign(item)"
          >
            <img [src]="item.previewUrl" alt="" />
            <span>{{ item.name }}</span>
          </button>
        </li>
      }
    </ul>
  `,
  styleUrls: ['../../page.scss', '../editor/library-panel.component.scss'],
})
export class GuestPictures {
  protected readonly editor = inject(EditorService);
  protected readonly home = inject(GuestHome);
}
