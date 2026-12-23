import { Component, inject, signal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { Router } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { ToasterService } from '../../../shared/services/toaster.service';
import { VerifyEmailBanner } from '../../auth/verify-email-banner/verify-email-banner.component';
import { OnboardingWorkspaceService } from '../workspace/onboarding-workspace.service';
import { WorkspaceChooser } from '../workspace/workspace-chooser/workspace-chooser.component';
import { WorkspaceCreateForm } from '../workspace/workspace-create-form/workspace-create-form.component';
import type { CreateWorkspaceInput } from '../workspace/workspace.types';

@Component({
  selector: 'app-admin-home-page',
  imports: [Card, WorkspaceChooser, WorkspaceCreateForm, Button, MatIconModule, VerifyEmailBanner],
  providers: [OnboardingWorkspaceService],
  templateUrl: './admin-home-page.component.html',
  styleUrl: './admin-home-page.component.scss',
})
export class AdminHomePage {
  protected readonly workspace = inject(OnboardingWorkspaceService);
  private readonly toaster = inject(ToasterService);
  private readonly router = inject(Router);
  private readonly auth = inject(AuthService);

  protected selectingTenantId = signal('');
  protected createError = signal('');
  protected takenSlug = signal('');

  protected logout() {
    void this.auth.logout();
  }

  async onCreateWorkspace(input: CreateWorkspaceInput) {
    this.createError.set('');
    this.takenSlug.set('');
    const result = await this.workspace.createWorkspace(input);
    if (result.success) {
      await this.router.navigate(['/t', result.tenantId, 'stores']);
    } else if (result.reason === 'slug-taken') {
      this.takenSlug.set(input.slug);
    } else if (result.reason === 'created-not-opened') {
      this.toaster.error(`Workspace created, but it could not be opened: ${result.message}`);
    } else {
      this.createError.set(result.message);
    }
  }

  async onSelectWorkspace(tenantId: string) {
    this.selectingTenantId.set(tenantId);
    try {
      const result = await this.workspace.selectWorkspace(tenantId);
      if (!result.success) {
        this.toaster.error(result.message);
        return;
      }
      await this.router.navigate(['/t', tenantId, 'stores']);
    } finally {
      this.selectingTenantId.set('');
    }
  }
}
