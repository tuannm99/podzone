import { Component, computed, inject, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { passwordProblem } from '../../../core/auth/password';
import { ToasterService } from '../../../shared/services/toaster.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';
import { injectLinkParams } from '../link-token';

// Also sets the first password of a person who was added by email. Their link
// carries `new=1`, because they choose a username too.
@Component({
  selector: 'app-reset-password-page',
  imports: [Card, Button, ErrorAlert, InputField, RouterLink],
  templateUrl: './reset-password-page.component.html',
  styleUrl: '../auth-card.scss',
})
export class ResetPasswordPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);
  private readonly params = injectLinkParams();

  protected readonly token = computed(() => this.params().get('token') ?? '');
  protected readonly isNew = computed(() => this.params().has('new'));
  protected readonly username = signal('');
  protected readonly password = signal('');
  protected readonly confirmPassword = signal('');
  protected readonly error = signal('');
  protected readonly submitting = signal(false);

  protected readonly passwordProblem = computed(() =>
    this.password() ? passwordProblem(this.password()) : '',
  );
  protected readonly mismatch = computed(
    () => !!this.confirmPassword() && this.confirmPassword() !== this.password(),
  );
  protected readonly canSubmit = computed(
    () =>
      (!this.isNew() || !!this.username().trim()) &&
      !!this.password() &&
      !this.passwordProblem() &&
      this.confirmPassword() === this.password(),
  );

  protected async submit(event: SubmitEvent) {
    event.preventDefault();
    if (!this.canSubmit()) return;

    this.submitting.set(true);
    this.error.set('');
    try {
      const result = await this.auth.resetPassword({
        token: this.token(),
        password: this.password(),
        ...(this.isNew() && { username: this.username().trim() }),
      });
      if (!result.success) {
        this.error.set(result.message);
        return;
      }
      this.toaster.success('Password saved. Sign in with it.');
      await this.router.navigateByUrl('/login', { replaceUrl: true });
    } finally {
      this.submitting.set(false);
    }
  }
}
