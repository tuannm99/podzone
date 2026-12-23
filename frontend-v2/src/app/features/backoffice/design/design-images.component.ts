import { Component, computed, inject, input, signal } from '@angular/core';

import { ToasterService } from '../../../shared/services/toaster.service';
import { Badge, type BadgeTone } from '../../../shared/ui/badge/badge.component';
import { Button } from '../../../shared/ui/button/button.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { LoadingInline } from '../../../shared/ui/loading-inline/loading-inline.component';
import { humanize } from '../order.types';
import { ProductService } from '../product-page/product.service';
import { words, type Render } from './mockup.types';
import { RevisionService } from './revision.service';

const TONES: Record<Render['status'], BadgeTone> = {
  queued: 'neutral',
  running: 'warning',
  done: 'success',
  failed: 'danger',
};

// The images and print files of the last revision, and its approval.
@Component({
  selector: 'app-design-images',
  imports: [Badge, Button, EmptyBlock, ErrorAlert, LoadingInline],
  templateUrl: './design-images.component.html',
  styleUrls: ['../page.scss', './design-images.component.scss'],
})
export class DesignImages {
  // Why this revision should not be approved now, beside its own reasons.
  readonly blocked = input('');

  protected readonly revisions = inject(RevisionService);
  protected readonly canEdit = inject(ProductService).canEdit;
  private readonly toaster = inject(ToasterService);
  protected readonly tones = TONES;
  protected readonly humanize = humanize;
  protected readonly words = words;
  protected readonly failure = signal('');

  protected readonly approved = computed(() => {
    const id = this.revisions.revision()?.id;
    return !!id && id === this.revisions.approvedId();
  });
  protected readonly cannotApprove = computed(
    () => this.revisions.cannotApprove() || this.blocked(),
  );

  protected async onApprove() {
    this.failure.set(await this.revisions.approve());
    if (!this.failure()) this.toaster.success('Design approved. New orders print it.');
  }

  protected async onDownload(side: string) {
    this.failure.set(await this.revisions.download(side));
  }
}
