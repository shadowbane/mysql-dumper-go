import { InertiaLinkProps, router } from '@inertiajs/react';
import { type ClassValue, clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
    return twMerge(clsx(inputs));
}

export function isSameUrl(
    url1: NonNullable<InertiaLinkProps['href']>,
    url2: NonNullable<InertiaLinkProps['href']>,
) {
    return resolveUrl(url1) === resolveUrl(url2);
}

export function resolveUrl(url: NonNullable<InertiaLinkProps['href']>): string {
    return typeof url === 'string' ? url : url.url;
}

/**
 * Navigate to a URL while preserving state and scroll position.
 * Used for data table filtering, sorting, pagination, and search.
 */
export function navigateWithState(url: URL, only?: string[]): void {
    const options = {
        preserveState: true,
        preserveScroll: true,
        ...(only && only.length > 0 && { only }),
    };

    router.get(url.pathname + url.search, {}, options);
}
