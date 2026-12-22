import { DatePipe } from '@angular/common';
import { Component, TemplateRef, computed, inject, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';

import type { CollectionFilter } from '../../shared/services/collection-types';
import { ToasterService } from '../../shared/services/toaster.service';
import { Badge } from '../../shared/ui/badge/badge.component';
import { Button } from '../../shared/ui/button/button.component';
import { Card } from '../../shared/ui/card/card.component';
import { CollectionFilters } from '../../shared/ui/collection-filters/collection-filters.component';
import { CollectionToolbar } from '../../shared/ui/collection-toolbar/collection-toolbar.component';
import {
  DataTable,
  type DataTableColumn,
  type DataTableSort,
} from '../../shared/ui/data-table/data-table.component';
import { ErrorAlert } from '../../shared/ui/error-alert/error-alert.component';
import { InputField } from '../../shared/ui/input-field/input-field.component';
import { MembersService } from './members.service';
import { WORKSPACE_ROLES, memberFieldSpec, roleLabel, type Member } from './members.types';

// A change that waits for a confirmation. No roleName means removal.
type PendingChange = { member: Member; roleName?: string };

type MemberCell = TemplateRef<{ $implicit: Member }>;

@Component({
  selector: 'app-members-page',
  imports: [
    Badge,
    Button,
    Card,
    CollectionFilters,
    CollectionToolbar,
    DataTable,
    DatePipe,
    ErrorAlert,
    InputField,
  ],
  providers: [MembersService],
  templateUrl: './members-page.component.html',
  styleUrl: './members-page.component.scss',
})
export class MembersPage {
  protected readonly members = inject(MembersService);
  private readonly router = inject(Router);
  private readonly toaster = inject(ToasterService);

  protected readonly fieldSpec = memberFieldSpec;
  protected readonly roles = WORKSPACE_ROLES;
  protected readonly roleLabel = roleLabel;

  protected readonly newEmail = signal('');
  protected readonly newRole = signal('tenant_viewer');
  protected readonly actionError = signal('');
  protected readonly pending = signal<PendingChange | null>(null);

  protected readonly sortDirection = computed<'asc' | 'desc'>(() =>
    this.members.query().sortDirection === 'SORT_DIRECTION_ASC' ? 'asc' : 'desc',
  );

  protected readonly confirmation = computed(() => {
    const change = this.pending();
    if (!change) return '';
    const { member, roleName } = change;
    if (roleName) {
      return `Change your own role to ${roleLabel(roleName)}? You will no longer be able to manage members.`;
    }
    return this.isSelf(member)
      ? 'Remove yourself? You will lose access to this workspace.'
      : `Remove ${member.name}? They will lose access to this workspace.`;
  });

  private readonly nameCell = viewChild.required<MemberCell>('nameCell');
  private readonly roleCell = viewChild.required<MemberCell>('roleCell');
  private readonly addedCell = viewChild.required<MemberCell>('addedCell');
  private readonly actionsCell = viewChild.required<MemberCell>('actionsCell');

  protected readonly columns = computed<DataTableColumn<Member>[]>(() => [
    { key: 'name', header: 'Name', cellTemplate: this.nameCell() },
    { key: 'email', header: 'Email', cell: (row) => row.email },
    { key: 'roleName', header: 'Role', cellTemplate: this.roleCell(), sortable: true },
    { key: 'createdAt', header: 'Added', cellTemplate: this.addedCell(), sortable: true },
    ...(this.members.canManage()
      ? [{ key: 'actions', header: '', cellTemplate: this.actionsCell() }]
      : []),
  ]);

  protected isSelf(member: Member): boolean {
    return member.userId === this.members.currentUserId;
  }

  protected isCreator(member: Member): boolean {
    return member.userId === this.members.rootUserId();
  }

  protected canChange(member: Member): boolean {
    return this.members.canManage() && !this.isCreator(member);
  }

  protected async onAdd(event: SubmitEvent) {
    event.preventDefault();
    const email = this.newEmail().trim();
    if (!email) return;
    const result = await this.members.add(email, this.newRole());
    this.actionError.set(result.message);
    if (!result.success) return;
    this.newEmail.set('');
    this.toaster.success(
      result.createdUser
        ? `Added ${email}. They have no account yet: they can sign in with Google or set a password with "Forgot password".`
        : `Added ${email}.`,
      result.createdUser ? 10000 : undefined,
    );
    this.members.reload();
  }

  protected onRoleChange(member: Member, select: HTMLSelectElement) {
    const roleName = select.value;
    // Show the saved role until the change is saved.
    select.value = member.roleName;
    if (roleName === member.roleName) return;
    const change = { member, roleName };
    this.actionError.set('');
    if (this.isSelf(member)) this.pending.set(change);
    else void this.apply(change);
  }

  protected onRemove(member: Member) {
    this.actionError.set('');
    this.pending.set({ member });
  }

  protected onConfirm() {
    const change = this.pending();
    this.pending.set(null);
    if (change) void this.apply(change);
  }

  private async apply({ member, roleName }: PendingChange) {
    const result = roleName
      ? await this.members.changeRole(member.userId, roleName)
      : await this.members.remove(member.userId);
    this.actionError.set(result.message);
    if (!result.success) return;
    if (!roleName && this.isSelf(member)) {
      this.toaster.success('You left the workspace.');
      void this.router.navigateByUrl('/');
      return;
    }
    this.toaster.success(
      roleName ? `${member.name} is now ${roleLabel(roleName)}.` : `Removed ${member.name}.`,
    );
    this.members.reload();
  }

  protected onSearch(search: string) {
    this.members.updateQuery({ search });
  }

  protected onFiltersChange(filters: CollectionFilter[]) {
    this.members.updateQuery({ filters });
  }

  protected onSortChange(sort: DataTableSort) {
    this.members.updateQuery({
      sortBy: sort.active,
      sortDirection: sort.direction === 'asc' ? 'SORT_DIRECTION_ASC' : 'SORT_DIRECTION_DESC',
    });
  }

  protected onPageChange(event: { pageIndex: number; pageSize: number }) {
    this.members.updateQuery({ page: event.pageIndex + 1, pageSize: event.pageSize });
  }
}
