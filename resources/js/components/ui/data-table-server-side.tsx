import {
    ColumnDef,
    flexRender,
    getCoreRowModel,
    getExpandedRowModel,
    getSortedRowModel,
    Row,
    SortingState,
    Updater,
    useReactTable,
    VisibilityState,
} from "@tanstack/react-table";
import {router, usePage} from "@inertiajs/react";
import React, {useState, useEffect, useMemo, useCallback} from "react";
import {
    Search,
    MoreHorizontal,
    Eye,
    Pencil,
    Trash,
    Plus,
    ChevronDown,
    ChevronRight,
    Ban,
    ArrowRight,
    Info,
    Loader2,
    Columns3,
    SlidersHorizontal
} from "lucide-react";
import {Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle} from "./sheet";
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from "@/components/ui/table";
import {Input} from "@/components/ui/input";
import {Button} from "@/components/ui/button";
import {PaginatedResponse} from "@/types/paginated-response";
import {Pagination} from "./pagination";
import {FilterProps, FilterValue, DateRangeFilter, SelectFilter, ComboboxFilter, NumberRangeFilter} from "./data-table/filters";
import {
    DropdownMenu,
    DropdownMenuCheckboxItem,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import {toast} from "sonner";
import {Textarea} from "@/components/ui/textarea";
import {Checkbox} from "@/components/ui/checkbox";
import {cn} from "@/lib/utils";
import {useIsMobile} from "@/hooks/use-mobile";
import {DatePicker} from "@/components/ui/date-picker";
import {Label} from "@/components/ui/label";
import {Switch} from "@/components/ui/switch";
import {Skeleton} from "@/components/ui/skeleton";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select";
import {ToggleFilterProps} from "./data-table/filters/types";
import {Tooltip, TooltipContent, TooltipProvider, TooltipTrigger} from "@/components/ui/tooltip";

// Action configuration interfaces
export type ActionConfig<TData> = {
    type: 'route' | 'command';
    label: string;
    action: string | ((row: TData) => void);
    icon?: React.ReactNode;
    placement?: 'top' | 'inline';
    order?: 'beginning' | 'end';
    /** A top action's button style; the default is the primary button. */
    variant?: 'default' | 'outline' | 'secondary';
    disabled?: boolean | ((row: TData) => boolean);
    disabledTooltip?: string | ((row: TData) => string | undefined);
    shouldShow?: (row: TData) => boolean;
};

// Separate type for create action (no row context)
export type CreateActionConfig = {
    type: 'route' | 'command';
    label: string;
    action: string | (() => void);
    icon?: React.ReactNode;
    disabled?: boolean;
};

export interface TableActionsConfig<TData> {
    create?: CreateActionConfig;
    preview?: {
        enabled: boolean | ((row: TData) => boolean);
        baseUrl: string;
        onClick?: (row: TData) => void;
        label?: string;
        shouldShow?: (row: TData) => boolean;
    };
    edit?: {
        enabled: boolean | ((row: TData) => boolean);
        baseUrl?: string;
        onClick?: (row: TData) => void;
        label?: string;
        shouldShow?: (row: TData) => boolean;
    };
    delete?: {
        enabled: boolean | ((row: TData) => boolean);
        onClick?: (id: number | string, row: TData) => void;
        name?: string;
        value?: string | ((row: TData) => string);
        baseUrl?: string;
        label?: string;
        shouldShow?: (row: TData) => boolean;
        /**
         * Why this row can't be deleted, shown under a disabled Delete instead
         * of letting the user confirm and then be refused. Nothing, or an
         * empty string, leaves Delete as it is.
         */
        disabledReason?: (row: TData) => string | null | undefined;
    };
    cancel?: {
        enabled: boolean | ((row: TData) => boolean);
        onClick?: (id: number | string) => void;
        name?: string;
        value?: string | ((row: TData) => string);
        baseUrl?: string;
        label?: string;
        shouldShow?: (row: TData) => boolean;
        /** What else cancelling this row does, said before it is confirmed; null for nothing. */
        consequence?: (row: TData) => string | null | undefined;
    };
    additionalActions?: ActionConfig<TData>[];
}

export interface RowClickConfig<TData> {
    enabled: boolean;
    action: 'route' | 'function';
    route?: string; // Base route for navigation
    routeParam?: string; // Parameter to append to route (usually 'id')
    onClick?: (row: TData) => void; // Custom function to call on row click
    stopPropagation?: boolean; // Whether to stop propagation to avoid triggering row click when clicking cells with actions
    excludeClickOnColumns?: string[]; // Array of column keys that should not trigger the row click
    newTab?: boolean; // Whether to open the route in a new tab
}

// Form field value types
type FormFieldValue = string | number | boolean | Date | null | undefined;

// Custom form field definition
interface CustomFormField<TData> {
    type: 'date' | 'text' | 'textarea' | 'select';
    name: string;
    label: string;
    placeholder?: string;
    required?: boolean;
    defaultValue?: FormFieldValue;
    /** Required by `type: 'select'` - without options the field has nothing to offer. */
    options?: { label: string; value: string }[];
    validate?: (value: FormFieldValue, selectedItems: TData[]) => string | undefined; // Return error message if invalid
}

// Bulk actions configuration interfaces
export interface BulkAction<TData> {
    id: string;
    label: string;
    icon?: React.ReactNode;
    variant?: 'default' | 'destructive' | 'outline' | 'secondary';
    action: (selectedItems: TData[], clearSelection: () => void, formData?: Record<string, FormFieldValue>) => Promise<void> | void;
    requiresConfirmation?: boolean;
    confirmationTitle?: string;
    confirmationDescription?: string;
    isDestructive?: boolean;
    isDisabled?: (selectedItems: TData[]) => boolean;
    shouldShow?: (selectedItems: TData[]) => boolean;
    requiresReason?: boolean; // For actions that need user input
    customFormFields?: CustomFormField<TData>[];
}

export interface BulkActionsConfig<TData> {
    enabled: boolean;
    actions: BulkAction<TData>[];
    position?: 'top' | 'bottom' | 'both'; // Where to show bulk action bar
    confirmationRequired?: boolean; // Require confirmation for destructive actions
    loadingStates?: boolean; // Show loading states during bulk operations
    content?: (selectedItems: TData[]) => React.ReactNode; // Custom content rendered in the bulk actions bar
}

export interface SelectableConfig<TData> {
    enabled: boolean;
    keyField?: string; // Field to use as unique identifier (default: 'id')
    selectableCondition?: (row: TData) => boolean; // Condition for row selectability
    maxSelections?: number; // Optional limit on selections
    persistSelection?: boolean; // Persist selection in localStorage
    selectionInfo?: React.ReactNode;
}


/**
 * The data tables mounted on the page, in mount order, and the one the person
 * last used. Arrow keys page only that table, so a page with several tables
 * does not page them all at once.
 */
const keyboardTables: symbol[] = [];
let activeKeyboardTable: symbol | null = null;

// DataTable props interface
/**
 * The table's column layout, exposed to whatever a page renders in
 * `toolbarExtra`.
 *
 * Saved views need it: which columns are visible never reaches the URL — it
 * lives in this component's localStorage — so a view that only stored the query
 * string could not tell two layouts of the same unfiltered list apart.
 */
export interface DataTableViewContextValue {
    columnVisibility: VisibilityState;
    /** Replaces the layout wholesale and persists it, exactly as the menu does. */
    applyColumnVisibility: (next: VisibilityState) => void;
}

const DataTableViewContext = React.createContext<DataTableViewContextValue | null>(null);

/** Null outside a DataTable, so a toolbar control can degrade instead of throwing. */
export function useDataTableView(): DataTableViewContextValue | null {
    return React.useContext(DataTableViewContext);
}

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

interface DataTableProps<TData, TValue> {
    /** Heading above the table. Omit when the host page already renders one. */
    pageTitle?: string;
    pageSubtitle?: string;
    columns: ColumnDef<TData, TValue>[];
    data?: PaginatedResponse<TData>;
    loadingRowCount?: number;
    enableSearch?: boolean;
    searchPlaceholder?: string;
    filters?: FilterProps[];
    actions?: TableActionsConfig<TData>;
    expandable?: {
        enabled: boolean;
        renderExpanded: (row: TData) => React.ReactNode;
        hasExpandedContent?: (row: TData) => boolean;
    };
    rowClick?: RowClickConfig<TData>;
    selectable?: SelectableConfig<TData>;
    bulkActions?: BulkActionsConfig<TData>;
    /** Props to reload on filter/sort/pagination changes (for partial reloads) */
    onlyProps?: string[];
    /**
     * Shown when the query returns nothing. Distinguish "no matches for this
     * search" from "nothing here yet" so the row never reads as a dead end.
     */
    emptyState?: EmptyStateConfig;
    /** Adds a column-visibility menu to the toolbar. Defaults to true. */
    enableColumnVisibility?: boolean;
    /** Persist the last filter/search/sort state in browser localStorage per user and route. Defaults to true. */
    persistFilters?: boolean;
    /**
     * Extra controls for the filter bar - saved views, import, export. Rendered
     * inline with the filters so a list keeps one toolbar instead of growing a
     * second row of buttons above the table.
     */
    toolbarExtra?: React.ReactNode;
    /**
     * Where the rows scroll.
     *
     * `container` (the default) caps the table at 70vh with its own scrollbar
     * and a header that sticks inside it — for a list that is the whole page.
     *
     * `page` lets the table grow and the page scroll once. Use it for a list
     * that sits below other content (stat cards, banners): there a capped box
     * inside a scrolling page gives two scrollbars. The header does not stick
     * in this mode — the box still scrolls sideways on a narrow screen, and a
     * box that scrolls in either direction is what a sticky header sticks to.
     */
    scrollMode?: 'container' | 'page';
}

interface EmptyStateConfig {
    icon?: React.ComponentType<{ className?: string }>;
    /** Short and specific, e.g. "No companies yet". */
    title?: string;
    description?: string;
    action?: React.ReactNode;
}

export function DataTable<TData extends { id: number | string }, TValue>({
                                                                         pageTitle,
                                                                         pageSubtitle,
                                                                         columns,
                                                                         data,
                                                                         loadingRowCount = 5,
                                                                         enableSearch = false,
                                                                         searchPlaceholder = 'Search...',
                                                                         filters = [],
                                                                         actions,
                                                                         expandable,
                                                                         rowClick,
                                                                         selectable,
                                                                         bulkActions,
                                                                         onlyProps,
                                                                         emptyState,
                                                                         enableColumnVisibility = true,
                                                                         persistFilters = true,
                                                                         toolbarExtra,
                                                                         scrollMode = 'container',
                                                                     }: DataTableProps<TData, TValue>) {
    // Deferred loading state detection
    const isLoading = !data;
    // A phone gets the rows as cards and the filters in a sheet: a table as
    // wide as its columns showed one column of it, the rest off to the right.
    const isMobile = useIsMobile();
    const [isFilterSheetOpen, setIsFilterSheetOpen] = useState(false);
    const [sorting, setSorting] = useState<SortingState>([]);
    const [searchTerm, setSearchTerm] = useState("");
    const [activeFilters, setActiveFilters] = useState<Record<string, FilterValue | FilterValue[]>>({});
    const [expanded, setExpanded] = useState({});
    // Re-derivation trigger: changes exactly when an Inertia navigation lands.
    // No usePage generic: several repos augment Inertia's PageProps with
    // required keys, so a generic here breaks the canonical copy — the one
    // shared-prop read below casts structurally instead.
    const {url: currentUrl, props: pageProps} = usePage();
    const filterSignature = filters.map((f) => `${f.identifier}:${f.type}`).join('|');

    // Bulk actions state
    const [selectedRows, setSelectedRows] = useState<Set<string>>(new Set());
    const [selectedItemsData, setSelectedItemsData] = useState<Map<string, TData>>(new Map());
    const [bulkActionLoading, setBulkActionLoading] = useState<string | null>(null);
    const [selectAllState, setSelectAllState] = useState<'none' | 'some' | 'all'>('none');

    // Bulk action confirmation dialog state
    const [bulkConfirmOpen, setBulkConfirmOpen] = useState(false);
    const [pendingBulkAction, setPendingBulkAction] = useState<BulkAction<TData> | null>(null);
    const [pendingSelectedItems, setPendingSelectedItems] = useState<TData[]>([]);
    const [bulkActionFormData, setBulkActionFormData] = useState<Record<string, FormFieldValue>>({});
    const [bulkActionFormErrors, setBulkActionFormErrors] = useState<Record<string, string>>({});

    // Selection helper functions
    const getRowId = useCallback((row: TData): string => {
        const keyField = selectable?.keyField || 'id';
        return String((row as Record<string, unknown>)[keyField]);
    }, [selectable?.keyField]);

    const getSelectedItems = useCallback((): TData[] => {
        // Return all selected items from the stored data map
        return Array.from(selectedItemsData.values());
    }, [selectedItemsData]);

    const clearSelection = useCallback(() => {
        setSelectedRows(new Set());
        setSelectedItemsData(new Map());
        setSelectAllState('none');
    }, []);

    const updateSelectAllState = useCallback((newSelection: Set<string>) => {
        if (!data) return;
        const tableData = data.data as unknown as TData[];
        const selectableRowsOnPage = tableData.filter(row => {
            return selectable?.selectableCondition
                ? selectable.selectableCondition(row)
                : true;
        });

        const selectedOnPage = selectableRowsOnPage.filter(row =>
            newSelection.has(getRowId(row))
        );

        if (selectedOnPage.length === 0) {
            setSelectAllState('none');
        } else if (selectedOnPage.length === selectableRowsOnPage.length) {
            setSelectAllState('all');
        } else {
            setSelectAllState('some');
        }
    }, [data, selectable, getRowId]);

    // Handle bulk action execution
    const handleBulkAction = useCallback(async (action: BulkAction<TData>, selectedItems: TData[], formData?: Record<string, FormFieldValue>) => {
        try {
            setBulkActionLoading(action.id);
            await action.action(selectedItems, clearSelection, formData);
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Unknown error';
            console.error(`Failed to ${action.label.toLowerCase()}: ${errorMessage}`);
        } finally {
            setBulkActionLoading(null);
        }
    }, [clearSelection]);

    // Cleanup bulk confirmation dialog
    const cleanupBulkConfirmDialog = useCallback(() => {
        setBulkConfirmOpen(false);
        setPendingBulkAction(null);
        setPendingSelectedItems([]);
        setBulkActionFormData({});
        setBulkActionFormErrors({});
    }, []);

    const handleAdditionalLineAction = useCallback((action: ActionConfig<TData>, index: number, row: Row<TData>) => {
        // Row-level visibility, same predicate the actions-column check uses.
        // Without this a pair of mutually-exclusive actions (Mark active /
        // Mark inactive) both render, and the one that does not apply still
        // fires the handler.
        if (action.shouldShow && !action.shouldShow(row.original)) {
            return null;
        }

        const isDisabled = typeof action.disabled === 'function'
            ? action.disabled(row.original)
            : action.disabled;

        const tooltipText = isDisabled && action.disabledTooltip
            ? (typeof action.disabledTooltip === 'function' ? action.disabledTooltip(row.original) : action.disabledTooltip)
            : undefined;

        const menuItem = (
            <DropdownMenuItem
                key={index}
                onClick={(e) => {
                    e.stopPropagation();
                    if (isDisabled) return;
                    if (action.type === 'route') {
                        router.visit(action.action as string);
                    } else {
                        (action.action as (row: TData) => void)(row.original);
                    }
                }}
                className={`hover:bg-accent hover:text-accent-foreground ${isDisabled ? 'opacity-50 cursor-not-allowed' : ''}`}
                disabled={isDisabled}
            >
                {action.icon && <span className="mr-2">{action.icon}</span>}
                {action.label}
            </DropdownMenuItem>
        );

        if (tooltipText) {
            // TooltipProvider is mounted locally rather than relying on an app-root provider:
            // most services in the stack do not mount one, and Radix's Tooltip.Root throws without it.
            return (
                <TooltipProvider key={index}>
                    <Tooltip>
                        <TooltipTrigger asChild>
                            <span>{menuItem}</span>
                        </TooltipTrigger>
                        <TooltipContent>{tooltipText}</TooltipContent>
                    </Tooltip>
                </TooltipProvider>
            );
        }

        return menuItem;
    }, []);

    // Bulk Actions Bar Component
    const BulkActionsBar = useCallback(({position}: { position: 'top' | 'bottom' }) => {
        if (!bulkActions?.enabled || selectedRows.size === 0) return null;

        // Default to 'top': an unset position used to hide the bar entirely,
        // which made every configured bulk action unreachable.
        const configuredPosition = bulkActions.position ?? 'top';

        const shouldShow = position === 'top'
            ? configuredPosition === 'top' || configuredPosition === 'both'
            : configuredPosition === 'bottom' || configuredPosition === 'both';

        if (!shouldShow) return null;

        const selectedItems = getSelectedItems();

        return (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-accent/50 px-3 py-2">
                <div className="flex items-center gap-2">
                    <span className="text-sm font-medium">
                        {selectedRows.size} item{selectedRows.size !== 1 ? 's' : ''} selected
                    </span>
                    {bulkActions.content && bulkActions.content(selectedItems)}
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={clearSelection}
                        className="h-7 px-2 text-xs"
                    >
                        Clear selection
                    </Button>
                </div>

                <div className="flex items-center gap-2">
                    {bulkActions.actions.map((action) => {
                        const shouldShow = action.shouldShow ? action.shouldShow(selectedItems) : true;
                        const isDisabled = action.isDisabled ? action.isDisabled(selectedItems) : false;

                        if (!shouldShow) return null;

                        return (
                            <Button
                                key={action.id}
                                variant={action.variant || 'default'}
                                size="sm"
                                onClick={() => {
                                    if (action.requiresConfirmation || action.isDestructive) {
                                        // Initialize form data with default values
                                        const initialFormData: Record<string, FormFieldValue> = {};
                                        action.customFormFields?.forEach(field => {
                                            initialFormData[field.name] = field.defaultValue ?? '';
                                        });
                                        setBulkActionFormData(initialFormData);

                                        // Show confirmation dialog
                                        setPendingBulkAction(action);
                                        setPendingSelectedItems(selectedItems);
                                        setBulkConfirmOpen(true);
                                    } else {
                                        // Execute action directly
                                        handleBulkAction(action, selectedItems);
                                    }
                                }}
                                disabled={isDisabled || bulkActionLoading === action.id}
                                className={cn(
                                    action.isDestructive && "hover:bg-destructive hover:text-destructive-foreground"
                                )}
                            >
                                {bulkActionLoading === action.id ? (
                                    <Loader2 className="h-4 w-4 animate-spin mr-2"/>
                                ) : (
                                    action.icon && <span className="mr-2">{action.icon}</span>
                                )}
                                {action.label}
                            </Button>
                        );
                    })}
                </div>
            </div>
        );
    }, [bulkActions, selectedRows, getSelectedItems, clearSelection, bulkActionLoading, handleBulkAction]);

    /**
     * Tracks the `search` param as of the last derivation, so the visible input
     * is only overwritten when the URL's value actually changed — never because
     * an unrelated navigation (a sort click) landed while the user was typing
     * an uncommitted search.
     */
    const lastUrlSearch = React.useRef<string | null>(null);

    // Derive search/filter/sort state from the URL — on mount and again after
    // every navigation. The table owns only its slice of the query string;
    // page-owned surfaces (a filter bar) own theirs and may rewrite it at any
    // time, so a private copy taken once at mount goes stale and resurrects
    // params the user has since cleared. Deriving from the URL after each
    // navigation is what keeps every surface on the page converged. The
    // stringify guards make the effect a no-op for navigations the table
    // itself caused.
    useEffect(() => {
        const params = new URL(window.location.href).searchParams;
        const newFilters: Record<string, FilterValue | FilterValue[]> = {};

        const searchParam = params.get('search') ?? '';
        if (searchParam) {
            newFilters.search = searchParam;
        }
        if (lastUrlSearch.current !== searchParam) {
            lastUrlSearch.current = searchParam;
            setSearchTerm(searchParam);
        }

        filters.forEach(filter => {
            // Ranges store only the bound that is present: a stored null for
            // the other bound used to render as a fabricated 0 (Number(null)).
            if (filter.type === 'date_range') {
                const fromDate = params.get(`${filter.identifier}_from`);
                const toDate = params.get(`${filter.identifier}_to`);
                if (fromDate !== null) {
                    newFilters[`${filter.identifier}_from`] = fromDate;
                }
                if (toDate !== null) {
                    newFilters[`${filter.identifier}_to`] = toDate;
                }
            } else if (filter.type === 'number_range') {
                const minValue = params.get(`${filter.identifier}_min`);
                const maxValue = params.get(`${filter.identifier}_max`);
                if (minValue !== null) {
                    newFilters[`${filter.identifier}_min`] = minValue;
                }
                if (maxValue !== null) {
                    newFilters[`${filter.identifier}_max`] = maxValue;
                }
            } else if ((filter.type === 'select' || filter.type === 'combobox') && filter.multiple) {
                // Multi-select and multi-combobox ride as one comma-joined param.
                const value = params.get(filter.identifier);
                if (value) {
                    const items = Array.from(
                        new Set(value.split(',').map((v) => v.trim()).filter(Boolean)),
                    );
                    if (items.length > 0) {
                        newFilters[filter.identifier] = items;
                    }
                }
            } else {
                const value = params.get(filter.identifier);
                if (value) {
                    newFilters[filter.identifier] = value;
                }
            }
        });

        setActiveFilters(prev =>
            JSON.stringify(prev) === JSON.stringify(newFilters) ? prev : newFilters,
        );

        const sortParam = params.get('sort');
        const nextSorting: SortingState = sortParam
            ? [{id: sortParam, desc: params.get('direction') === 'desc'}]
            : [];
        setSorting(prev =>
            JSON.stringify(prev) === JSON.stringify(nextSorting) ? prev : nextSorting,
        );
        // `filters` is rebuilt inline by most consumers; keying on the stable
        // identifier signature keeps this from re-running every render.
    }, [currentUrl, filterSignature]);

    // Delete dialog state
    const [deleteModalOpen, setDeleteModalOpen] = useState(false);
    const [itemToDelete, setItemToDelete] = useState<TData | null>(null);
    const [processing, setProcessing] = useState(false);

    const cleanupDeleteAlert = () => {
        setProcessing(false);
        setDeleteModalOpen(false);
        setItemToDelete(null);
        // Reset body pointer-events
        setTimeout(() => (document.body.style.pointerEvents = ""), 500);
    };

    const [cancelReason, setCancelReason] = useState('');

    // Handle delete action
    const handleDelete = async (id: number | string) => {
        if (!actions?.delete?.baseUrl) return;

        setProcessing(true);
        router.delete(`${actions.delete.baseUrl}/${id}`, {
            preserveScroll: true,
            onError: (errors: Record<string, string>) => {
                const errorMessage = errors?.message || errors?.error || Object.values(errors)[0] || `An error occurred while deleting ${actions?.delete?.name || 'item'}`;
                console.error(errorMessage);
                // toast.error("Error", {
                //     description: errorMessage,
                // });
            },
            onSuccess: () => {
                // toast.success(`${actions.delete?.name || 'Item'} deleted successfully`);
                cleanupDeleteAlert();
            },
            onFinish: () => {
                cleanupDeleteAlert();
            }
        });
    };

    const [cancelModalOpen, setCancelModalOpen] = useState(false);
    const [itemToCancel, setItemToCancel] = useState<TData | null>(null);
    const [cancelProcessing, setCancelProcessing] = useState(false);

    const cleanupCancelAlert = () => {
        setCancelProcessing(false);
        setCancelModalOpen(false);
        setItemToCancel(null);
        setCancelReason('');
        // Reset body pointer-events
        setTimeout(() => (document.body.style.pointerEvents = ""), 500);
    };

    const handleCancel = async (id: number | string) => {
        if (!actions?.cancel?.baseUrl) return;

        // Validate reason - minimum 3 characters as required by the backend
        if (!cancelReason || cancelReason.trim().length < 3) {
            toast.error("Error", {
                description: "Please provide a valid reason for cancellation (at least 3 characters).",
            });
            return;
        }

        setCancelProcessing(true);
        router.put(`${actions.cancel.baseUrl}/${id}/cancel`, {
            reason: cancelReason
        }, {
            preserveScroll: true,
            onError: (errors: Record<string, string>) => {
                const errorMessage = errors?.message || Object.values(errors)[0] || `An error occurred while cancelling ${actions?.cancel?.name || 'item'}`;
                toast.error("Error", {
                    description: errorMessage,
                });
            },
            onSuccess: () => {
                toast.success(`${actions.cancel?.name || 'Item'} cancelled successfully`);
                cleanupCancelAlert();
            },
            onFinish: () => {
                cleanupCancelAlert();
            }
        });
    };

    // Create selection column if selectable is enabled
    const columnsWithSelection = useMemo(() => {
        if (!selectable?.enabled) return columns;

        const selectionColumn: ColumnDef<TData, unknown> = {
            id: 'select',
            header: () => (
                <div className="flex items-center">
                    <Checkbox
                        checked={selectAllState === 'all' ? true : selectAllState === 'some' ? 'indeterminate' : false}
                        onCheckedChange={(checked) => {
                            if (checked && data) {
                                // Select all selectable rows on current page
                                const tableData = data.data as unknown as TData[];
                                const selectableRows = tableData.filter(row => {
                                    return selectable?.selectableCondition
                                        ? selectable.selectableCondition(row)
                                        : true;
                                });

                                const newSelection = new Set(selectedRows);
                                const newDataMap = new Map(selectedItemsData);

                                selectableRows.forEach(row => {
                                    const rowId = getRowId(row);
                                    newSelection.add(rowId);
                                    newDataMap.set(rowId, row);
                                });

                                setSelectedRows(newSelection);
                                setSelectedItemsData(newDataMap);
                                setSelectAllState('all');
                            } else {
                                clearSelection();
                            }
                        }}
                        aria-label="Select all rows"
                    />
                </div>
            ),
            cell: ({row}) => {
                const isSelectable = selectable?.selectableCondition
                    ? selectable.selectableCondition(row.original)
                    : true;

                if (!isSelectable) return null;

                return (
                    <div className="flex items-center" data-no-row-click="true">
                        <Checkbox
                            checked={selectedRows.has(getRowId(row.original))}
                            onCheckedChange={(checked) => {
                                const rowId = getRowId(row.original);
                                const newSelection = new Set(selectedRows);
                                const newDataMap = new Map(selectedItemsData);

                                if (checked) {
                                    // Check max selections limit
                                    if (selectable?.maxSelections && newSelection.size >= selectable.maxSelections) {
                                        toast.error("Selection Limit Reached", {
                                            description: `You can only select up to ${selectable.maxSelections} items at once.`,
                                        });
                                        return;
                                    }
                                    newSelection.add(rowId);
                                    newDataMap.set(rowId, row.original);
                                } else {
                                    newSelection.delete(rowId);
                                    newDataMap.delete(rowId);
                                }

                                setSelectedRows(newSelection);
                                setSelectedItemsData(newDataMap);
                                updateSelectAllState(newSelection);
                            }}
                            aria-label={`Select row ${getRowId(row.original)}`}
                        />
                    </div>
                );
            },
            enableSorting: false,
            size: 40,
        };

        return [selectionColumn, ...columns];
    }, [columns, selectable, selectedRows, selectedItemsData, selectAllState, getRowId, clearSelection, updateSelectAllState, data]);

    // Create actions column if actions are provided
    const columnsWithActions = useMemo(() => {
        const inlineActions = actions?.additionalActions?.filter(action => action.placement === 'inline');

        // Check if there are any actions defined at all
        const hasAnyActionsDefined =
            actions?.delete ||
            actions?.preview ||
            actions?.edit ||
            actions?.cancel ||
            (inlineActions && inlineActions.length > 0);

        if (!hasAnyActionsDefined) return columnsWithSelection;

        // Skip action column check if data is not yet loaded
        if (!data) return columnsWithSelection;

        // Check if any row would show at least one action
        const anyRowHasVisibleActions = (data.data as unknown as TData[]).some(row => {
            // Check standard actions
            const hasPreview = typeof actions?.preview?.enabled === 'function'
                ? actions.preview.enabled(row)
                : actions?.preview?.enabled;
            const hasEdit = typeof actions?.edit?.enabled === 'function'
                ? actions.edit.enabled(row)
                : actions?.edit?.enabled;
            const hasDelete = typeof actions?.delete?.enabled === 'function'
                ? actions.delete.enabled(row)
                : actions?.delete?.enabled;
            const hasCancel = typeof actions?.cancel?.enabled === 'function'
                ? actions.cancel.enabled(row)
                : actions?.cancel?.enabled;

            // Check additional inline actions
            const hasAdditionalActions = inlineActions?.some(action => {
                if (action.shouldShow) {
                    return action.shouldShow(row);
                }
                return true;
            });

            return (
                (hasPreview && (!actions?.preview?.shouldShow || actions?.preview?.shouldShow(row))) ||
                (hasEdit && (!actions?.edit?.shouldShow || actions?.edit?.shouldShow(row))) ||
                (hasDelete && (!actions?.delete?.shouldShow || actions?.delete?.shouldShow(row))) ||
                (hasCancel && (!actions?.cancel?.shouldShow || actions?.cancel?.shouldShow(row))) ||
                hasAdditionalActions
            );
        });

        // If no rows would show any actions, don't include the actions column
        if (!anyRowHasVisibleActions) return columnsWithSelection;

        const actionsColumn: ColumnDef<TData, unknown> = {
            id: 'actions',
            header: 'Actions',
            cell: ({row}) => {
                // Check if this specific row should show any actions
                const rowHasVisibleActions = (
                    (typeof actions?.preview?.enabled === 'function'
                        ? actions.preview.enabled(row.original)
                        : actions?.preview?.enabled) &&
                    (!actions?.preview?.shouldShow || actions?.preview?.shouldShow(row.original))
                ) || (
                    (typeof actions?.edit?.enabled === 'function'
                        ? actions.edit.enabled(row.original)
                        : actions?.edit?.enabled) &&
                    (!actions?.edit?.shouldShow || actions?.edit?.shouldShow(row.original))
                ) || (
                    (typeof actions?.delete?.enabled === 'function'
                        ? actions.delete.enabled(row.original)
                        : actions?.delete?.enabled) &&
                    (!actions?.delete?.shouldShow || actions?.delete?.shouldShow(row.original))
                ) || (
                    (typeof actions?.cancel?.enabled === 'function'
                        ? actions.cancel.enabled(row.original)
                        : actions?.cancel?.enabled) &&
                    (!actions?.cancel?.shouldShow || actions?.cancel?.shouldShow(row.original))
                ) || (
                    inlineActions?.some(action => {
                        if (action.shouldShow) {
                            return action.shouldShow(row.original);
                        }
                        return true;
                    })
                );

                if (!rowHasVisibleActions) return null;

                return (
                    <div data-no-row-click="true">
                        <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                                <Button
                                    variant="ghost"
                                    className="h-8 w-8 p-0 hover:bg-accent/50"
                                    onClick={(e) => e.stopPropagation()}
                                >
                                    <span className="sr-only">Open menu</span>
                                    <MoreHorizontal className="h-4 w-4"/>
                                </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" onCloseAutoFocus={(e) => e.preventDefault()}>
                                {actions?.additionalActions
                                    ?.filter(action => action.placement !== 'top' && action.order === 'beginning')
                                    .map((action, index) => handleAdditionalLineAction(action, index, row))}

                                {(typeof actions?.preview?.enabled === 'function'
                                        ? actions.preview.enabled(row.original)
                                        : actions?.preview?.enabled) &&
                                    (!actions?.preview?.shouldShow || actions?.preview?.shouldShow(row.original)) && (
                                        <DropdownMenuItem
                                            onClick={(e) => {
                                                if (actions?.preview?.onClick) {
                                                    e.stopPropagation();
                                                    actions?.preview.onClick(row.original);
                                                } else if (actions?.preview?.baseUrl) {
                                                    router.visit(`${actions?.preview.baseUrl}/${row.original.id}`);
                                                }
                                            }}
                                            className="hover:bg-accent hover:text-accent-foreground"
                                        >
                                            <Eye className="mr-2 h-4 w-4"/>
                                            {actions?.preview?.label ?? "Preview"}
                                        </DropdownMenuItem>
                                    )}

                                {(typeof actions?.edit?.enabled === 'function'
                                        ? actions.edit.enabled(row.original)
                                        : actions?.edit?.enabled) &&
                                    (!actions?.edit?.shouldShow || actions?.edit?.shouldShow(row.original)) && (
                                        <DropdownMenuItem
                                            onClick={(e) => {
                                                e.stopPropagation();
                                                if (actions?.edit?.onClick) {
                                                    actions.edit.onClick(row.original);
                                                } else if (actions?.edit?.baseUrl) {
                                                    router.visit(`${actions.edit.baseUrl}/${row.original.id}/edit`);
                                                }
                                            }}
                                            className="hover:bg-accent hover:text-accent-foreground"
                                        >
                                            <Pencil className="mr-2 h-4 w-4"/>
                                            {actions?.edit?.label ?? "Edit"}
                                        </DropdownMenuItem>
                                    )}

                                {(typeof actions?.cancel?.enabled === 'function'
                                        ? actions.cancel.enabled(row.original)
                                        : actions?.cancel?.enabled) &&
                                    (!actions?.cancel?.shouldShow || actions?.cancel?.shouldShow(row.original)) && (
                                        <DropdownMenuItem
                                            className="text-orange-500 hover:bg-orange-500/10 hover:text-orange-500 focus:bg-orange-500/10 focus:text-orange-500"
                                            onClick={(e) => {
                                                e.stopPropagation();
                                                if (actions?.cancel?.onClick) {
                                                    actions.cancel.onClick(row.original.id);
                                                } else {
                                                    setItemToCancel(row.original);
                                                    setCancelModalOpen(true);
                                                }
                                            }}
                                        >
                                            <Ban className="mr-2 h-4 w-4"/>
                                            {actions?.cancel?.label ?? "Cancel"}
                                        </DropdownMenuItem>
                                    )}

                                {(typeof actions?.delete?.enabled === 'function'
                                        ? actions.delete.enabled(row.original)
                                        : actions?.delete?.enabled) &&
                                    (!actions?.delete?.shouldShow || actions?.delete?.shouldShow(row.original)) && (
                                        actions?.delete?.disabledReason?.(row.original) ? (
                                            <DropdownMenuItem
                                                disabled
                                                className="max-w-72 flex-col items-start gap-0.5 whitespace-normal"
                                            >
                                                <span className="flex items-center">
                                                    <Trash className="mr-2 h-4 w-4"/>
                                                    {actions?.delete?.label ?? "Delete"}
                                                </span>
                                                <span className="pl-6 text-xs text-muted-foreground">
                                                    {actions.delete.disabledReason(row.original)}
                                                </span>
                                            </DropdownMenuItem>
                                        ) : (
                                        <DropdownMenuItem
                                            className="text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-500/20 hover:text-red-700 dark:hover:text-red-300 focus:bg-red-50 dark:focus:bg-red-500/20 focus:text-red-700 dark:focus:text-red-300"
                                            onClick={(e) => {
                                                e.stopPropagation();
                                                if (actions?.delete?.onClick) {
                                                    actions.delete.onClick(row.original.id, row.original);
                                                } else {
                                                    setItemToDelete(row.original);
                                                    setDeleteModalOpen(true);
                                                }
                                            }}
                                        >
                                            <Trash className="mr-2 h-4 w-4"/>
                                            {actions?.delete?.label ?? "Delete"}
                                        </DropdownMenuItem>
                                        )
                                    )}

                                {actions?.additionalActions
                                    ?.filter(action => action.placement !== 'top' && action.order === 'end')
                                    .map((action, index) => handleAdditionalLineAction(action, index, row))}
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>
                );
            },
        };

        return [...columnsWithSelection, actionsColumn];
    }, [columnsWithSelection, actions, data, handleAdditionalLineAction]);

    const columnsWithExpandable = useMemo(() => {
        if (!expandable?.enabled) return columnsWithActions;

        const expanderColumn: ColumnDef<TData, unknown> = {
            id: 'expander',
            header: () => null,
            cell: ({row}) => {
                // Only show expander if the row has expandable content
                const hasExpandableContent = expandable.hasExpandedContent ?
                    expandable.hasExpandedContent(row.original) : true;

                if (!hasExpandableContent) return null;

                return (
                    <div data-no-row-click="true">
                        <Button
                            variant="ghost"
                            size="sm"
                            onClick={(e) => {
                                e.stopPropagation();
                                row.toggleExpanded();
                            }}
                            className="p-0 h-8 w-8 hover:bg-accent/50"
                        >
                            {row.getIsExpanded() ? (
                                <ChevronDown className="h-4 w-4"/>
                            ) : (
                                <ChevronRight className="h-4 w-4"/>
                            )}
                        </Button>
                    </div>
                );
            },
        };

        return [expanderColumn, ...columnsWithActions];
    }, [columnsWithActions, expandable]);

    const pageParamName = useMemo(() => (data as PaginatedResponse<TData> & { page_name?: string })?.page_name || 'page', [data]);

    /**
     * The slice of the query string this table owns: its search, sort and
     * every param derivable from its filter configs. updateURL clears and
     * rewrites exactly these — anything else in the URL belongs to another
     * surface on the page (its filter bar, a view toggle) and passes through
     * untouched. The counterpart contract for page-owned surfaces is
     * `foreignQueryParams` in lib/preserve-query.ts.
     */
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

    const updateURL = useCallback((params: Record<string, FilterValue | FilterValue[]>) => {
        const url = new URL(window.location.href);
        // Check if this operation is solely a page change
        const isPageChangeOnly = Object.keys(params).length === 1 && pageParamName in params;

        if (!isPageChangeOnly) {
            // Filters, sort or search are changing:
            // 1. Clear the table-owned params so removed filters don't linger.
            //    Foreign params survive — they are another surface's state.
            Array.from(url.searchParams.keys()).forEach(key => {
                if (key !== pageParamName && ownedParamNames.has(key)) {
                    url.searchParams.delete(key);
                }
            });
            // 2. Reset to page 1, as filter/sort/search changes should typically start from the first page.
            url.searchParams.set(pageParamName, "1");
        }

        // 3. Apply all parameters passed in the `params` object.
        //    This will set new filter/sort/search values, or update the page number.
        Object.entries(params).forEach(([key, value]) => {
            if (value !== undefined && value !== null && value !== '') {
                // Convert value to string for URL params
                const stringValue = Array.isArray(value)
                    ? value.map(v => v instanceof Date ? v.toISOString() : String(v)).join(',')
                    : value instanceof Date ? value.toISOString() : String(value);
                url.searchParams.set(key, stringValue);
            } else {
                // If a param value is explicitly null/undefined/empty string, remove it from the URL.
                // This handles clearing specific filters if `params` contains e.g. { filter_name: "" }
                url.searchParams.delete(key);
            }
        });

        if (persistFilters && !isPageChangeOnly) {
            const ownedParams = extractOwnedParams(url.searchParams, ownedParamNames, enableSearch);
            writePersistedFilters(filterStorageKey, ownedParams);
        }

        if (onlyProps) {
            router.get(url.pathname + url.search.toString(), {}, {
                preserveState: true,
                preserveScroll: true,
                only: onlyProps,
            });
        } else {
            router.get(url.pathname + url.search.toString(), {}, {
                preserveState: true,
                preserveScroll: true,
            });
        }
    }, [pageParamName, onlyProps, ownedParamNames, persistFilters, enableSearch, filterStorageKey]);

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

    const handleSortChange = (updater: SortingState | ((prev: SortingState) => SortingState)) => {
        const newSorting = typeof updater === 'function' ? updater(sorting) : updater;
        setSorting(newSorting);

        const newParams: Record<string, FilterValue | FilterValue[]> = {...activeFilters};

        if (searchTerm) {
            newParams.search = searchTerm;
        }

        const sort = newSorting[0];
        if (sort) {
            newParams.sort = sort.id;
            newParams.direction = sort.desc ? 'desc' : 'asc';
        } else {
            // If sorting is cleared, remove sort params
            delete newParams.sort;
            delete newParams.direction;
        }
        updateURL(newParams);
    };

    /**
     * Column visibility persists per tenant + page path so a hidden column
     * stays hidden across refreshes and navigations. The path (not the full
     * URL) is the key: filters and pagination ride the query string and must
     * not fork the stored state. Column ids that no longer exist are ignored
     * by TanStack, so stale entries are harmless.
     */
    const sharedTenantId = (pageProps as { auth?: { user?: { current_company_id?: string } | null } })
        .auth?.user?.current_company_id ?? "central";

    const columnVisibilityStorageKey = useMemo(() => {
        const path = currentUrl.split("?")[0];

        return `datatable:columns:v1:${sharedTenantId}:${path}`;
    }, [sharedTenantId, currentUrl]);

    const [columnVisibility, setColumnVisibility] = React.useState<VisibilityState>(() => {
        try {
            const stored = localStorage.getItem(columnVisibilityStorageKey);

            return stored ? (JSON.parse(stored) as VisibilityState) : {};
        } catch {
            return {};
        }
    });

    const hiddenOnPhoneIds = useMemo(() => columns
        .filter((column) => (column.meta as { hideOnMobile?: boolean } | undefined)?.hideOnMobile)
        .map((column) => column.id ?? (column as { accessorKey?: string }).accessorKey)
        .filter((id): id is string => !!id), [columns]);

    const handleColumnVisibilityChange = useCallback((updater: Updater<VisibilityState>) => {
        setColumnVisibility((prev) => {
            const next = typeof updater === "function" ? updater(prev) : updater;

            try {
                if (
                    Object.values(next).every((visible) => visible)
                    && !hiddenOnPhoneIds.some((id) => id in next)
                ) {
                    // Everything visible again == the default; drop the key
                    // instead of storing a no-op entry. A column turned on that
                    // a phone hides by default is a choice, so it is kept.
                    localStorage.removeItem(columnVisibilityStorageKey);
                } else {
                    localStorage.setItem(columnVisibilityStorageKey, JSON.stringify(next));
                }
            } catch {
                // localStorage unavailable (private mode, quota) — visibility
                // still works, it just won't survive a refresh.
            }

            return next;
        });
    }, [columnVisibilityStorageKey, hiddenOnPhoneIds]);

    /**
     * On a phone, the columns marked `hideOnMobile` start hidden. They are
     * defaults under the stored choice, never written to it, so turning one
     * on in the Columns menu sticks and the desktop view stays as it was.
     */
    const shownColumnVisibility = useMemo<VisibilityState>(() => {
        if (!isMobile) {
            return columnVisibility;
        }

        return {
            ...Object.fromEntries(hiddenOnPhoneIds.map((id) => [id, false])),
            ...columnVisibility,
        };
    }, [isMobile, hiddenOnPhoneIds, columnVisibility]);

    /**
     * A clickable row shows an arrow on hover in its first column after the
     * expander and selection columns. From md up that column is padded for the
     * arrow, header included so the two line up; a phone has no hover, so it
     * gets neither the arrow nor the gap.
     */
    const rowArrowColumnIndex = (expandable?.enabled ? 1 : 0) + (selectable?.enabled ? 1 : 0);

    const viewContextValue = useMemo(
        () => ({
            columnVisibility,
            // Routed through the same handler the menu uses, so an applied view
            // persists to localStorage rather than being lost on refresh.
            applyColumnVisibility: (next: VisibilityState) =>
                handleColumnVisibilityChange(next),
        }),
        [columnVisibility, handleColumnVisibilityChange],
    );

    /**
     * Menu label for a column: the configured label when the column factory
     * stashed one in meta (a `cf_contract_value` id prettifies to "Cf contract
     * value" otherwise), falling back to a prettified id.
     */
    const columnLabel = (column: { id: string; columnDef: { meta?: unknown } }) => {
        const meta = column.columnDef.meta as { label?: string } | undefined;

        return (
            meta?.label ??
            column.id.replace(/[_-]+/g, " ").replace(/^./, (c) => c.toUpperCase())
        );
    };

    const table = useReactTable({
        data: (data?.data ?? []) as unknown as TData[],
        columns: expandable?.enabled ? columnsWithExpandable : columnsWithActions,
        getCoreRowModel: getCoreRowModel(),
        getSortedRowModel: getSortedRowModel(),
        onSortingChange: handleSortChange,
        state: {
            sorting,
            expanded,
            columnVisibility: shownColumnVisibility,
        },
        onColumnVisibilityChange: handleColumnVisibilityChange,
        onExpandedChange: setExpanded,
        getExpandedRowModel: getExpandedRowModel(),
        manualSorting: true,
        enableMultiSort: false,
        initialState: {pagination: {pageSize: 10}},
    });

    /**
     * Real rendered column count, including the selection, expander and action
     * columns. Skeletons and the empty state span the table with it, so neither
     * shrinks when a control column is switched on.
     */
    const visibleColumnCount = table.getVisibleLeafColumns().length;

    /**
     * Columns offered in the visibility menu. Control columns (selection,
     * expander, row actions) and unlabelled spacers stay pinned.
     */
    const hideableColumns = table
        .getAllColumns()
        .filter(
            (column) =>
                column.getCanHide() &&
                !["select", "expander", "actions"].includes(column.id) &&
                Boolean(column.id),
        );

    const handleSearch = (value: string) => {
        setSearchTerm(value);
        const newParams: Record<string, FilterValue | FilterValue[]> = {...activeFilters};
        if (value) {
            newParams.search = value;
        } else {
            delete newParams.search;
        }
        // Keep the committed-filter state in step immediately — a sort or
        // filter change issued before the navigation lands spreads
        // `activeFilters`, and a stale `search` key would resurrect a search
        // the user just cleared.
        setActiveFilters(newParams);
        const sort = sorting[0];
        if (sort) {
            newParams.sort = sort.id;
            newParams.direction = sort.desc ? 'desc' : 'asc';
        }
        updateURL(newParams);
    };

    const handleFilterChange = (identifier: string, value: FilterValue | FilterValue[] | null) => {
        const newFilters = {...activeFilters};

        const filterConfig = filters.find(f => f.identifier === identifier);

        // Remove old filter values first
        delete newFilters[identifier];
        if (filterConfig?.type === 'date_range') {
            delete newFilters[`${identifier}_from`];
            delete newFilters[`${identifier}_to`];
        }
        if (filterConfig?.type === 'number_range') {
            delete newFilters[`${identifier}_min`];
            delete newFilters[`${identifier}_max`];
        }

        if (value !== null && value !== undefined && (Array.isArray(value) ? value.length > 0 : value !== '')) {
            if (filterConfig?.type === 'date_range' && Array.isArray(value)) {
                // Handle date range filter
                const [from, to] = value as [string?, string?];
                if (from) newFilters[`${identifier}_from`] = from;
                if (to) newFilters[`${identifier}_to`] = to;
            } else if (filterConfig?.type === 'number_range' && Array.isArray(value)) {
                // Handle number range filter
                const [min, max] = value as [number?, number?];
                if (min !== undefined) newFilters[`${identifier}_min`] = min;
                if (max !== undefined) newFilters[`${identifier}_max`] = max;
            } else {
                newFilters[identifier] = value;
            }
        }

        setActiveFilters(newFilters);
        const paramsToUpdate: Record<string, FilterValue | FilterValue[]> = {...newFilters};
        if (searchTerm) {
            paramsToUpdate.search = searchTerm;
        }
        const sort = sorting[0];
        if (sort) {
            paramsToUpdate.sort = sort.id;
            paramsToUpdate.direction = sort.desc ? 'desc' : 'asc';
        }
        updateURL(paramsToUpdate);
    }

    const [resetSignal, setResetSignal] = useState(0);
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

    /**
     * Open a row the way `rowClick` says, from a table row or a phone's card,
     * unless the click landed on an excluded column or a control of its own.
     *
     * @param row The row clicked.
     * @param e   The click.
     */
    const activateRow = (row: Row<TData>, e: React.MouseEvent) => {
        if (!rowClick?.enabled) return;

        if (rowClick.excludeClickOnColumns) {
            const targetColumn = (e.target as HTMLElement).closest('[data-column-id]');
            if (targetColumn && rowClick.excludeClickOnColumns.includes(targetColumn.getAttribute('data-column-id') || '')) {
                return;
            }
        }

        if (rowClick.stopPropagation) {
            if ((e.target as HTMLElement).closest('button') ||
                (e.target as HTMLElement).closest('[data-no-row-click]')) {
                return;
            }
        }

        if (rowClick.action === 'route' && rowClick.route) {
            const id = rowClick.routeParam
                ? (row.original as Record<string, unknown>)[rowClick.routeParam]
                : row.original.id;
            const url = `${rowClick.route}/${id}`;
            if (rowClick.newTab || e.ctrlKey || e.metaKey || e.button === 1) {
                window.open(url, '_blank');
            } else {
                router.visit(url);
            }
        } else if (rowClick.action === 'function' && rowClick.onClick) {
            rowClick.onClick(row.original);
        }
    };

    /** Filters with a value set, counted on the phone's Filters button. */
    const activeFilterCount = filters.filter((filter) =>
        Object.keys(activeFilters).some(
            (key) => key === filter.identifier || key.startsWith(`${filter.identifier}_`),
        ),
    ).length;

    /** Columns a phone can sort by from the filter sheet: cards have no header to click. */
    const sortableColumns = table
        .getAllLeafColumns()
        .filter((column) => column.getCanSort() && !["select", "expander", "actions"].includes(column.id));

    /**
     * What a list with no rows says, and how to get some.
     *
     * @param className Its box: in the table, pinned to the visible width.
     */
    const renderEmptyState = (className: string) => {
        const EmptyIcon = emptyState?.icon;
        const isFiltered = Boolean(searchTerm) || Object.keys(activeFilters).length > 0;

        return (
            <div className={cn("flex flex-col items-center justify-center gap-2 text-center", className)}>
                {EmptyIcon && (
                    <EmptyIcon className="h-8 w-8 text-muted-foreground" aria-hidden="true"/>
                )}
                <p className="font-medium text-foreground">
                    {isFiltered ? "No matches" : emptyState?.title ?? "Nothing here yet"}
                </p>
                <p className="max-w-sm text-sm text-muted-foreground">
                    {isFiltered ? "Try a different search or clear the filters." : emptyState?.description}
                </p>
                {isFiltered ? (
                    <Button variant="outline" size="sm" className="mt-2" onClick={handleResetAll}>
                        Clear filters
                    </Button>
                ) : (
                    emptyState?.action && <div className="mt-2">{emptyState.action}</div>
                )}
            </div>
        );
    };

    /** How many fields a phone's card lists under the row's title. */
    const MOBILE_CARD_FIELDS = 4;

    /**
     * The rows as cards, for a phone: the first column as the title, the next
     * few non-empty ones as label and value, the checkbox, expander and row
     * menu kept, each with a hit area a thumb can find.
     */
    const renderMobileCards = () => {
        if (isLoading) {
            return (
                <ul className="divide-y divide-border rounded-md border border-border">
                    {Array.from({length: loadingRowCount}).map((_, index) => (
                        <li key={`skeleton-${index}`} className="space-y-2 p-4">
                            <Skeleton className="h-4 w-1/2"/>
                            <Skeleton className="h-3 w-3/4"/>
                        </li>
                    ))}
                </ul>
            );
        }

        const rows = table.getRowModel().rows;

        if (rows.length === 0) {
            return (
                <div className="rounded-md border border-border px-4 py-10">
                    {renderEmptyState("")}
                </div>
            );
        }

        return (
            <ul className="divide-y divide-border rounded-md border border-border">
                {rows.map((row) => {
                    const cells = row.getVisibleCells();
                    const selectCell = cells.find((cell) => cell.column.id === 'select');
                    const expanderCell = cells.find((cell) => cell.column.id === 'expander');
                    const actionsCell = cells.find((cell) => cell.column.id === 'actions');
                    const [titleCell, ...fieldCells] = cells.filter(
                        (cell) => !["select", "expander", "actions"].includes(cell.column.id),
                    );
                    const shownFields = fieldCells
                        .filter((cell) => {
                            if (!cell.column.accessorFn) return true;
                            const value = cell.getValue();
                            return !(value === null || value === undefined || value === '' ||
                                (Array.isArray(value) && value.length === 0));
                        })
                        .slice(0, MOBILE_CARD_FIELDS);

                    return (
                        <li
                            key={row.id}
                            data-state={row.getIsSelected() && "selected"}
                            className={cn(
                                "data-[state=selected]:bg-muted",
                                rowClick?.enabled && "cursor-pointer active:bg-accent/40",
                                expandable?.enabled && row.getIsExpanded() && "bg-accent/20",
                            )}
                            {...(rowClick?.enabled ? {role: "button", tabIndex: 0, "aria-label": "Preview"} : {})}
                            onClick={(e) => activateRow(row, e)}
                        >
                            <div className="flex items-start gap-1 py-3 pr-2 pl-1">
                                {selectCell ? (
                                    // A label round the checkbox, so the whole 44px
                                    // square ticks it, not the 16px box alone.
                                    <label
                                        data-column-id="select"
                                        data-no-row-click="true"
                                        onClick={(e) => e.stopPropagation()}
                                        className="flex size-11 shrink-0 -my-2.5 items-center justify-center"
                                    >
                                        {flexRender(selectCell.column.columnDef.cell, selectCell.getContext())}
                                    </label>
                                ) : (
                                    <span className="w-3 shrink-0"/>
                                )}
                                <div className="min-w-0 flex-1">
                                    {titleCell && (
                                        <div data-column-id={titleCell.column.id} className="min-w-0 font-medium break-words">
                                            {flexRender(titleCell.column.columnDef.cell, titleCell.getContext())}
                                        </div>
                                    )}
                                    {shownFields.length > 0 && (
                                        <dl className="mt-1.5 grid grid-cols-[minmax(0,auto)_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
                                            {shownFields.map((cell) => (
                                                <React.Fragment key={cell.id}>
                                                    <dt className="truncate text-muted-foreground">{columnLabel(cell.column)}</dt>
                                                    <dd data-column-id={cell.column.id} className="min-w-0 truncate">
                                                        {flexRender(cell.column.columnDef.cell, cell.getContext())}
                                                    </dd>
                                                </React.Fragment>
                                            ))}
                                        </dl>
                                    )}
                                </div>
                                {actionsCell && (
                                    <div data-column-id="actions" data-no-row-click="true" className="shrink-0 -my-1" onClick={(e) => e.stopPropagation()}>
                                        {flexRender(actionsCell.column.columnDef.cell, actionsCell.getContext())}
                                    </div>
                                )}
                                {expanderCell && (
                                    <div data-column-id="expander" className="shrink-0 -my-1">
                                        {flexRender(expanderCell.column.columnDef.cell, expanderCell.getContext())}
                                    </div>
                                )}
                            </div>
                            {expandable?.enabled && row.getIsExpanded() && (
                                <div className="border-t border-border bg-accent/10" data-no-row-click="true" onClick={(e) => e.stopPropagation()}>
                                    {expandable.renderExpanded(row.original)}
                                </div>
                            )}
                        </li>
                    );
                })}
            </ul>
        );
    };

    // Keyboard navigation for pagination. A page can hold several tables, and
    // each one listens on the window, so only the table the person last
    // pointed at, focused or clicked answers the arrow keys. With no table
    // touched yet, the first one mounted answers.
    const keyboardOwnerId = React.useRef<symbol>(Symbol('data-table'));
    const rootRef = React.useRef<HTMLDivElement | null>(null);

    useEffect(() => {
        const id = keyboardOwnerId.current;
        keyboardTables.push(id);

        const claim = (event: Event) => {
            if (rootRef.current?.contains(event.target as Node)) {
                activeKeyboardTable = id;
            }
        };

        document.addEventListener('pointerover', claim);
        document.addEventListener('pointerdown', claim);
        document.addEventListener('focusin', claim);

        return () => {
            document.removeEventListener('pointerover', claim);
            document.removeEventListener('pointerdown', claim);
            document.removeEventListener('focusin', claim);
            keyboardTables.splice(keyboardTables.indexOf(id), 1);
            if (activeKeyboardTable === id) {
                activeKeyboardTable = null;
            }
        };
    }, []);

    useEffect(() => {
        if (!data) return;

        const handleKeyDown = (event: KeyboardEvent) => {
            const activeElement = document.activeElement;
            const targetTagName = activeElement?.tagName;

            // Ignore keydown if an input, textarea, or select element is focused
            if (targetTagName === 'INPUT' || targetTagName === 'TEXTAREA' || targetTagName === 'SELECT') {
                return;
            }

            const owner = activeKeyboardTable ?? keyboardTables[0];
            if (owner !== keyboardOwnerId.current) {
                return;
            }

            if (event.key === 'ArrowLeft') {
                if (data.current_page > 1) {
                    const newPage = data.current_page - 1;
                    updateURL({[pageParamName]: newPage.toString()});
                }
            } else if (event.key === 'ArrowRight') {
                if (data.current_page < data.last_page) {
                    const newPage = data.current_page + 1;
                    updateURL({[pageParamName]: newPage.toString()});
                }
            }
        };

        window.addEventListener('keydown', handleKeyDown);
        return () => {
            window.removeEventListener('keydown', handleKeyDown);
        };
    }, [data, pageParamName, updateURL]);


    const renderFilter = (filter: FilterProps) => {
        let filterElement: React.ReactNode = null;

        switch (filter.type) {
            case 'date_range': {
                const fromDate = activeFilters[`${filter.identifier}_from`];
                const toDate = activeFilters[`${filter.identifier}_to`];
                const dateRangeValue: [string | undefined, string | undefined] | undefined =
                    (fromDate || toDate)
                        ? [typeof fromDate === 'string' ? fromDate : undefined, typeof toDate === 'string' ? toDate : undefined]
                        : undefined;

                filterElement = (
                    <DateRangeFilter
                        key={filter.identifier}
                        {...filter}
                        initialValue={dateRangeValue}
                        onFilterChange={handleFilterChange}
                        resetSignal={resetSignal}
                    />
                );
                break;
            }
            case 'number_range': {
                const minValue = activeFilters[`${filter.identifier}_min`];
                const maxValue = activeFilters[`${filter.identifier}_max`];
                // `!= null` on each bound: Number(null) is 0, and a stored
                // null used to display a min of 0 the user never set.
                const numberRangeValue: [number | undefined, number | undefined] | undefined =
                    (minValue != null || maxValue != null)
                        ? [
                            minValue != null ? Number(minValue) : undefined,
                            maxValue != null ? Number(maxValue) : undefined,
                        ]
                        : undefined;

                filterElement = (
                    <NumberRangeFilter
                        key={filter.identifier}
                        {...filter}
                        initialValue={numberRangeValue}
                        onFilterChange={handleFilterChange}
                        resetSignal={resetSignal}
                    />
                );
                break;
            }
            case 'select': {
                const selectValue = activeFilters[filter.identifier];
                let selectInitialValue: string | string[] | undefined = undefined;
                if (selectValue !== undefined && selectValue !== null) {
                    if (Array.isArray(selectValue)) {
                        selectInitialValue = selectValue.map(v => String(v));
                    } else {
                        selectInitialValue = String(selectValue);
                    }
                }

                filterElement = (
                    <SelectFilter
                        key={filter.identifier}
                        {...filter}
                        initialValue={selectInitialValue}
                        onFilterChange={handleFilterChange}
                        resetSignal={resetSignal}
                    />
                );
                break;
            }
            case 'combobox': {
                const comboboxValue = activeFilters[filter.identifier];
                let comboboxInitialValue: string | string[] | undefined = undefined;
                if (comboboxValue !== undefined && comboboxValue !== null) {
                    if (Array.isArray(comboboxValue)) {
                        comboboxInitialValue = comboboxValue.map(v => String(v));
                    } else {
                        comboboxInitialValue = String(comboboxValue);
                    }
                }

                filterElement = (
                    <ComboboxFilter
                        key={filter.identifier}
                        {...filter}
                        initialValue={comboboxInitialValue}
                        onFilterChange={handleFilterChange}
                        resetSignal={resetSignal}
                    />
                );
                break;
            }
            case 'toggle': {
                const toggleFilter = filter as ToggleFilterProps;
                const toggleValue = activeFilters[filter.identifier];
                filterElement = (
                    <div key={toggleFilter.identifier} className="flex items-center space-x-2">
                        <Switch
                            id={toggleFilter.identifier}
                            checked={toggleValue === 'true' || toggleValue === true}
                            onCheckedChange={(checked) => handleFilterChange(toggleFilter.identifier, checked)}
                        />
                        <Label htmlFor={toggleFilter.identifier}>{toggleFilter.label}</Label>
                    </div>
                );
                break;
            }
            default:
                return null;
        }

        // If breakBefore is true, wrap with a line break element
        if (filter.breakBefore) {
            return (
                <React.Fragment key={`${filter.identifier}-wrapper`}>
                    <div className="w-full h-0" aria-hidden="true" />
                    {filterElement}
                </React.Fragment>
            );
        }

        return filterElement;
    };

    return (
        <div ref={rootRef} className="w-full space-y-4">
            <div className="flex flex-col sm:flex-row sm:justify-between sm:items-start gap-3">
                {/* Omitted when the host page already has its own heading —
                    Activities and Support embed the table under one. */}
                {pageTitle && (
                    <div>
                        <h2 className="text-xl sm:text-2xl font-bold">{pageTitle}</h2>
                        {pageSubtitle && (
                            <p className="hidden text-sm text-muted-foreground mt-1 sm:block">{pageSubtitle}</p>
                        )}
                    </div>
                )}
                {/* Header Actions */}
                {(() => {
                    if (actions) {
                        const topActions = actions.additionalActions?.filter(action => action.placement === 'top') || [];
                        const hasCreateAction = actions.create;

                        /**
                         * One toolbar action. Only a boolean `disabled` and a string
                         * `disabledTooltip` apply here: there is no row to pass a function.
                         * A disabled button says why on hover, through a wrapper, because a
                         * disabled button fires no pointer events of its own.
                         */
                        const renderTopAction = (action: ActionConfig<TData>, key: string) => {
                            const isDisabled = typeof action.disabled === 'boolean'
                                ? action.disabled
                                : false;
                            const tooltipText = isDisabled && typeof action.disabledTooltip === 'string'
                                ? action.disabledTooltip
                                : undefined;

                            const button = (
                                <Button
                                    key={key}
                                    variant={action.variant ?? "default"}
                                    disabled={isDisabled}
                                    onClick={() => {
                                        if (isDisabled) return;
                                        if (action.type === 'route') {
                                            router.visit(action.action as string);
                                        } else {
                                            (action.action as () => void)();
                                        }
                                    }}
                                >
                                    {action.icon && <span className="mr-2">{action.icon}</span>}
                                    {action.label}
                                </Button>
                            );

                            if (!tooltipText) {
                                return button;
                            }

                            return (
                                <TooltipProvider key={key}>
                                    <Tooltip>
                                        <TooltipTrigger asChild>
                                            <span tabIndex={0}>{button}</span>
                                        </TooltipTrigger>
                                        <TooltipContent>{tooltipText}</TooltipContent>
                                    </Tooltip>
                                </TooltipProvider>
                            );
                        };

                        if (hasCreateAction || topActions.length > 0) {
                            return (
                                <div className="flex gap-2">
                                    {/* Beginning order top actions */}
                                    {topActions
                                        .filter(action => action.order === 'beginning')
                                        .map((action, index) => renderTopAction(action, `top-action-beginning-${index}`))}

                                    {/* Create button */}
                                    {hasCreateAction && (
                                        <Button
                                            variant="default"
                                            disabled={actions?.create?.disabled}
                                            onClick={() => {
                                                if (actions?.create?.type === 'route') {
                                                    router.visit(actions?.create?.action as string);
                                                } else {
                                                    (actions?.create?.action as () => void)();
                                                }
                                            }}
                                        >
                                            {actions?.create?.icon || <Plus className="h-4 w-4 mr-2"/>}
                                            {actions?.create?.label}
                                        </Button>
                                    )}

                                    {/* End order top actions */}
                                    {topActions
                                        .filter(action => action.order === 'end' || !action.order)
                                        .map((action, index) => renderTopAction(action, `top-action-end-${index}`))}
                                </div>
                            );
                        }

                        return null;
                    }

                    return null;
                })()}
            </div>

            {/* Table */}
            <div className="container mx-auto">
                <div className="space-y-4">
                    {/* Search and Filters Bar */}
                    <div className="flex flex-wrap items-center gap-2 sm:gap-3 border-b border-border pb-4">
                        {/* Search */}
                        {enableSearch && (
                            <div className="relative w-full sm:w-auto sm:min-w-[250px] sm:flex-grow sm:max-w-[400px]">
                                <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground"/>
                                <Input
                                    placeholder={searchPlaceholder}
                                    value={searchTerm}
                                    onChange={(e) => setSearchTerm(e.target.value)}
                                    onBlur={(e) => handleSearch(e.target.value)}
                                    onKeyDown={(e) => {
                                        if (e.key === 'Enter') {
                                            handleSearch((e.target as HTMLInputElement).value);
                                        }
                                    }}
                                    className="pl-8 bg-background"
                                />
                            </div>
                        )}
                        {/* Filters. `contents` keeps flex layout identical — the
                            wrapper exists so tests can tell the filter row apart
                            from sort headers carrying the same labels. */}
                        {isMobile ? (
                            (filters.length > 0 || sortableColumns.length > 0) && (
                                <>
                                    <Button
                                        variant="outline"
                                        className="h-10"
                                        onClick={() => setIsFilterSheetOpen(true)}
                                    >
                                        <SlidersHorizontal className="h-4 w-4"/>
                                        Filters
                                        {activeFilterCount > 0 && (
                                            <span className="ml-0.5 rounded-full bg-primary px-1.5 text-xs leading-5 text-primary-foreground">
                                                {activeFilterCount}
                                            </span>
                                        )}
                                    </Button>
                                    <Sheet open={isFilterSheetOpen} onOpenChange={setIsFilterSheetOpen}>
                                        <SheetContent side="bottom" className="max-h-[85dvh] overflow-y-auto rounded-t-xl">
                                            <SheetHeader>
                                                <SheetTitle>Filters</SheetTitle>
                                                <SheetDescription className="sr-only">
                                                    Narrow and sort the list. Each change applies straight away.
                                                </SheetDescription>
                                            </SheetHeader>
                                            {/* Full width, one per line: each filter's own
                                                width, set inline for a toolbar on a wide
                                                screen, is overridden with !important. */}
                                            <div
                                                data-testid="table-filters"
                                                className="flex flex-col gap-3 px-4 pb-4 [&>*]:!w-full [&>*>button]:flex-1 [&>*>button]:!w-full [&>*>button]:!max-w-none [&_button]:min-h-10"
                                            >
                                                {sortableColumns.length > 0 && (
                                                    <Select
                                                        value={sorting[0] ? `${sorting[0].id}:${sorting[0].desc ? 'desc' : 'asc'}` : ''}
                                                        onValueChange={(value) => {
                                                            const [id, direction] = value.split(':');
                                                            table.getColumn(id)?.toggleSorting(direction === 'desc');
                                                        }}
                                                    >
                                                        <SelectTrigger aria-label="Sort by" className="w-full">
                                                            <SelectValue placeholder="Sort by"/>
                                                        </SelectTrigger>
                                                        <SelectContent>
                                                            {sortableColumns.flatMap((column) => [
                                                                <SelectItem key={`${column.id}:asc`} value={`${column.id}:asc`}>
                                                                    {columnLabel(column)}, A–Z / lowest first
                                                                </SelectItem>,
                                                                <SelectItem key={`${column.id}:desc`} value={`${column.id}:desc`}>
                                                                    {columnLabel(column)}, Z–A / highest first
                                                                </SelectItem>,
                                                            ])}
                                                        </SelectContent>
                                                    </Select>
                                                )}
                                                {filters.map(renderFilter)}
                                            </div>
                                            <div className="sticky bottom-0 flex gap-2 border-t border-border bg-background p-4">
                                                <Button variant="outline" className="h-11 flex-1" onClick={handleResetAll}>
                                                    Reset all
                                                </Button>
                                                <Button className="h-11 flex-1" onClick={() => setIsFilterSheetOpen(false)}>
                                                    Done
                                                </Button>
                                            </div>
                                        </SheetContent>
                                    </Sheet>
                                </>
                            )
                        ) : (
                            <div data-testid="table-filters" className="contents">
                                {filters.map(renderFilter)}
                            </div>
                        )}
                        {/* Page-level controls (saved views, import, export).
                            Wrapped so they can read and drive the column
                            layout — see DataTableViewContext. */}
                        <DataTableViewContext.Provider value={viewContextValue}>
                            {toolbarExtra}
                        </DataTableViewContext.Provider>
                        {/* Column visibility */}
                        {enableColumnVisibility && hideableColumns.length > 0 && (
                            <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        className="max-md:size-10 md:ml-auto"
                                        aria-label="Choose visible columns"
                                    >
                                        <Columns3 className="h-4 w-4 sm:mr-2"/>
                                        <span className="hidden sm:inline">Columns</span>
                                    </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end" className="w-48">
                                    {hideableColumns.map((column) => (
                                        <DropdownMenuCheckboxItem
                                            key={column.id}
                                            className="capitalize"
                                            checked={column.getIsVisible()}
                                            onCheckedChange={(value) => column.toggleVisibility(!!value)}
                                            onSelect={(e) => e.preventDefault()}
                                        >
                                            {columnLabel(column)}
                                        </DropdownMenuCheckboxItem>
                                    ))}
                                </DropdownMenuContent>
                            </DropdownMenu>
                        )}
                        {/* Reset All Button */}
                        {(searchTerm || Object.keys(activeFilters).length > 0 || sorting.length > 0) && (
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={handleResetAll}
                            >
                                Reset All
                            </Button>
                        )}
                    </div>

                    {/* Selection Info */}
                    {selectable?.enabled && selectable.selectionInfo && (
                        <div
                            className="rounded-md border border-border bg-muted/50 px-3 py-2 text-sm text-muted-foreground">
                            {selectable.selectionInfo}
                        </div>
                    )}

                    {/* Bulk Actions Bar - Top */}
                    <BulkActionsBar position="top"/>

                    {/* A size container, so the empty state below can be as
                        wide as the box rather than the table inside it. */}
                    {isMobile ? renderMobileCards() : (
                    <div className={cn(
                        "@container relative overflow-auto rounded-md border border-border",
                        scrollMode === 'container' && "max-h-[70vh]",
                    )}>
                        <Table>
                            <TableHeader className={cn(
                                "bg-muted/95 supports-[backdrop-filter]:bg-muted/80",
                                scrollMode === 'container' && "sticky top-0 z-10 backdrop-blur",
                            )}>
                                {table.getHeaderGroups().map((headerGroup) => (
                                    <TableRow key={headerGroup.id}>
                                        {headerGroup.headers.map((header, headerIndex) => (
                                            <TableHead
                                                key={header.id}
                                                className={cn(rowClick?.enabled && headerIndex === rowArrowColumnIndex && "md:pl-10")}
                                            >
                                                {header.isPlaceholder
                                                    ? null
                                                    : flexRender(
                                                        header.column.columnDef.header,
                                                        header.getContext(),
                                                    )}
                                            </TableHead>
                                        ))}
                                    </TableRow>
                                ))}
                            </TableHeader>
                            <TableBody>
                                {isLoading ? (
                                    // Skeleton loading rows
                                    Array.from({ length: loadingRowCount }).map((_, rowIndex) => (
                                        <TableRow key={`skeleton-${rowIndex}`}>
                                            {Array.from({ length: visibleColumnCount }).map((_, colIndex) => (
                                                <TableCell key={`skeleton-${rowIndex}-${colIndex}`}>
                                                    <Skeleton className="h-4 w-full" />
                                                </TableCell>
                                            ))}
                                        </TableRow>
                                    ))
                                ) : table.getRowModel().rows?.length ? (
                                    table.getRowModel().rows.map((row) => (
                                        <React.Fragment key={row.id}>
                                            <TableRow
                                                data-state={row.getIsSelected() && "selected"}
                                                className={cn(
                                                    rowClick?.enabled && "group cursor-pointer transition-colors hover:bg-accent/30",
                                                    expandable?.enabled && row.getIsExpanded() && "bg-accent/20"
                                                )}
                                                {...(rowClick?.enabled ? {
                                                    role: "button",
                                                    tabIndex: 0,
                                                    "aria-label": `Preview`
                                                } : {})}
                                                onClick={(e) => activateRow(row, e)}
                                            >
                                                {row.getVisibleCells().map((cell, cellIndex) => {
                                                    const isFirstRegularCell = cellIndex === rowArrowColumnIndex;

                                                    return (
                                                        <TableCell
                                                            key={cell.id}
                                                            data-column-id={cell.column.id}
                                                            className={cn(
                                                                // Room for the hover arrow, from md up
                                                                rowClick?.enabled && isFirstRegularCell && "relative md:pl-10",
                                                            )}
                                                        >
                                                            {/* Add a visual indicator for clickable rows - only in the first non-expander cell */}
                                                            {rowClick?.enabled && isFirstRegularCell && (
                                                                <div
                                                                    className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground/50 opacity-0 transition-all group-hover:opacity-100 group-hover:text-primary max-md:hidden">
                                                                    <ArrowRight className="h-4 w-4"/>
                                                                </div>
                                                            )}

                                                            {flexRender(
                                                                cell.column.columnDef.cell,
                                                                cell.getContext(),
                                                            )}
                                                        </TableCell>
                                                    );
                                                })}
                                            </TableRow>
                                            {/* Add expanded row content */}
                                            {expandable?.enabled && row.getIsExpanded() && (
                                                <TableRow className="bg-accent/10">
                                                    <TableCell colSpan={row.getVisibleCells().length}
                                                               className="p-0">
                                                        {expandable.renderExpanded(row.original)}
                                                    </TableCell>
                                                </TableRow>
                                            )}
                                        </React.Fragment>
                                    ))
                                ) : (
                                    <TableRow className="hover:bg-transparent">
                                        <TableCell
                                            colSpan={visibleColumnCount}
                                            className="h-48"
                                        >
                                            {/* The cell spans every column, which on a narrow
                                                screen is wider than the box: centred across it,
                                                the message sat half off-screen. Pinned to the
                                                box's visible width (less the cell's p-2), it
                                                stays in view while the header scrolls sideways. */}
                                            {renderEmptyState("sticky left-2 w-[calc(100cqw-1rem)]")}
                                        </TableCell>
                                    </TableRow>
                                )}
                            </TableBody>
                        </Table>
                    </div>
                    )}

                    {/* Bulk Actions Bar - Bottom */}
                    <BulkActionsBar position="bottom"/>

                    {/* Delete Confirmation Dialog */}
                    {actions?.delete?.enabled && (
                        <AlertDialog
                            open={deleteModalOpen}
                            onOpenChange={(open) => {
                                if (!processing) {
                                    setDeleteModalOpen(open);
                                    if (!open) {
                                        cleanupDeleteAlert();
                                    }
                                }
                            }}
                        >
                            <AlertDialogContent>
                                <AlertDialogHeader>
                                    <AlertDialogTitle>Are you sure?</AlertDialogTitle>
                                    <AlertDialogDescription>
                                        Are you sure you want to delete this {actions.delete?.name || 'item'}
                                        {actions.delete?.value && itemToDelete ?
                                            ` "${typeof actions.delete.value === 'function' ? actions.delete.value(itemToDelete) : (itemToDelete as Record<string, unknown>)[actions.delete.value]}"` :
                                            ''}?
                                        This action cannot be undone.
                                    </AlertDialogDescription>
                                </AlertDialogHeader>
                                <AlertDialogFooter>
                                    <AlertDialogCancel disabled={processing}
                                                       onClick={cleanupDeleteAlert}>Cancel</AlertDialogCancel>
                                    <AlertDialogAction
                                        onClick={() => itemToDelete && handleDelete(itemToDelete.id)}
                                        disabled={processing}
                                        className="bg-red-600 hover:bg-red-700 dark:bg-red-500 dark:hover:bg-red-600 text-white"
                                    >
                                        {processing ? 'Deleting...' : 'Delete'}
                                    </AlertDialogAction>
                                </AlertDialogFooter>
                            </AlertDialogContent>
                        </AlertDialog>
                    )}

                    {/* Cancel Confirmation Dialog */}
                    {actions?.cancel?.enabled && (
                        <AlertDialog
                            open={cancelModalOpen}
                            onOpenChange={(open) => {
                                if (!cancelProcessing) {
                                    setCancelModalOpen(open);
                                    if (!open) {
                                        cleanupCancelAlert();
                                    }
                                }
                            }}
                        >
                            <AlertDialogContent>
                                <AlertDialogHeader>
                                    <AlertDialogTitle>Are you sure?</AlertDialogTitle>
                                    <AlertDialogDescription>
                                        Are you sure you want to cancel this {actions.cancel?.name || 'item'}
                                        {actions.cancel?.value && itemToCancel ?
                                            ` "${typeof actions.cancel.value === 'function' ? actions.cancel.value(itemToCancel) : (itemToCancel as Record<string, unknown>)[actions.cancel.value]}"` :
                                            ''}
                                        ? This action cannot be undone.
                                    </AlertDialogDescription>
                                    {itemToCancel && actions.cancel?.consequence?.(itemToCancel) ? (
                                        <p className="text-sm font-medium text-foreground">
                                            {actions.cancel.consequence(itemToCancel)}
                                        </p>
                                    ) : null}
                                </AlertDialogHeader>

                                {/* Add the reason input field */}
                                <div className="my-4">
                                    <label
                                        htmlFor="cancel-reason"
                                        className="block text-sm font-medium text-foreground mb-1"
                                    >
                                        Reason for cancellation (required)
                                    </label>
                                    <Textarea
                                        id="cancel-reason"
                                        value={cancelReason}
                                        onChange={(e) => setCancelReason(e.target.value)}
                                        placeholder="Please provide a reason for cancellation"
                                        className="w-full"
                                        disabled={cancelProcessing}
                                    />
                                    {cancelReason.trim().length > 0 && cancelReason.trim().length < 3 && (
                                        <p className="text-sm text-red-500 mt-1">
                                            Reason must be at least 3 characters long
                                        </p>
                                    )}
                                </div>

                                <AlertDialogFooter>
                                    <AlertDialogCancel
                                        disabled={cancelProcessing}
                                        onClick={cleanupCancelAlert}
                                    >
                                        Keep
                                    </AlertDialogCancel>
                                    <AlertDialogAction
                                        onClick={() => itemToCancel && handleCancel(itemToCancel.id)}
                                        disabled={cancelProcessing || !cancelReason || cancelReason.trim().length < 3}
                                        className="bg-orange-500 hover:bg-orange-600 text-white"
                                    >
                                        {cancelProcessing ? 'Cancelling...' : 'Cancel'}
                                    </AlertDialogAction>
                                </AlertDialogFooter>
                            </AlertDialogContent>
                        </AlertDialog>
                    )}

                    {/* Bulk Action Confirmation Dialog */}
                    {bulkActions?.enabled && (
                        <AlertDialog
                            open={bulkConfirmOpen}
                            onOpenChange={(open) => {
                                if (!bulkActionLoading) {
                                    setBulkConfirmOpen(open);
                                    if (!open) {
                                        cleanupBulkConfirmDialog();
                                    }
                                }
                            }}
                        >
                            <AlertDialogContent className="max-w-lg">
                                <AlertDialogHeader className="space-y-2">
                                    <AlertDialogTitle className="text-lg font-semibold">
                                        {pendingBulkAction?.confirmationTitle || 'Confirm Action'}
                                    </AlertDialogTitle>
                                    <AlertDialogDescription
                                        className="text-sm text-muted-foreground leading-relaxed">
                                        {pendingBulkAction?.confirmationDescription ||
                                            `Are you sure you want to ${pendingBulkAction?.label.toLowerCase()} ${pendingSelectedItems.length} item${pendingSelectedItems.length !== 1 ? 's' : ''}?`}
                                        {pendingBulkAction?.isDestructive && (
                                            <span className="block mt-2 text-sm text-red-600 font-medium">
                                                This action cannot be undone.
                                            </span>
                                        )}
                                    </AlertDialogDescription>
                                </AlertDialogHeader>

                                {/* Divider */}
                                <hr className="my-4 border-border"/>

                                {/* Custom form fields */}
                                {pendingBulkAction && pendingBulkAction.customFormFields && pendingBulkAction.customFormFields.length > 0 && (
                                    <div className="space-y-4">
                                        {pendingBulkAction.customFormFields.map((field) => {
                                            const fieldValue = bulkActionFormData[field.name];
                                            const stringValue = typeof fieldValue === 'string' ? fieldValue : String(fieldValue ?? '');

                                            return (
                                                <div key={field.name} className="space-y-1">
                                                    <Label htmlFor={field.name} className="text-sm font-medium mr-3">
                                                        {field.label}
                                                        {field.required && <span className="text-red-500 ml-1">*</span>}
                                                    </Label>
                                                    {field.type === 'date' ? (
                                                        <DatePicker
                                                            /* The field holds yyyy-MM-dd: read it as that local date.
                                                               new Date() reads it as midnight UTC, the day before west of UTC. */
                                                            value={fieldValue && typeof fieldValue === 'string' ? new Date(`${fieldValue.slice(0, 10)}T00:00:00`) : undefined}
                                                            onChange={(date) => {
                                                                const dateValue = date
                                                                    ? `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
                                                                    : '';

                                                                setBulkActionFormData((prev) => ({
                                                                    ...prev,
                                                                    [field.name]: dateValue,
                                                                }));

                                                                // Validate on change
                                                                if (field.validate && dateValue) {
                                                                    const error = field.validate(dateValue, pendingSelectedItems);
                                                                    setBulkActionFormErrors((prev) => ({
                                                                        ...prev,
                                                                        [field.name]: error || '',
                                                                    }));
                                                                } else {
                                                                    setBulkActionFormErrors((prev) => ({
                                                                        ...prev,
                                                                        [field.name]: '',
                                                                    }));
                                                                }
                                                            }}
                                                        />
                                                    ) : field.type === 'select' ? (
                                                        <Select
                                                            value={stringValue}
                                                            onValueChange={(value) => {
                                                                setBulkActionFormData((prev) => ({
                                                                    ...prev,
                                                                    [field.name]: value,
                                                                }));
                                                                setBulkActionFormErrors((prev) => ({
                                                                    ...prev,
                                                                    [field.name]: '',
                                                                }));
                                                            }}
                                                        >
                                                            <SelectTrigger id={field.name} className="w-full">
                                                                <SelectValue placeholder={field.placeholder ?? 'Select an option'}/>
                                                            </SelectTrigger>
                                                            <SelectContent>
                                                                {(field.options ?? []).map((option) => (
                                                                    <SelectItem key={option.value} value={option.value}>
                                                                        {option.label}
                                                                    </SelectItem>
                                                                ))}
                                                            </SelectContent>
                                                        </Select>
                                                    ) : field.type === 'textarea' ? (
                                                        <Textarea
                                                            id={field.name}
                                                            value={stringValue}
                                                            onChange={(e) => {
                                                                setBulkActionFormData((prev) => ({
                                                                    ...prev,
                                                                    [field.name]: e.target.value,
                                                                }));
                                                            }}
                                                            placeholder={field.placeholder}
                                                            className="w-full border-muted rounded-md px-3 py-2 focus:ring-2 focus:ring-primary focus:outline-none"
                                                        />
                                                    ) : (
                                                        <Input
                                                            id={field.name}
                                                            type={field.type}
                                                            value={stringValue}
                                                            onChange={(e) => {
                                                                setBulkActionFormData((prev) => ({
                                                                    ...prev,
                                                                    [field.name]: e.target.value,
                                                                }));
                                                            }}
                                                            placeholder={field.placeholder}
                                                            className="w-full border-muted rounded-md px-3 py-2 focus:ring-2 focus:ring-primary focus:outline-none"
                                                        />
                                                    )}

                                                    {bulkActionFormErrors[field.name] && (
                                                        <p className="text-sm text-red-500 mt-1">{bulkActionFormErrors[field.name]}</p>
                                                    )}
                                                </div>
                                            );
                                        })}
                                    </div>
                                )}

                                <AlertDialogFooter className="mt-6 flex justify-end gap-2">
                                    <AlertDialogCancel
                                        disabled={!!bulkActionLoading}
                                        onClick={cleanupBulkConfirmDialog}
                                        className="rounded-md border border-border px-4 py-2 text-sm hover:bg-muted"
                                    >
                                        Cancel
                                    </AlertDialogCancel>
                                    <AlertDialogAction
                                        onClick={async () => {
                                            if (pendingBulkAction) {
                                                const validationErrors: Record<string, string> = {};
                                                let hasErrors = false;

                                                pendingBulkAction.customFormFields?.forEach((field) => {
                                                    const value = bulkActionFormData[field.name];

                                                    if (field.required && !value) {
                                                        validationErrors[field.name] = `${field.label} is required`;
                                                        hasErrors = true;
                                                    }

                                                    if (value && field.validate) {
                                                        const error = field.validate(value, pendingSelectedItems);
                                                        if (error) {
                                                            validationErrors[field.name] = error;
                                                            hasErrors = true;
                                                        }
                                                    }
                                                });

                                                setBulkActionFormErrors(validationErrors);
                                                if (hasErrors) return;

                                                await handleBulkAction(pendingBulkAction, pendingSelectedItems, bulkActionFormData);
                                                cleanupBulkConfirmDialog();
                                            }
                                        }}
                                        disabled={
                                            !!bulkActionLoading ||
                                            Object.values(bulkActionFormErrors).some((error) => !!error)
                                        }
                                        className={cn(
                                            "rounded-md px-4 py-2 text-sm font-medium",
                                            pendingBulkAction?.isDestructive
                                                ? "bg-red-600 hover:bg-red-700 dark:bg-red-500 dark:hover:bg-red-600 text-white"
                                                : "bg-primary text-white hover:bg-primary/90"
                                        )}
                                    >
                                        {bulkActionLoading === pendingBulkAction?.id ? (
                                            <>
                                                <Loader2 className="h-4 w-4 animate-spin mr-2"/>
                                                Processing...
                                            </>
                                        ) : (
                                            pendingBulkAction?.label || 'Confirm'
                                        )}
                                    </AlertDialogAction>
                                </AlertDialogFooter>
                            </AlertDialogContent>
                        </AlertDialog>
                    )}

                    {/* Pagination - hidden when loading */}
                    {!isLoading && (
                        <div className="mt-4">
                            <Pagination
                                currentPage={data.current_page}
                                lastPage={data.last_page}
                                total={data.total}
                                from={data.from ?? 0}
                                to={data.to ?? 0}
                                perPage={data.per_page}
                                pageName={pageParamName}
                                only={onlyProps}
                            />

                            {/* Pro Tip for Keyboard Navigation - hidden on mobile */}
                            {data.last_page > 1 && (
                                <div
                                    className="hidden sm:flex justify-end pb-2"> {/* Aligns hint to the right, adds some vertical spacing */}
                                    <div
                                        className="flex items-center gap-1.5 text-xs text-muted-foreground"> {/* Compact styling for the tip */}
                                        <Info className="h-4 w-4 text-blue-500"/> {/* Info icon */}
                                        <span>Pro tip: Navigate with</span>
                                        <kbd
                                            className="pointer-events-none ml-1 inline-flex h-5 select-none items-center gap-1 rounded border bg-muted px-1.5 font-mono text-[10px] font-medium text-muted-foreground opacity-100">
                                            ←
                                        </kbd>
                                        <kbd
                                            className="pointer-events-none inline-flex h-5 select-none items-center gap-1 rounded border bg-muted px-1.5 font-mono text-[10px] font-medium text-muted-foreground opacity-100">
                                            →
                                        </kbd>
                                        <span className="ml-0.5">keys</span>
                                    </div>
                                </div>
                            )}
                        </div>
                    )}
                </div>
            </div>
        </div>
    );
}
