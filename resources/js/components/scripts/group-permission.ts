import { Permission, PermissionGroup } from '@/types/role';

/**
 * Group permissions by shortname for the permission matrix.
 */
export function groupPermissions(permissions: Permission[]): PermissionGroup[] {
    const groups: Map<string, PermissionGroup> = new Map();

    permissions.forEach((permission) => {
        const shortname = permission.shortname || 'Other';
        const action = permission.name.split('@').pop()?.toLowerCase();

        if (!groups.has(shortname)) {
            groups.set(shortname, { shortname });
        }

        const group = groups.get(shortname)!;
        if (action === 'view') {
            group.view = permission;
        } else if (action === 'create') {
            group.create = permission;
        } else if (action === 'update') {
            group.update = permission;
        } else if (action === 'delete') {
            group.delete = permission;
        }
    });

    return Array.from(groups.values()).sort((a, b) =>
        a.shortname.localeCompare(b.shortname),
    );
}
