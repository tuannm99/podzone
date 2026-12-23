import type { Routes } from '@angular/router';

import { EditorPage } from './editor-page.component';
import { leaveEditor } from './leave';

export const editorRoutes: Routes = [
  { path: '', component: EditorPage, canDeactivate: [leaveEditor] },
];
