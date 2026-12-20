import { type MenuItemData } from '@/types';

/**
 * Check if any descendant (including self) has an active link
 */
export function hasActiveDescendant(item: MenuItemData, currentUrl: string): boolean {
    // Check if current item is active (but not '#' links)
    if (item.link && item.link !== '#' && currentUrl.startsWith(item.link)) {
        return true;
    }
    // Check children recursively
    if (item.children && item.children.length > 0) {
        return item.children.some((child) => hasActiveDescendant(child, currentUrl));
    }
    return false;
}

/**
 * Convert arbitrary menu/group name to a dictionary key.
 * E.g., "Users & Navigation" -> "users_and_navigation"
 */
export function getMenuKey(name: string): string {
    if (!name) return '';
    return name
        .toLowerCase()
        .replace(/&/g, 'and')
        .replace(/[^a-z0-9]+/g, '_')
        .replace(/^_+|_+$/g, '');
}

/**
 * Translate a menu name using the i18n t function with fallback to original name.
 * Also checks the link route as fallback if name doesn't match a dictionary entry.
 */
export function translateMenu(
    name: string,
    t: (key: string) => string,
    link?: string | null,
): string {
    if (!name) return '';

    // 1. Try translating by name
    const key = getMenuKey(name);
    const path = `sidebar.${key}`;
    const translated = t(path);
    if (translated !== path) {
        return translated;
    }

    // 2. Try translating by link (e.g. "letter-incoming" -> "letter_incoming")
    if (link && link !== '#') {
        const cleanLink = link.replace(/^\/+|\/+$/g, '').replace(/^admin\//, '');
        const linkKey = getMenuKey(cleanLink);
        const linkPath = `sidebar.${linkKey}`;
        const translatedLink = t(linkPath);
        if (translatedLink !== linkPath) {
            return translatedLink;
        }
    }

    return name;
}
