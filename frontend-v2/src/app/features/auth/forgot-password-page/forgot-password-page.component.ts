import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';

@Component({
  selector: 'app-forgot-password-page',
  imports: [Card, Button, ErrorAlert, InputField, RouterLink],
  templateUrl: './forgot-password-page.component.html',
  styleUrl: '../auth-card.scss',
})
export class ForgotPasswordPage {
  private readonly auth = inject(AuthService);

  protected readonly email = signal('');
  protected readonly sentTo = signal('');
  protected readonly error = signal('');
  protected readonly submitting = signal(false);

  protected async submit(event: SubmitEvent) {
    event.preventDefault();
    const email = this.email().trim();
    if (!email) return;

    this.submitting.set(true);
    this.error.set('');
    try {
      const result = await this.auth.forgotPassword(email);
      if (result.success) {
        this.sentTo.set(email);
      } else {
        this.error.set(result.message);
      }
    } finally {
      this.submitting.set(false);
    }
  }
}
