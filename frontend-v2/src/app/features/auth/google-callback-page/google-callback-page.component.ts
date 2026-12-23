import { Component, inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { Card } from '../../../shared/ui/card/card.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';

@Component({
  selector: 'app-google-callback-page',
  imports: [Card, LoadingBlock],
  templateUrl: './google-callback-page.component.html',
  styleUrl: './google-callback-page.component.scss',
})
export class GoogleCallbackPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly params = inject(ActivatedRoute).snapshot.queryParamMap;

  constructor() {
    void this.finish();
  }

  // replaceUrl keeps the one-time code out of the browser history.
  private async finish(): Promise<void> {
    const error = await this.signIn();
    await (error
      ? this.router.navigate(['/login'], { queryParams: { error }, replaceUrl: true })
      : this.router.navigateByUrl('/', { replaceUrl: true }));
  }

  private async signIn(): Promise<string | null> {
    const startedHere = this.auth.takePendingGoogleLogin();
    const error = this.params.get('error');
    if (error) return error;

    const exchangeCode = this.params.get('exchange_code');
    if (!exchangeCode) return 'google_failed';
    if (!startedHere) return 'session_expired';

    const result = await this.auth.exchangeGoogleLogin(exchangeCode);
    return result.success ? null : 'google_failed';
  }
}
