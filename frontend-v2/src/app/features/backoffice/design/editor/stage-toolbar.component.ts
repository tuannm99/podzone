import { Component, inject, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { humanize } from '../../order.types';
import { words } from '../mockup.types';
import { SHAPES } from './core/art';
import { EditorService } from './editor.service';
import type { Stage } from './stage.component';

// What the stage shows, and what the pointer does on it.
@Component({
  selector: 'app-stage-toolbar',
  imports: [MatIconModule],
  templateUrl: './stage-toolbar.component.html',
  styleUrls: ['../../page.scss', './stage-toolbar.component.scss'],
})
export class StageToolbar {
  readonly stage = input.required<Stage>();
  protected readonly editor = inject(EditorService);
  protected readonly words = words;
  protected readonly humanize = humanize;
  protected readonly Math = Math;
  protected readonly shapes = SHAPES;

  protected addText() {
    void this.editor.addText();
    this.stage().tool.set('move');
  }

  protected addShape() {
    this.editor.addShape(this.stage().shapeKind());
    this.stage().tool.set('move');
  }
}
