import { BaseModel } from '@/types/base-model';

export interface Permission extends BaseModel {
    name: string;
    shortname: string | null;
    guard_name: string;
    description?: string | null;
}

export interface Role extends BaseModel {
    name: string;
    guard_name?: string;
    users_count?: number;
    menu_items?: MenuItemForRole[];
    permissions?: Permission[];
}

export interface MenuItemForRole {
    id: number;
    name: string;
    parent_id: number | null;
    icon: string | null;
    grouping: string | null;
    depth: number | null;
}

/**
 * Permission grouped by shortname for the permission matrix table.
 * Each group can have up to 4 permissions: view, create, update, delete
 */
export interface PermissionGroup {
    shortname: string;
    view?: Permission;
    create?: Permission;
    update?: Permission;
    delete?: Permission;
}

/**
 * Role option for the form checkbox list with its permission IDs.
 */
export interface RoleOption {
    id: number;
    name: string;
    permission_ids: number[];
}
