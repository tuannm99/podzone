import { Component, computed, inject, input, linkedSignal, signal } from '@angular/core';

import { ToasterService } from '../../../shared/services/toaster.service';
import { Badge, type BadgeTone } from '../../../shared/ui/badge/badge.component';
import { Button } from '../../../shared/ui/button/button.component';
import { Card } from '../../../shared/ui/card/card.component';
import { CollectionToolbar } from '../../../shared/ui/collection-toolbar/collection-toolbar.component';
import { EmptyBlock } from '../../../shared/ui/empty-block/empty-block.component';
import { ErrorAlert } from '../../../shared/ui/error-alert/error-alert.component';
import { LoadingBlock } from '../../../shared/ui/loading-block/loading-block.component';
import { LoadingInline } from '../../../shared/ui/loading-inline/loading-inline.component';
import { humanize } from '../order.types';
import { DesignStage } from './design-stage.component';
import { DesignService } from './design.service';
import type { Art, Placement, Render } from './mockup.types';
import { center, coverage, dpi, fit, withRotation, withWidth } from './placement';

const RENDER_TONES: Record<Render['status'], BadgeTone> = {
  queued: 'neutral',
  running: 'warning',
  done: 'success',
  failed: 'danger',
};

type Field = 'centerXMm' | 'centerYMm' | 'widthMm' | 'rotationDegrees';

const FIELDS: { field: Field; label: string }[] = [
  { field: 'centerXMm', label: 'Center from the left (mm)' },
  { field: 'centerYMm', label: 'Center from the top (mm)' },
  { field: 'widthMm', label: 'Width (mm)' },
  { field: 'rotationDegrees', label: 'Rotation (degrees)' },
];

// The "Design" tab of a product.
@Component({
  selector: 'app-design-panel',
  imports: [
    Badge,
    Button,
    Card,
    CollectionToolbar,
    DesignStage,
    EmptyBlock,
    ErrorAlert,
    LoadingBlock,
    LoadingInline,
  ],
  providers: [DesignService],
  templateUrl: './design-panel.component.html',
  styleUrls: ['../page.scss', './design-panel.component.scss'],
})
export class DesignPanel {
  // The details of the product have changes that are not saved. Approving would load
  // the product again and lose them.
  readonly unsavedProduct = input(false);

  protected readonly designs = inject(DesignService);
  private readonly toaster = inject(ToasterService);

  protected readonly fields = FIELDS;
  protected readonly humanize = humanize;
  protected readonly tones = RENDER_TONES;
  // Such as `left sleeve`.
  protected readonly words = (name: string) => name.replaceAll('-', ' ');
  protected readonly failure = signal('');

  protected readonly readOnly = computed(() => !this.designs.canEdit() || !!this.designs.busy());

  protected readonly side = linkedSignal<string>(
    () => this.designs.template()?.sides[0]?.name ?? '',
  );
  protected readonly templateSide = computed(() =>
    this.designs.template()?.sides.find((item) => item.name === this.side()),
  );
  protected readonly colorName = linkedSignal<string>(
    () => this.designs.colors().matched[0] ?? this.designs.template()?.colors[0]?.name ?? '',
  );
  protected readonly color = computed(() =>
    this.designs.template()?.colors.find((item) => item.name === this.colorName()),
  );
  protected readonly placed = computed(() => this.designs.sides()[this.side()]);
  protected readonly conflicts = computed(() =>
    this.designs.conflicts(this.side()).map(this.words).join(' and '),
  );
  protected readonly isPlaced = computed(() => Object.keys(this.designs.sides()).length > 0);

  // How the print will look, for the side that is shown.
  protected readonly quality = computed(() => {
    const placed = this.placed();
    const side = this.templateSide();
    if (!placed || !side) return undefined;
    return {
      dpi: Math.floor(dpi(placed.placement, placed.design)),
      coverage: coverage(placed.placement, placed.design, side),
    };
  });

  // Every side, because the other one may be the problem.
  protected readonly cannotGenerate = computed(() => {
    const template = this.designs.template();
    const sides = Object.values(this.designs.sides());
    if (!template || sides.length === 0) return 'Choose a design first.';
    for (const { placement, design } of sides) {
      const side = template.sides.find((item) => item.name === placement.side);
      if (side && coverage(placement, design, side) === 'outside') {
        return `The design on the ${this.words(side.name)} is outside the print area.`;
      }
    }
    return '';
  });

  protected readonly renders = computed(() => {
    const all = this.designs.revision()?.renders ?? [];
    return {
      total: all.length,
      mockups: all.filter((render) => render.kind === 'mockup'),
      prints: all.filter((render) => render.kind === 'print'),
      failed: all.filter((render) => render.status === 'failed').length,
    };
  });
  protected readonly approved = computed(() => {
    const id = this.designs.revision()?.id;
    return !!id && id === this.designs.approvedId() && !this.designs.dirty();
  });
  protected readonly cannotApprove = computed(() => {
    if (this.designs.dirty()) return 'Generate the images of this placement first.';
    if (this.designs.pending() > 0) return 'Wait until all images are ready.';
    if (this.renders().failed > 0) return 'Try the failed images again first.';
    if (this.renders().total === 0) return 'Generate the images first.';
    if (this.unsavedProduct()) return 'Save or discard your changes to the product details first.';
    return '';
  });

  protected editField(field: Field, text: string) {
    const placed = this.placed();
    const side = this.templateSide();
    const value = Number(text);
    if (!placed || !side || !text.trim() || !Number.isFinite(value)) return;
    const { placement } = placed;
    if (field === 'widthMm') this.designs.move(withWidth(placement, value, side));
    else if (field === 'rotationDegrees') this.designs.move(withRotation(placement, value));
    else this.designs.move({ ...placement, [field]: Math.round(value * 10) / 10 });
  }

  protected onCenter() {
    this.arrange((placed, side) => center(placed.placement, side));
  }

  protected onFit() {
    this.arrange(({ design, placement }, side) => fit(placement.designId, design, side));
  }

  private arrange(
    change: (
      placed: { design: Art; placement: Placement },
      side: NonNullable<ReturnType<typeof this.templateSide>>,
    ) => Placement,
  ) {
    const placed = this.placed();
    const side = this.templateSide();
    if (placed && side) this.designs.move(change(placed, side));
  }

  protected async onFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    // So that choosing the same file again is noticed.
    input.value = '';
    if (file) this.failure.set(await this.designs.upload(file, this.side()));
  }

  protected async onGenerate() {
    this.failure.set(await this.designs.generate(this.colorName()));
  }

  protected async onApprove() {
    const failure = await this.designs.approve();
    this.failure.set(failure);
    if (!failure) this.toaster.success('Design approved. New orders print it.');
  }

  protected async onDownload(side: string) {
    this.failure.set(await this.designs.download(side));
  }
}
