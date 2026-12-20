import { cn } from '@/lib/utils';
import { icons, type LucideProps } from 'lucide-react';
import { createElement, type ComponentType } from 'react';

interface DynamicIconProps extends Omit<LucideProps, 'ref' | 'name'> {
    name: string | null;
}

/**
 * Get a Lucide icon component by name
 * Supports PascalCase (Settings), kebab-case (layout-grid), or snake_case (layout_grid)
 */
export function getIconByName(iconName: string | undefined | null): ComponentType<LucideProps> | null {
    if (!iconName) return null;

    // Convert kebab-case or snake_case to PascalCase
    const formattedName = iconName
        .split(/[-_]/)
        .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
        .join('');

    // icons object contains all Lucide icons keyed by PascalCase name
    const Icon = icons[formattedName as keyof typeof icons];
    return Icon ?? null;
}

export function DynamicIcon({ name, className, ...props }: DynamicIconProps) {
    const Icon = getIconByName(name);
    if (!Icon) return null;

    return createElement(Icon, {
        className: cn('size-4', className),
        ...props,
    });
}