import { Component, inject, input, output } from '@angular/core';

import { humanize } from '../../order.types';
import { words, type TemplateView } from '../mockup.types';
import { EditorService } from './editor.service';
import { ViewThumb } from './view-thumb.component';

// Every photo of the product with the present design, and which of them will be made.
@Component({
  selector: 'app-views-panel',
  imports: [ViewThumb],
  templateUrl: './views-panel.component.html',
  styleUrl: './views-panel.component.scss',
})
export class ViewsPanel {
  // The name of the view on the stage.
  readonly shown = input<string>();
  // Whether the server makes them, so that some can be chosen.
  readonly choice = input(true);
  readonly pick = output<TemplateView>();
  protected readonly editor = inject(EditorService);
  protected readonly words = words;
  protected readonly humanize = humanize;
}
