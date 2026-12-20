import { type MenuItemData, type SharedData } from '@/types';
import { router, usePage } from '@inertiajs/react';
import { useCallback, useEffect, useMemo, useRef } from 'react';

const SIDEBAR_STORAGE_KEY = 'sidebar-menu-cache';

function getStoredSidebar(): MenuItemData[] | null {
    try {
        const stored = localStorage.getItem(SIDEBAR_STORAGE_KEY);
        if (stored) {
            return JSON.parse(stored);
        }
    } catch {
        // Ignore parse errors
    }
    return null;
}

function storeSidebar(data: MenuItemData[]): void {
    try {
        localStorage.setItem(SIDEBAR_STORAGE_KEY, JSON.stringify(data));
    } catch {
        // Ignore storage errors
    }
}

function isDataEqual(a: MenuItemData[] | null, b: MenuItemData[] | null): boolean {
    if (a === null || b === null) return a === b;
    return JSON.stringify(a) === JSON.stringify(b);
}

export function useSidebarMenu() {
    const { sidebar } = usePage<SharedData>().props;
    const hasFetched = useRef(false);
    const cachedData = useRef<MenuItemData[] | null>(getStoredSidebar());

    // Derive menu items: prefer server data, fallback to cache
    const menuItems = useMemo(() => {
        if (sidebar && Array.isArray(sidebar)) {
            // Update cache if data has changed
            if (!isDataEqual(cachedData.current, sidebar)) {
                storeSidebar(sidebar);
                cachedData.current = sidebar;
            }
            return sidebar;
        }
        return cachedData.current;
    }, [sidebar]);

    const fetchSidebar = useCallback(() => {
        if (hasFetched.current) return;
        hasFetched.current = true;

        router.reload({
            only: ['sidebar'],
        });
    }, []);

    // Trigger fetch on mount
    useEffect(() => {
        fetchSidebar();
    }, [fetchSidebar]);

    // Loading is true when we have no data at all
    const isLoading = !menuItems && !hasFetched.current;

    return {
        menuItems,
        isLoading,
    };
}
