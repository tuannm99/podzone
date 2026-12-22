export type TenantMembership = {
  tenantId: string;
  userId: number;
  roleId?: number;
  roleName: string;
  status: string;
  createdAt?: string;
  updatedAt?: string;
};

export function formatRoleLabel(roleName: string): string {
  return roleName
    .split('_')
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
}

export type CreateWorkspaceInput = { name: string; slug: string };

export type CreateWorkspaceResult =
  | { success: true; tenantId: string }
  | { success: false; reason: 'slug-taken' | 'failed' | 'created-not-opened'; message: string };

// Folds accents first so "Cửa hàng Đà Lạt" becomes "cua-hang-da-lat".
export function slugify(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/đ/g, 'd')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}
