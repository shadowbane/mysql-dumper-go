/**
 * Force light theme. Dark mode is disabled project-wide.
 *
 * Kept as a single export so `app.tsx` can call it on boot without pulling
 * in the cookie/localStorage/axios machinery the previous switcher needed.
 * If dark mode is reintroduced later, restore the original `useAppearance`
 * hook (see git history of this file).
 */
export function initializeTheme(): void {
    document.documentElement.classList.remove('dark');
    document.documentElement.style.colorScheme = 'light';
}
