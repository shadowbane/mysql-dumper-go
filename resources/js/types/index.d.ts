import { InertiaLinkProps } from '@inertiajs/react';
import { LucideIcon } from 'lucide-react';
import { BaseModel } from '@/types/base-model';
import { Permission } from '@/types/role';

declare module '@inertiajs/core' {
    interface PageProps extends InertiaPageProps {
        name: string;
        appVersion?: string;
        auth: Auth;
        sidebarOpen: boolean;
        locale: string;
        layoutStyle: 'header' | 'sidebar';
        sidebar?: MenuItemData[];
        errors?: string[] | Record<string, string | string[]> | null;

        // Flash messages
        flash?: FlashMessages;

        // Impersonation
        impersonating?: {
            active: boolean;
            targetUser: { id: number; name: string } | null;
        };
        canImpersonate?: boolean;

        [key: string]: unknown; // Allows other additional props
    }
}

export interface SharedData {
    name: string;
    appVersion?: string;
    auth: Auth;
    sidebarOpen: boolean;
    locale: string;
    layoutStyle: 'header' | 'sidebar';
    sidebar?: MenuItemData[];
    errors?: string[] | Record<string, string | string[]> | null;

    // Flash messages
    flash?: FlashMessages;

    // Impersonation
    impersonating?: {
        active: boolean;
        targetUser: { id: number; name: string } | null;
    };
    canImpersonate?: boolean;

    [key: string]: unknown; // Allows other additional props
}

export interface FlashMessages {
    success?: string;
    error?: string;
    warning?: string;
    info?: string;
}

export interface Auth {
    user: User;
}

export interface BreadcrumbItem {
    title: string;
    href: string;
}

export interface NavGroup {
    title: string;
    items: NavItem[];
}

export interface NavItem {
    title: string;
    href: NonNullable<InertiaLinkProps['href']>;
    icon?: LucideIcon | null;
    isActive?: boolean;
}

export interface MenuItemData {
    id: number;
    name: string;
    fullname: string;
    grouping: string | null;
    link: string | null;
    parentId: number | null;
    lft?: number | null;
    icon: string | null;
    children: MenuItemData[];
}

export interface User extends BaseModel {
    name: string;
    email: string;
    avatar?: string;
    email_verified_at: string | null;
    last_login_at?: string | null;
    last_active_at?: string | null;
    is_administrator?: boolean;
    can_lock_backup?: boolean;
    can_unlock_backup?: boolean;

    roles?: Role[];
    permissions?: Permission[];
    [key: string]: unknown; // This allows for additional properties...
}
