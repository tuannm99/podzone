import { Component, inject, signal } from '@angular/core';

import { AuthService } from '../../../core/auth/auth.service';
import { ToasterService } from '../../../shared/services/toaster.service';
import { Button } from '../../../shared/ui/button/button.component';

@Component({
  selector: 'app-verify-email-banner',
  imports: [Button],
  templateUrl: './verify-email-banner.component.html',
  styleUrl: './verify-email-banner.component.scss',
})
export class VerifyEmailBanner {
  private readonly auth = inject(AuthService);
  private readonly toaster = inject(ToasterService);

  protected readonly visible = this.auth.needsEmailVerification;
  protected readonly currentUser = this.auth.currentUser;
  protected readonly sending = signal(false);

  protected async send() {
    this.sending.set(true);
    try {
      const result = await this.auth.sendVerificationEmail();
      if (result.success) {
        this.toaster.success('We sent you a link. Open it to confirm your email.');
      } else {
        this.toaster.error(result.message);
      }
    } finally {
      this.sending.set(false);
    }
  }
}
