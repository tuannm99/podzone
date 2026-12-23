import { Component, computed, inject, output } from '@angular/core';

import { Button } from '../../../../shared/ui/button/button.component';
import { words } from '../mockup.types';
import { EditorService } from './editor.service';
import { PICTURE_TYPES } from './picture-import';

// Puts a file on the shown side.
@Component({
  selector: 'app-upload-picture',
  imports: [Button],
  template: `
    @if (conflicts()) {
      <p class="page__note" role="status">
        This place shares a part of the product with: {{ conflicts() }}. Remove the design there to
        print here.
      </p>
    }
    <div>
      <app-button
        variant="stroked"
        [loading]="editor.busy() === 'upload'"
        [disabled]="blocked()"
        (buttonClick)="file.click()"
        >Upload a picture</app-button
      >
      <input
        #file
        type="file"
        [accept]="types"
        hidden
        aria-label="Design file"
        (change)="onFile($event)"
      />
    </div>
  `,
  styleUrl: '../../page.scss',
})
export class UploadPicture {
  readonly uploaded = output();
  protected readonly editor = inject(EditorService);
  protected readonly types = PICTURE_TYPES;

  protected readonly conflicts = computed(() =>
    this.editor.conflicts(this.editor.sideName()).map(words).join(' and '),
  );
  readonly blocked = computed(
    () => this.editor.readOnly() || !!this.editor.busy() || !!this.conflicts(),
  );

  protected async onFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    // So that choosing the same file again is noticed.
    input.value = '';
    if (file && (await this.editor.upload(file))) this.uploaded.emit();
  }
}
