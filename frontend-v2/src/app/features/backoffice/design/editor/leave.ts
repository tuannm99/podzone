import type { CanDeactivateFn } from '@angular/router';

// Saves before the page is left.
export const leaveEditor: CanDeactivateFn<{ leave(): Promise<boolean> }> = (page) => page.leave();
