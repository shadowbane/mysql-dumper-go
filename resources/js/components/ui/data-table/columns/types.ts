/**
 * A dynamically-resolved cell value.
 *
 * Intentionally permissive: column values are read from arbitrary server payloads
 * by `accessorKey` lookup, so their type is not knowable here. Consumers narrow at
 * the call site inside their own `transform` callbacks. Tightening this to `unknown`
 * is a breaking change for every existing column config.
 */
/* eslint-disable-next-line @typescript-eslint/no-explicit-any */
export type ColumnValue = any;

/** The full row a cell belongs to. Permissive for the same reason as {@link ColumnValue}. */
/* eslint-disable-next-line @typescript-eslint/no-explicit-any */
export type ColumnRow = any;

export type ColumnType =
    'text'
    | 'number'
    | 'date'
    | 'datetime'
    | 'badge'
    | 'currency'
    | 'boolean'
    | 'color'
    | 'select'
    | 'custom';

export interface BaseColumnConfig {
    name: string;
    label: string;
    type?: ColumnType;
    sortable?: boolean;
    className?: string;
    headerClassName?: string;
    /**
     * Left out on a phone until turned on in the Columns menu, so the table
     * keeps to the columns that matter on a small screen.
     */
    hideOnMobile?: boolean;
}

export interface TextColumnConfig extends BaseColumnConfig {
    type?: 'text';
    prefix?: string;
    suffix?: string;
    limit?: number;
    transform?: (value: ColumnValue, row?: ColumnRow) => string;
    /**
     * Whether an empty (null) value goes through `transform` too, for a
     * column where empty means something, e.g. "follows the company default".
     * Otherwise it shows "-".
     */
    transformEmpty?: boolean;
}

/**
 * Whose clock an instant (a timestamp with a time of day) is shown on.
 *
 * `viewer`, the default, is the browser's own timezone: right for activity
 * timestamps such as `created_at`, which people read against their own day.
 * `company` is the company's `timezone` setting: right for times that belong
 * to the company's schedule, such as a pickup window, which must read the same
 * for a dispatcher abroad as for the driver. Calendar dates have no clock and
 * print as stored either way.
 */
export type ColumnClock = 'viewer' | 'company';

export interface DateColumnConfig extends BaseColumnConfig {
    type: 'date';
    format?: string;
    /** See ColumnClock. Defaults to `viewer`. */
    clock?: ColumnClock;
    /**
     * Whether the value is a calendar date, printed as the date it stores
     * wherever the viewer is, rather than an instant printed as its date on
     * the column's clock.
     *
     * Left unset, the value's shape decides: `2026-10-12`, or that date's
     * midnight UTC (`2026-10-12T00:00:00.000000Z`, `…+00:00`), the way a `date`
     * cast and a document date are sent, is a calendar date; a timestamp with a
     * time of day (a `created_at`) is an instant. `true` takes the date part of
     * any value (a date stored with a stray time); `false` always reads an
     * instant (a timestamp that may fall on midnight UTC).
     */
    dateOnly?: boolean;
    transform?: (value: ColumnValue, row?: ColumnRow) => string;
}

export interface DateTimeColumnConfig extends BaseColumnConfig {
    type: 'datetime';
    format?: string;
    /** See ColumnClock. Defaults to `viewer`. */
    clock?: ColumnClock;
    /** Print the clock's timezone after the time: the browser's short name, or the company's "UTC+08:00". */
    showTimeZone?: boolean;
    transform?: (value: ColumnValue, row?: ColumnRow) => string;
}

export interface NumberColumnConfig extends BaseColumnConfig {
    type: 'number';
    decimals?: number;
    prefix?: string;
    suffix?: string;
    /** Rendered as the cell's content, inside its `font-mono` wrapper. */
    transform?: (value: ColumnValue, row?: ColumnRow) => React.ReactNode;
}

export interface CurrencyColumnConfig extends BaseColumnConfig {
    type: 'currency';
    currencyCode?: string;
    currencyField?: string; // Field name containing the currency code
    showCurrencyCode?: boolean;
    /** Rendered as the cell's content, inside its right-aligned wrapper. */
    transform?: (value: ColumnValue, row?: ColumnRow) => React.ReactNode;
}

export type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'outline' | 'success';

export interface BadgeColumnConfig extends BaseColumnConfig {
    type: 'badge';
    variant?: BadgeVariant;
    transform?: (value: unknown, row?: unknown) => string;
    transformVariant?: (value: unknown, row?: unknown) => BadgeVariant;
}

export interface BooleanColumnConfig extends BaseColumnConfig {
    type: 'boolean';
    /** The cell's content for a true value; "Yes" when unset. */
    trueLabel?: React.ReactNode;
    /** The cell's content for a false value; "No" when unset. */
    falseLabel?: React.ReactNode;
    transform?: (value: ColumnValue, row?: ColumnRow) => boolean;
}

export interface ColorColumnConfig extends BaseColumnConfig {
    type: 'color';
    showColorValue?: boolean; // Whether to show the color value (default: true)
    swatchSize?: 'sm' | 'md' | 'lg'; // Size of the color swatch
    transform?: (value: ColumnValue, row?: ColumnRow) => string;
}

export interface SelectFromArrayColumnConfig extends BaseColumnConfig {
    type: 'select';
    options: {
        data: Record<string | number, ColumnValue>;  // The options data as key-value pairs
        displayCallback?: (value: ColumnValue, row?: ColumnRow) => string;  // Optional callback to format the display
        displayField?: string;  // Optional field name to display from the value object
        displayTemplate?: string; // Optional template like "{code} - {name}"
    };
    transform?: (value: ColumnValue, row?: ColumnRow) => string | number;
}

export interface CustomColumnConfig extends BaseColumnConfig {
    type: 'custom';
    transform: (value: ColumnValue, row?: ColumnRow) => React.ReactNode;
}

export type ColumnConfig =
    | TextColumnConfig
    | DateColumnConfig
    | DateTimeColumnConfig
    | NumberColumnConfig
    | CurrencyColumnConfig
    | BadgeColumnConfig
    | BooleanColumnConfig
    | ColorColumnConfig
    | SelectFromArrayColumnConfig
    | CustomColumnConfig;
