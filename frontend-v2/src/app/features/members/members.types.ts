import type { CollectionFieldSpec } from '../../shared/services/collection-field-spec';

export type Member = {
  userId: number;
  name: string;
  email: string;
  roleName: string;
  active: boolean;
  createdAt: string;
};

export const WORKSPACE_ROLES = [
  { value: 'tenant_owner', label: 'Owner' },
  { value: 'tenant_admin', label: 'Admin' },
  { value: 'tenant_editor', label: 'Editor' },
  { value: 'tenant_viewer', label: 'Viewer' },
];

export function roleLabel(roleName: string): string {
  return WORKSPACE_ROLES.find((role) => role.value === roleName)?.label ?? roleName;
}

// Names and emails belong to auth, so IAM can search them but not filter or
// sort by them.
export const memberFieldSpec: CollectionFieldSpec<Member>[] = [
  {
    field: 'roleName',
    label: 'Role',
    kind: 'enum',
    filterable: true,
    sortable: true,
    options: WORKSPACE_ROLES,
  },
  { field: 'createdAt', label: 'Added', kind: 'timestamp', filterable: true, sortable: true },
];

// The gateway writes 64-bit numbers as strings.
type WireNumber = number | string;

export type MembersResponse = {
  memberships?: {
    userId: WireNumber;
    roleName: string;
    status: string;
    createdAt?: string;
  }[];
  users?: { id: WireNumber; email?: string; username?: string; displayName?: string }[];
  rootUserId?: WireNumber;
};

// Auth generates these usernames for accounts whose owner never chose one.
const GENERATED_USERNAME = /^(invited|google)_/;

export function toMembers(response: MembersResponse): Member[] {
  const users = new Map((response.users ?? []).map((user) => [Number(user.id), user]));
  return (response.memberships ?? []).map((membership) => {
    const userId = Number(membership.userId);
    const user = users.get(userId);
    return {
      userId,
      name:
        user?.displayName ||
        (user?.username && !GENERATED_USERNAME.test(user.username) ? user.username : '') ||
        user?.email ||
        `User ${userId}`,
      email: user?.email ?? '',
      roleName: membership.roleName,
      active: membership.status === 'active',
      createdAt: membership.createdAt ?? '',
    };
  });
}
