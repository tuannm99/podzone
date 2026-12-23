import { Location } from '@angular/common';
import { Component, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../shared/ui/input-field/input-field.component';
import { SectionLead } from '../../../shared/ui/section-lead/section-lead.component';

const GOOGLE_ERRORS: Record<string, string> = {
  account_exists:
    'This email already has a Podzone account. Sign in with your username and password.',
  email_unverified: 'Google has not verified this email address, so it cannot be used to sign in.',
  session_expired: 'The Google sign-in expired or was started in another tab. Try again.',
};

function googleErrorMessage(code: string | null): string {
  if (!code) return '';
  return GOOGLE_ERRORS[code] ?? 'Google sign-in did not complete. Try again.';
}

@Component({
  selector: 'app-login-page',
  imports: [Card, InputField, Button, ErrorAlert, SectionLead, RouterLink],
  templateUrl: './login-page.component.html',
  styleUrl: './login-page.component.scss',
})
export class LoginPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);

  // Set by the page that asked for the sign-in. It is not in the URL, so a link
  // from outside cannot choose where to go.
  private readonly returnTo =
    (inject(Location).getState() as { returnTo?: string } | null)?.returnTo ?? '/';

  username = signal('');
  password = signal('');
  error = signal(googleErrorMessage(inject(ActivatedRoute).snapshot.queryParamMap.get('error')));
  submitting = signal(false);

  protected signInWithGoogle() {
    this.auth.startGoogleLogin();
  }

  async submit(event: SubmitEvent) {
    event.preventDefault();
    const username = this.username().trim();
    const password = this.password();
    if (!username || !password) return;

    this.submitting.set(true);
    this.error.set('');
    try {
      const result = await this.auth.login({ username, password });
      if (!result.success) {
        this.error.set(result.message);
        return;
      }
      await this.router.navigateByUrl(this.returnTo);
    } finally {
      this.submitting.set(false);
    }
  }
}
