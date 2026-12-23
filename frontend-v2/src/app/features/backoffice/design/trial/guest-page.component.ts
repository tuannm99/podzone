import { DatePipe } from '@angular/common';
import { Component, computed, effect, inject, resource, signal, viewChild } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { RouterLink } from '@angular/router';

import { AuthService } from '../../../../core/auth/auth.service';
import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../../shared/ui/loading-block/loading-block.component';
import { DesignEditor, type Panel } from '../editor/design-editor.component';
import { EditorHome } from '../editor/editor-home';
import { EditorService } from '../editor/editor.service';
import { Pictures } from '../editor/pictures';
import { GuestHome } from './guest-home';
import { GuestPictures } from './guest-pictures.component';
import { GuestPreviews } from './guest-previews.component';
import { KEEP_MS } from './trial-storage';

const WARN_SECONDS = 5 * 60;

// The editor for visitors without an account (PZEP-0028).
@Component({
  selector: 'app-guest-page',
  imports: [
    Button,
    DatePipe,
    DesignEditor,
    ErrorAlert,
    GuestPictures,
    GuestPreviews,
    LoadingBlock,
    MatIconModule,
    RouterLink,
  ],
  providers: [GuestHome, { provide: EditorHome, useExisting: GuestHome }, Pictures, EditorService],
  templateUrl: './guest-page.component.html',
  styleUrls: ['../../page.scss', './guest-page.component.scss'],
})
export class GuestPage {
  protected readonly home = inject(GuestHome);
  protected readonly editor = inject(EditorService);
  protected readonly signedIn = inject(AuthService).isAuthenticated;
  private readonly shell = viewChild(DesignEditor);

  protected readonly panel = signal<Panel | ''>('');
  protected readonly starting = signal(false);
  protected readonly failure = signal('');

  protected readonly resumed = resource({ loader: async () => (await this.home.resume(), true) });
  protected readonly catalog = resource({
    params: () => (this.home.canEdit() && !this.home.productType() ? {} : undefined),
    loader: () => this.home.templates(),
  });

  protected readonly keptUntil = computed(() => (this.home.session()?.endsAt ?? 0) + KEEP_MS);
  protected readonly timeLeft = computed(() => {
    const seconds = this.home.secondsLeft();
    return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
  });
  protected readonly nearTheEnd = computed(() => this.home.secondsLeft() <= WARN_SECONDS);

  constructor() {
    effect(() => {
      if (!this.home.ended() || !this.home.canEdit()) return;
      void this.editor.save().finally(() => this.home.close());
    });
  }

  protected async start() {
    this.starting.set(true);
    this.failure.set('');
    try {
      await this.home.start();
    } catch (error) {
      this.failure.set(error instanceof Error ? error.message : String(error));
    } finally {
      this.starting.set(false);
    }
  }

  async leave(): Promise<boolean> {
    return (await this.shell()?.leave()) ?? true;
  }
}
