import { Component, computed, inject, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { ToasterService } from '../../../shared/services/toaster.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { injectLinkParams } from '../link-token';

// The token is used only on a click, so a mail scanner that opens the link does
// not use it up. Signing in first proves the account belongs to the person who
// reads the mail, not to someone who registered with their address.
@Component({
  selector: 'app-verify-email-page',
  imports: [Card, Button, ErrorAlert, RouterLink],
  templateUrl: './verify-email-page.component.html',
  styleUrl: '../auth-card.scss',
})
export class VerifyEmailPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);
  private readonly params = injectLinkParams();

  protected readonly token = computed(() => this.params().get('token') ?? '');
  protected readonly isAuthenticated = this.auth.isAuthenticated;
  protected readonly currentUser = this.auth.currentUser;
  protected readonly error = signal('');
  protected readonly submitting = signal(false);

  protected signIn() {
    void this.router.navigate(['/login'], { state: { returnTo: this.router.url } });
  }

  protected async confirm() {
    this.submitting.set(true);
    this.error.set('');
    try {
      const result = await this.auth.verifyEmail(this.token());
      if (!result.success) {
        this.error.set(result.message);
        return;
      }
      this.toaster.success('Your email is confirmed.');
      await this.router.navigateByUrl('/', { replaceUrl: true });
    } finally {
      this.submitting.set(false);
    }
  }
}
