import { Component, inject } from '@angular/core';

import { Button } from '../../../../shared/ui/button/button.component';
import { CollectionToolbar } from '../../../../shared/ui/collection-toolbar/collection-toolbar.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { LoadingInline } from '../../../../shared/ui/loading-inline/loading-inline.component';
import { EditorService } from './editor.service';
import { LibraryService } from './library.service';
import { UploadPicture } from './upload-picture.component';

// The pictures of the store. A click puts one on the shown side.
@Component({
  selector: 'app-library-panel',
  imports: [Button, CollectionToolbar, ErrorAlert, LoadingInline, UploadPicture],
  templateUrl: './library-panel.component.html',
  styleUrls: ['../../page.scss', './library-panel.component.scss'],
})
export class LibraryPanel {
  protected readonly editor = inject(EditorService);
  protected readonly library = inject(LibraryService);
}
