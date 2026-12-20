export type FilterValue = string | number | boolean | Date | null | undefined;

export interface BaseFilterProps {
    identifier: string;
    label: string;
    onFilterChange?: (identifier: string, value: FilterValue | FilterValue[]) => void;
    resetSignal?: number; // Add this to trigger resets
    minWidth?: string; // Minimum width for the filter (e.g., '180px', '200px')
    className?: string; // Additional CSS classes
    breakBefore?: boolean; // Force this filter to start on a new row
}

export interface DateRangeFilterProps extends BaseFilterProps {
    type: 'date_range';
    options?: {
        timePicker?: boolean;
        timePickerIncrement?: number;
        showDropdowns?: boolean;
        minDate?: Date;
        maxDate?: Date;
    };
    initialValue?: [string | undefined, string | undefined];
}

export interface SelectFilterProps extends BaseFilterProps {
    type: 'select';
    options: { label: string; value: string | number }[];
    multiple?: boolean;
    initialValue?: string | string[];
    defaultValue?: string | string[];
}

export interface ToggleFilterProps extends BaseFilterProps {
    type: 'toggle';
    initialValue?: boolean;
}

export interface ComboboxFilterProps extends BaseFilterProps {
    type: 'combobox';
    options: { label: string; value: string | number }[];
    multiple?: boolean;
    initialValue?: string | string[];
}

export interface NumberRangeFilterProps extends BaseFilterProps {
    type: 'number_range';
    options?: {
        prefix?: string;
        suffix?: string;
        step?: number;
        min?: number;
        max?: number;
    };
    initialValue?: [number | undefined, number | undefined];
}

export type FilterProps = DateRangeFilterProps | SelectFilterProps | ToggleFilterProps | ComboboxFilterProps | NumberRangeFilterProps;
