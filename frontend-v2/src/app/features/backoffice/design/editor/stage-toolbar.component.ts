import { NgTemplateOutlet } from '@angular/common';
import { Component, inject, input, type WritableSignal } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { humanize } from '../../order.types';
import { words } from '../mockup.types';
import { SHAPES } from './core/art';
import { WARPS } from './core/warp';
import { EditorService } from './editor.service';
import { PenTool } from './pen-tool.service';
import { PixelTools, type MaskKind } from './pixel-tools.service';
import { ColorField } from './sections/color-field.component';
import { MASK_OPS } from './sections/mask-section.component';
import type { Stage, StageTool } from './stage.component';

const TOOLS: { tool: StageTool; label: string; hint: string; icon: string }[] = [
  { tool: 'text', label: 'Text', hint: 'Text (T)', icon: 'title' },
  { tool: 'shape', label: 'Shape', hint: 'Shape (U)', icon: 'category' },
  { tool: 'pen', label: 'Pen', hint: 'Pen (P)', icon: 'timeline' },
  { tool: 'crop', label: 'Crop', hint: 'Crop (C)', icon: 'crop' },
  { tool: 'mask', label: 'Mask', hint: 'Mask (M)', icon: 'gesture' },
  { tool: 'wand', label: 'Magic wand', hint: 'Magic wand (W)', icon: 'auto_fix_high' },
  { tool: 'eraser', label: 'Eraser', hint: 'Eraser (E)', icon: 'cleaning_services' },
  { tool: 'brush', label: 'Brush', hint: 'Brush (B)', icon: 'brush' },
  { tool: 'retouch', label: 'Heal and clone', hint: 'Heal (J) and clone (S)', icon: 'healing' },
  { tool: 'warp', label: 'Warp', hint: 'Warp (R)', icon: 'waves' },
];
const MASK_KINDS: MaskKind[] = ['rectangle', 'ellipse', 'lasso', 'subject'];

// What the stage shows, and what the pointer does on it.
@Component({
  selector: 'app-stage-toolbar',
  imports: [ColorField, MatIconModule, NgTemplateOutlet],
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
  protected readonly pixels = inject(PixelTools);
  protected readonly pen = inject(PenTool);
  protected readonly warps = WARPS;
  protected readonly tools = TOOLS;
  protected readonly maskKinds = MASK_KINDS;
  protected readonly maskOps = MASK_OPS;

  // Keeps a number that is in the range of its input.
  protected set(target: WritableSignal<number>, input: HTMLInputElement, factor = 1) {
    const value = Number(input.value);
    if (input.value.trim() && Number.isFinite(value)) {
      target.set(Math.min(Math.max(value, Number(input.min)), Number(input.max)) / factor);
    }
    input.value = String(Math.round(target() * factor * 100) / 100);
  }

  protected addText() {
    void this.editor.addText();
    this.stage().tool.set('move');
  }

  protected addShape() {
    this.editor.addShape(this.stage().shapeKind());
    this.stage().tool.set('move');
  }
}
