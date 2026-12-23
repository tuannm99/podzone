import type { Routes } from '@angular/router';

import { leaveEditor } from '../editor/leave';
import { GuestPage } from './guest-page.component';

export const trialRoutes: Routes = [
  { path: '', component: GuestPage, canDeactivate: [leaveEditor] },
];
