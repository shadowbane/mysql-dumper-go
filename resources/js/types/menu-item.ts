import { BaseModel } from '@/types/base-model';

export interface Role extends BaseModel {
    name: string;
}

export interface MenuItem extends BaseModel {
    name: string;
    grouping: string | null;
    link: string | null;
    parent_id: number | null;
    icon: string | null;
    lft: number | null;
    rgt: number | null;
    depth: number | null;
    parent?: MenuItem | null;
    roles?: Role[];
}

export interface ParentOption {
    id: number;
    name: string;
}

// Tree item for dnd-kit-sortable-tree (used in reorder page)
export interface MenuItemTreeData {
    name: string;
    icon: string | null;
}

// Reorder item sent to backend
export interface ReorderItem {
    item_id: number;
    parent_id: number | null;
    depth: number;
    left: number;
    right: number;
}
