import type { Routes } from '@angular/router';

import { EditorPage, leaveEditor } from './editor-page.component';

export const editorRoutes: Routes = [
  { path: '', component: EditorPage, canDeactivate: [leaveEditor] },
];
