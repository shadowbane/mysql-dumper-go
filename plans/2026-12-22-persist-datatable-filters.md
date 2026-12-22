# Persist Last DataTable Filter State in `localStorage`

## Goal

Automatically remember and restore the last active filter, search, and sort state for every server-side `<DataTable>` (`resources/js/components/ui/data-table-server-side.tsx`) in browser `localStorage`, scoped per user and route path. When a user filters a list (e.g. `/settings`), navigates to edit/view a record, and returns to the list via Back, Cancel, or a post-save redirect (with no query string), their previous filters are automatically restored.

This applies automatically to all 9 pages using `DataTable` (`/settings`, `/data-sources`, `/backup-logs`, `/schedules`, `/queue`, `/user`, `/destinations`, `/role`, `/menu-item`) with no per-page wiring required.

## Assumptions

1. **Persisted params**: Only table-owned query params (`ownedParamNames`: `search`, `sort`, `direction`, and each configured filter's param names including `_from`/`_to` for `date_range` and `_min`/`_max` for `number_range`) are persisted. Pagination (`page`, `perPage`) and foreign/page-owned query params are intentionally **not** persisted (restoring a stale `page=5` after edits/deletes risks landing on an empty page).
2. **Storage scope & key format**: `datatable:filters:v1:${userId}:${path}` where `userId = auth.user.id ?? 'guest'` and `path = currentUrl.split('?')[0].split('#')[0]`. This isolates state per authenticated user and per route path, paralleling the existing `datatable:columns:v1:...` convention in the same file (without altering column visibility persistence).
3. **URL precedence & pagination guard**: If the URL already contains any table-owned query param (e.g. a bookmarked URL or browser Back to a filtered URL), the URL wins and overwrites the stored state in `localStorage`. If the URL has no owned params and `page > 1`, restore is skipped so an explicit paginated URL is not clobbered.
4. **History, navigation & same-page redirects**: Restoring persisted params uses `router.get(..., { preserveState: true, preserveScroll: true, replace: true, only: onlyProps })` so browser Back returns cleanly instead of trapping the user in a restore loop. Driving restore from `currentUrl` (keyed via `lastHandledUrlRef`) also ensures same-page mutations that redirect to the clean index URL without unmounting `DataTable` (e.g. `router.delete` in `handleDelete`, destinations toggle, queue `runPost`/`runDelete`) automatically re-apply saved filters.
5. **Single-file change**: Keep all persistence logic directly inside `resources/js/components/ui/data-table-server-side.tsx` (matching existing `columnVisibility` persistence in that file) with an optional `persistFilters?: boolean` prop defaulting to `true`. Do **not** touch `vite.config.ts` (unrelated local modification).

## Phases Overview

| # | Phase | Scope | Status | Done |
|---|-------|-------|--------|------|
| 1 | Helpers & Prop | Add `persistFilters` prop and SSR/error-safe `localStorage` filter helpers in `data-table-server-side.tsx` | done (`e26fa85`) | 2/2 |
| 2 | Persist, Restore & Clear Wiring | Stabilize `ownedParamNames`, key storage by user+path, save/prune in `updateURL` & `handleResetAll`, and add guarded `currentUrl`-driven restore `useEffect` | done (`71688ba`) | 4/4 |
| 3 | Verification | Run `types:check`, `vp lint`, `build:ssr`, and verify interactive flows across DataTable routes | in progress (2/3 static checks done; browser checklist pending login) | 2/3 |

---

## Phase 1: Pure `localStorage` Helpers & Prop

**File:** `resources/js/components/ui/data-table-server-side.tsx`

### Step 1.1 — Add module-scope filter persistence helpers
Right above `interface DataTableProps<TData, TValue>` (around line 243), add the storage prefix constant and four small, SSR-safe, `try/catch`-guarded helper functions:

```ts
const FILTER_STORAGE_PREFIX = 'datatable:filters:v1';

function extractOwnedParams(
    searchParams: URLSearchParams,
    ownedParamNames: Set<string>,
    enableSearch: boolean,
): Record<string, string> {
    const result: Record<string, string> = {};

    searchParams.forEach((value, key) => {
        if (!ownedParamNames.has(key)) return;
        if (!enableSearch && key === 'search') return;
        if (value.trim() === '') return;
        result[key] = value;
    });

    if ('direction' in result) {
        if (!('sort' in result) || (result.direction !== 'asc' && result.direction !== 'desc')) {
            delete result.direction;
        }
    }

    return result;
}

function readPersistedFilters(
    storageKey: string,
    ownedParamNames: Set<string>,
    enableSearch: boolean,
): Record<string, string> | null {
    if (typeof window === 'undefined') return null;

    try {
        const raw = window.localStorage.getItem(storageKey);
        if (!raw) return null;

        const parsed: unknown = JSON.parse(raw);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
            window.localStorage.removeItem(storageKey);
            return null;
        }

        const sanitized: Record<string, string> = {};
        for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
            if (typeof value !== 'string' || value.trim() === '') continue;
            if (!ownedParamNames.has(key)) continue;
            if (!enableSearch && key === 'search') continue;
            sanitized[key] = value;
        }

        if ('direction' in sanitized) {
            if (!('sort' in sanitized) || (sanitized.direction !== 'asc' && sanitized.direction !== 'desc')) {
                delete sanitized.direction;
            }
        }

        if (Object.keys(sanitized).length === 0) {
            window.localStorage.removeItem(storageKey);
            return null;
        }

        return sanitized;
    } catch {
        try {
            window.localStorage.removeItem(storageKey);
        } catch {
            // Ignore storage errors (private mode, disabled storage, quota).
        }
        return null;
    }
}

function writePersistedFilters(storageKey: string, params: Record<string, string>): void {
    if (typeof window === 'undefined') return;

    try {
        if (Object.keys(params).length === 0) {
            window.localStorage.removeItem(storageKey);
        } else {
            window.localStorage.setItem(storageKey, JSON.stringify(params));
        }
    } catch {
        // localStorage unavailable (private mode, quota) — filters still work via URL.
    }
}

function clearPersistedFilters(storageKey: string): void {
    if (typeof window === 'undefined') return;

    try {
        window.localStorage.removeItem(storageKey);
    } catch {
        // Ignore storage errors.
    }
}
```

### Step 1.2 — Add `persistFilters` prop to `DataTableProps` and destructuring
1. In `DataTableProps<TData, TValue>` (around line 270, near `enableColumnVisibility`), add:
   ```ts
   /** Persist the last filter/search/sort state in browser localStorage per user and route. Defaults to true. */
   persistFilters?: boolean;
   ```
2. In the `DataTable` component parameter destructuring (around line 316, near `enableColumnVisibility = true`), add:
   ```ts
   persistFilters = true,
   ```

### Phase 1 Verification
- Command: `npm run types:check`
- Expected result: Exits `0` with no TypeScript errors (note: if `vp check` flags unused helpers before Phase 2, proceed directly into Phase 2 before running `npm run check`).

---

## Phase 2: Wire Persistence, `currentUrl`-Driven Restore, and Clear Flows

**File:** `resources/js/components/ui/data-table-server-side.tsx`

### Step 2.1 — Compute `filterSignature` once and derive `ownedParamNames` from it
Most consumer pages pass inline `filters={[...]}` literals, creating a new array reference every render. Stabilizing `ownedParamNames` via `filterSignature` prevents spurious effect re-runs and requires no `eslint-disable` comments (important because `vite.config.ts` sets `lint.options.denyWarnings: true`).

1. Immediately after `const {url: currentUrl, props: pageProps} = usePage();` (line 334), add:
   ```ts
   const filterSignature = filters.map((f) => `${f.identifier}:${f.type}`).join('|');
   ```
2. In the existing URL-derivation `useEffect` dependency array (line 627), replace `filters.map(f => `${f.identifier}:${f.type}`).join('|')` with `filterSignature`:
   ```ts
   }, [currentUrl, filterSignature]);
   ```
3. Update `ownedParamNames` (lines 1065–1081) so it derives directly from `filterSignature`:
   ```ts
   const ownedParamNames = useMemo(() => {
       const owned = new Set<string>(['search', 'sort', 'direction']);

       if (filterSignature) {
           filterSignature.split('|').forEach((entry) => {
               const separatorIndex = entry.lastIndexOf(':');
               if (separatorIndex === -1) return;
               const identifier = entry.slice(0, separatorIndex);
               const type = entry.slice(separatorIndex + 1);
               owned.add(identifier);
               if (type === 'date_range') {
                   owned.add(`${identifier}_from`);
                   owned.add(`${identifier}_to`);
               }
               if (type === 'number_range') {
                   owned.add(`${identifier}_min`);
                   owned.add(`${identifier}_max`);
               }
           });
       }

       return owned;
   }, [filterSignature]);
   ```

### Step 2.2 — Define `filterStorageKey` and `lastHandledUrlRef`
Immediately after `ownedParamNames` (right before `updateURL`), add:

```ts
const currentUserId =
    (pageProps as { auth?: { user?: { id?: number | string } | null } }).auth?.user?.id ?? 'guest';

const filterStorageKey = useMemo(() => {
    const path = currentUrl.split('?')[0].split('#')[0];

    return `${FILTER_STORAGE_PREFIX}:${currentUserId}:${path}`;
}, [currentUserId, currentUrl]);

// Tracks the last `${filterStorageKey}::${currentUrl}` processed by the restore effect.
// Prevents duplicate visits on re-renders or React StrictMode while still re-applying
// saved filters after same-page redirects (e.g. handleDelete, destinations toggle, queue
// actions) that navigate back to the clean index URL without unmounting DataTable.
const lastHandledUrlRef = React.useRef<string | null>(null);
```

### Step 2.3 — Persist / prune state in `updateURL` and explicitly clear in `handleResetAll`
1. Inside `updateURL` (lines 1083–1129), right after the `Object.entries(params).forEach(...)` loop (line 1115) and before calling `router.get(...)`, add:
   ```ts
   if (persistFilters && !isPageChangeOnly) {
       const ownedParams = extractOwnedParams(url.searchParams, ownedParamNames, enableSearch);
       writePersistedFilters(filterStorageKey, ownedParams);
   }
   ```
   Update `updateURL`'s dependency array (line 1129) to:
   ```ts
   }, [pageParamName, onlyProps, ownedParamNames, persistFilters, enableSearch, filterStorageKey]);
   ```
   This handles:
   - Adding/changing search, any filter, or sort → saves updated owned params synchronously before `router.get`.
   - Manually clearing the last individual filter or clearing search → `ownedParams` is `{}` → `writePersistedFilters` synchronously removes the `localStorage` key before `router.get` navigates, so when `currentUrl` updates to the clean URL, `readPersistedFilters(...)` returns `null` and does not re-trigger restore.
   - Pagination (`isPageChangeOnly === true`) → leaves persisted filter state untouched.
2. In `handleResetAll` (lines 1364–1370), synchronously clear `localStorage` immediately before `updateURL({})` so the clean-URL navigation never re-triggers restore:
   ```ts
   const handleResetAll = () => {
       if (persistFilters) {
           clearPersistedFilters(filterStorageKey);
       }
       setSearchTerm("");
       setActiveFilters({});
       setSorting([]);
       setResetSignal(prev => prev + 1);
       updateURL({});
   };
   ```

### Step 2.4 — Add `currentUrl`-driven restore and URL-sync `useEffect`
Immediately after `updateURL` (around line 1135), add:

```ts
useEffect(() => {
    if (!persistFilters) return;

    const restoreKey = `${filterStorageKey}::${currentUrl}`;
    if (lastHandledUrlRef.current === restoreKey) return;
    lastHandledUrlRef.current = restoreKey;

    const url = new URL(currentUrl, window.location.origin);
    const currentOwnedParams = extractOwnedParams(url.searchParams, ownedParamNames, enableSearch);
    const hasOwnedUrlParams = Object.keys(currentOwnedParams).length > 0;

    if (hasOwnedUrlParams) {
        writePersistedFilters(filterStorageKey, currentOwnedParams);
        return;
    }

    // Do not clobber explicit pagination (?page=2+) when no owned filter params are present.
    const rawPage = url.searchParams.get(pageParamName);
    const pageNumber = rawPage ? Number(rawPage) : 1;
    if (Number.isFinite(pageNumber) && pageNumber > 1) {
        return;
    }

    const persisted = readPersistedFilters(filterStorageKey, ownedParamNames, enableSearch);
    if (!persisted) return;

    // Drop any page param so restored filters always start on page 1.
    url.searchParams.delete(pageParamName);
    Object.entries(persisted).forEach(([key, value]) => {
        url.searchParams.set(key, value);
    });

    const hash = url.hash || window.location.hash;
    router.get(
        url.pathname + url.search + hash,
        {},
        {
            preserveState: true,
            preserveScroll: true,
            replace: true,
            ...(onlyProps ? { only: onlyProps } : {}),
        },
    );
}, [currentUrl, filterStorageKey, pageParamName, onlyProps, ownedParamNames, persistFilters, enableSearch]);
```

Why this works cleanly without extra refs:
- **Re-renders with inline `onlyProps={['...']}` arrays**: Even when `onlyProps` has a new array identity each render, `restoreKey` (`${filterStorageKey}::${currentUrl}`) is unchanged, so `lastHandledUrlRef.current === restoreKey` short-circuits immediately.
- **Same-page redirects (`router.delete`, destinations toggle, queue `runPost`/`runDelete`)**: Because `currentUrl` changes from e.g. `/schedules?search=daily` to `/schedules`, `restoreKey` changes, the effect runs, sees no owned params and `page <= 1`, reads the saved filters, and re-applies them via `replace: true`.
- **Reset All & clearing last filter**: Both `handleResetAll` and `updateURL` synchronously remove the `localStorage` key before `router.get` navigates, so when `currentUrl` updates to `/settings?page=1`, `readPersistedFilters(...)` returns `null` and does not re-trigger.

### Phase 2 Verification
- Command: `npm run types:check && npm run check`
- Expected result: `npm run types:check` exits `0` with zero TypeScript errors. Inspect `npm run check` (`vp check`) output: confirm zero lint errors/warnings in `resources/js/components/ui/data-table-server-side.tsx`. If pre-existing formatting differences exist in unrelated lines of `data-table-server-side.tsx`, scope formatting checks to edited lines only—do not reformat unrelated lines.

---

## Phase 3: End-to-End Build & Behavioral Verification

### Step 3.1 — Static typecheck, lint, and production + SSR builds
- Commands:
  ```bash
  npm run types:check
  npm run check
  npm run build:ssr
  ```
- Expected result:
  - `npm run types:check` exits `0`.
  - `npm run check` (runs `vp check`): inspect the output; aim for exit `0` across the project. If `vp check` reports pre-existing formatting differences in unrelated lines of `resources/js/components/ui/data-table-server-side.tsx`, verify our edited lines match `vp check` formatting and confirm zero lint diagnostics on `data-table-server-side.tsx` without reformatting unrelated code.
  - `npm run build:ssr` exits `0`, confirming no unguarded `window`/`localStorage` usage breaks SSR bundling.

### Step 3.2 — Git diff review
- Commands:
  ```bash
  git diff --stat
  ```
- Expected result: Only `resources/js/components/ui/data-table-server-side.tsx` is modified for this feature (`vite.config.ts` remains untouched).

### Step 3.3 — Runtime / Browser Verification Checklist
Verify against a running app instance (via browser or Playwright CLI) using the actual routes from `routes/web.go` (`/settings`, `/queue`, `/user`, `/role`, `/menu-item`, `/schedules`, `/destinations`, `/backup-logs`, `/data-sources`):

1. **Settings filter → Edit → Save → Return (`/settings`)**:
   - Visit `/settings`, enter a search query and select a `Group` filter.
   - Verify `localStorage.getItem('datatable:filters:v1:<userId>:/settings')` stores `{"search":"...","group":"..."}`.
   - Click a row → Edit → click **Save Setting** (backend redirects to `/settings`).
   - Confirm URL restores `?search=...&group=...`, inputs/selects display the restored values, filtered rows render, and only one success flash toast appears.
2. **Settings filter → Edit → Back / Cancel (`/settings`)**:
   - Click a row → click **Back** (or **Cancel**) → confirm filters restore automatically.
3. **Same-page action while filtered — no unmount (`/schedules`, `/destinations`, or `/queue`)**:
   - Filter or search on `/schedules` and delete a row via `handleDelete` (or toggle active on `/destinations`, or retry/forget a failed job while searching on `/queue`).
   - Confirm that after the backend redirects to the clean index URL (`/schedules`, `/destinations`, or `/queue`) without unmounting `DataTable`, the saved filter/search is automatically re-applied and the table remains filtered.
4. **Browser Back behavior (auto-restore & from filtered URL)**:
   - **No trap after auto-restore**: Navigate from `/dashboard` → `/settings` (auto-restores `?search=...&group=...` via `replace: true`) → press browser Back → confirm navigation returns cleanly to `/dashboard`.
   - **Back from a filtered URL**: Starting on `/settings`, apply filter 1 (`group=...`), then add filter 2 (`search=...`), then press browser Back → confirm URL returns to filter 1 (`?page=1&group=...`), table updates to filter 1, and `localStorage` updates to `{"group":"..."}`. Press browser Back again → confirm there is no infinite reload/redirect loop.
5. **Reset All & manual filter clear (`/settings`)**:
   - Click **Reset All** → confirm `localStorage` key `datatable:filters:v1:<userId>:/settings` is removed; navigate to `/dashboard` and back to `/settings` → confirm table remains unfiltered.
   - Apply a single filter, then clear it via its individual clear (`X`) button → confirm `localStorage` key is removed immediately and does not resurrect on revisit.
6. **Explicit URL precedence & pagination guard (`/settings`)**:
   - With `group=backup` saved in `localStorage`, navigate directly to `/settings?group=mail` → confirm URL stays `group=mail`, table filters by `mail`, and `localStorage` updates to `{"group":"mail"}`.
   - With `group=mail` saved in `localStorage`, navigate directly to `/settings?page=2` → confirm page 2 is preserved and not overwritten with saved filters.
7. **Corrupt / stale `localStorage` resilience (`/settings`)**:
   - Set `localStorage.setItem('datatable:filters:v1:<userId>:/settings', '{bad json')` and reload `/settings` → confirm no console error and corrupt key is removed.
   - Set `localStorage.setItem('datatable:filters:v1:<userId>:/settings', '{"unknown_key":"foo","page":"5"}')` and reload `/settings` → confirm no navigation loop and stale key is removed.
8. **Other DataTable routes & path isolation (`/backup-logs`, `/user`, `/role`, `/menu-item`)**:
   - Test at least one page with range/multi-select filters (e.g. `/backup-logs` date range + status, or `/user` multi-select `role` filter) → confirm filters persist under their own path key (`datatable:filters:v1:<userId>:/backup-logs`, `datatable:filters:v1:<userId>:/user`) without leaking to `/settings`, `/queue`, `/role`, or `/menu-item`, and restore properly when returning from a detail/edit page.
