import { Component, computed, inject, signal, viewChild } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { RouterLink } from '@angular/router';

import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { ProductService } from '../../product-page/product.service';
import { DesignImages } from '../design-images.component';
import { RevisionService } from '../revision.service';
import { DesignEditor, type Panel } from './design-editor.component';
import { EditorHome } from './editor-home';
import { EditorService } from './editor.service';
import { GenerateService } from './generate.service';
import { LibraryPanel } from './library-panel.component';
import { LibraryService } from './library.service';
import { Pictures } from './pictures';
import { StoreHome } from './store-home';

// The editor for a product of a store.
@Component({
  selector: 'app-editor-page',
  imports: [
    Button,
    DesignEditor,
    DesignImages,
    ErrorAlert,
    LibraryPanel,
    MatIconModule,
    RouterLink,
  ],
  providers: [
    ProductService,
    RevisionService,
    StoreHome,
    { provide: EditorHome, useExisting: StoreHome },
    Pictures,
    EditorService,
    GenerateService,
    LibraryService,
  ],
  templateUrl: './editor-page.component.html',
  styleUrls: ['../../page.scss', './editor-page.component.scss'],
})
export class EditorPage {
  protected readonly editor = inject(EditorService);
  private readonly images = inject(GenerateService);
  private readonly revisions = inject(RevisionService);
  private readonly products = inject(ProductService);
  private readonly shell = viewChild.required(DesignEditor);

  protected readonly panel = signal<Panel | ''>('');

  protected readonly back = computed(() => {
    const scope = this.products.scope();
    return ['/t', scope?.tenantId ?? '', 'backoffice', 'products', this.products.productId()];
  });
  protected readonly backParams = computed(() => ({
    storeId: this.products.scope()?.storeId,
    tab: 'design',
  }));
  protected readonly problem = computed(() =>
    this.products.scope()
      ? (this.products.product.error()?.message ?? this.revisions.saved.error()?.message)
      : 'Choose a store first.',
  );
  protected readonly imagesBlocked = computed(() =>
    this.editor.outdated() ? 'These images do not show your last changes. Generate again.' : '',
  );

  protected retry() {
    if (this.products.product.error()) this.products.product.reload();
    if (this.revisions.saved.error()) this.revisions.saved.reload();
  }

  protected async generate() {
    if (await this.images.generate()) this.panel.set('images');
  }

  leave(): Promise<boolean> {
    return this.shell().leave();
  }
}
