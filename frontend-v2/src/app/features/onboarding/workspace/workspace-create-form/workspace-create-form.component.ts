import { Component, computed, input, output, signal } from '@angular/core';
import { form, required } from '@angular/forms/signals';

import { Button } from '../../../../shared/ui/button/button.component';
import { ErrorAlert } from '../../../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../../../shared/ui/input-field/input-field.component';
import { slugify, type CreateWorkspaceInput } from '../workspace.types';

@Component({
  selector: 'app-workspace-create-form',
  imports: [Button, ErrorAlert, InputField],
  templateUrl: './workspace-create-form.component.html',
  styleUrl: './workspace-create-form.component.scss',
})
export class WorkspaceCreateForm {
  submitting = input(false);
  error = input('');
  takenSlug = input('');

  create = output<CreateWorkspaceInput>();

  private readonly model = signal<CreateWorkspaceInput>({ name: '', slug: '' });
  protected readonly workspace = form(this.model, (path) => {
    required(path.name);
    required(path.slug);
  });

  // The slug follows the name until the user edits it.
  private readonly slugEdited = signal(false);

  protected readonly slugError = computed(() =>
    this.takenSlug() && this.takenSlug() === slugify(this.model().slug)
      ? 'This slug is already taken. Choose another one.'
      : '',
  );

  protected onNameChange(name: string) {
    this.model.update((current) => ({
      name,
      slug: this.slugEdited() ? current.slug : slugify(name),
    }));
  }

  protected onSlugChange(slug: string) {
    this.slugEdited.set(slug !== '');
    this.model.update((current) => ({ ...current, slug }));
  }

  protected canSubmit = computed(() => {
    const { name, slug } = this.model();
    return this.workspace().valid() && !!name.trim() && !!slugify(slug) && !this.slugError();
  });

  protected onSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (!this.canSubmit() || this.submitting()) return;
    const { name, slug } = this.model();
    this.create.emit({ name: name.trim(), slug: slugify(slug) });
  }
}
