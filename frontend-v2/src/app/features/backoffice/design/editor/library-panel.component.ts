import { Component, computed, inject } from '@angular/core';

import { Button } from '../../../../shared/ui/button/button.component';
import { CollectionToolbar } from '../../../../shared/ui/collection-toolbar/collection-toolbar.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { LoadingInline } from '../../../../shared/ui/loading-inline/loading-inline.component';
import { words } from '../mockup.types';
import { EditorService } from './editor.service';
import { LibraryService } from './library.service';

// The pictures of the store. A click puts one on the shown side.
@Component({
  selector: 'app-library-panel',
  imports: [Button, CollectionToolbar, ErrorAlert, LoadingInline],
  templateUrl: './library-panel.component.html',
  styleUrls: ['../../page.scss', './library-panel.component.scss'],
})
export class LibraryPanel {
  protected readonly editor = inject(EditorService);
  protected readonly library = inject(LibraryService);

  protected readonly conflicts = computed(() =>
    this.editor.conflicts(this.editor.sideName()).map(words).join(' and '),
  );
  protected readonly blocked = computed(
    () => this.editor.readOnly() || !!this.editor.busy() || !!this.conflicts(),
  );

  protected async onFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    // So that choosing the same file again is noticed.
    input.value = '';
    if (file && (await this.editor.upload(file))) this.library.designs.reload();
  }
}
