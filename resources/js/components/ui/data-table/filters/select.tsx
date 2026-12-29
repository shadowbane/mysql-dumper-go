import React from 'react';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
} from '@/components/ui/select';
import {Popover, PopoverContent, PopoverTrigger} from '@/components/ui/popover';
import {Button} from '@/components/ui/button';
import {Check, ChevronDown, X} from 'lucide-react';
import {SelectFilterProps} from './types';
import {cn} from '@/lib/utils';
import {PHONE_FILL_TRIGGER, PHONE_HALF_ROW} from './phone-layout';

interface ExtendedSelectFilterProps extends Omit<SelectFilterProps, 'type'> {
    resetSignal?: number;
    minWidth?: string;
    className?: string;
}

export function SelectFilter({
                                 identifier,
                                 label,
                                 options,
                                 multiple = false,
                                 onFilterChange,
                                 initialValue,
                                 resetSignal,
                                 minWidth = '180px',
                                 className,
                             }: ExtendedSelectFilterProps) {
    const [value, setValue] = React.useState<string | string[]>(
        multiple ? (Array.isArray(initialValue) ? initialValue : []) : (initialValue || '')
    );
    const [open, setOpen] = React.useState(false);

    React.useEffect(() => {
        if (initialValue) {
            setValue(
                multiple
                    ? Array.isArray(initialValue)
                        ? initialValue
                        : [initialValue]
                    : initialValue,
            );
        } else {
            setValue(multiple ? [] : '');
        }
    }, [initialValue, multiple]);

    React.useEffect(() => {
        if (resetSignal) {
            setValue(multiple ? [] : '');
        }
    }, [resetSignal, multiple]);

    const handleChange = (newValue: string) => {
        if (multiple) {
            const newValues = Array.isArray(value) ? [...value] : [];
            const valueIndex = newValues.indexOf(newValue);

            if (valueIndex === -1) {
                newValues.push(newValue);
            } else {
                newValues.splice(valueIndex, 1);
            }

            setValue(newValues);
            onFilterChange?.(identifier, newValues.length > 0 ? newValues : null);
        } else {
            setValue(newValue);
            onFilterChange?.(identifier, newValue);
        }
    };

    const handleReset = () => {
        setValue(multiple ? [] : '');
        onFilterChange?.(identifier, null);
    };

    const getDisplayValue = () => {
        if (multiple && Array.isArray(value)) {
            if (value.length === 0) return label;
            if (value.length === 1) {
                const option = options.find(opt => opt.value.toString() === value[0]);
                return option ? option.label : label;
            }
            return `${value.length} selected`;
        }

        if (!Array.isArray(value) && value) {
            const option = options.find(opt => opt.value.toString() === value);
            return option ? option.label : label;
        }

        return label;
    };

    const isOptionSelected = (optionValue: string) => {
        if (multiple && Array.isArray(value)) {
            return value.includes(optionValue);
        }
        return value === optionValue;
    };

    const hasValue = multiple
        ? Array.isArray(value) && value.length > 0
        : Boolean(value);

    // Multi-select uses a Popover so every option can always be toggled
    // (Radix Select won't fire onValueChange when clicking the current value)
    if (multiple) {
        return (
            <div className={cn("flex items-center gap-2", PHONE_HALF_ROW, className)}>
                <Popover open={open} onOpenChange={setOpen}>
                    <PopoverTrigger asChild>
                        <Button
                            variant="outline"
                            role="combobox"
                            aria-expanded={open}
                            className={cn("bg-background justify-between font-normal", PHONE_FILL_TRIGGER)}
                            style={{minWidth, width: minWidth, maxWidth: minWidth}}
                        >
                            <span className="truncate">{getDisplayValue()}</span>
                            <ChevronDown className="ml-2 h-4 w-4 shrink-0 opacity-50"/>
                        </Button>
                    </PopoverTrigger>
                    <PopoverContent
                        align="start"
                        className="max-h-64 w-max max-w-[min(24rem,calc(100vw-2rem))] min-w-[var(--radix-popover-trigger-width)] overflow-y-auto p-1"
                    >
                        {options.map((option) => {
                            const selected = isOptionSelected(option.value.toString());
                            return (
                                <button
                                    key={option.value.toString()}
                                    type="button"
                                    onClick={() => handleChange(option.value.toString())}
                                    className={cn(
                                        "flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-sm cursor-pointer hover:bg-accent",
                                        selected && "bg-accent"
                                    )}
                                >
                                    <div className={cn(
                                        "flex h-4 w-4 shrink-0 items-center justify-center rounded border",
                                        selected ? "bg-primary border-primary" : "border-input"
                                    )}>
                                        {selected && <Check className="h-3 w-3 text-primary-foreground"/>}
                                    </div>
                                    <span className="min-w-0 flex-1 truncate text-left">
                                        {option.label}
                                    </span>
                                </button>
                            );
                        })}
                    </PopoverContent>
                </Popover>
                {hasValue && (
                    <Button
                        variant="ghost"
                        size="icon"
                        className="h-8 w-8 -ml-1"
                        onClick={handleReset}
                    >
                        <X className="h-4 w-4"/>
                    </Button>
                )}
            </div>
        );
    }

    return (
        <div className={cn("flex items-center gap-2", PHONE_HALF_ROW, className)}>
            <Select
                value={Array.isArray(value) ? value[0] || '' : value}
                onValueChange={handleChange}
            >
                <SelectTrigger
                    className={cn("bg-background", PHONE_FILL_TRIGGER)}
                    style={{ minWidth, width: minWidth, maxWidth: minWidth }}
                >
                    <span className="truncate">
                        {getDisplayValue()}
                    </span>
                </SelectTrigger>
                <SelectContent>
                    {options.map((option) => (
                        <SelectItem
                            key={option.value.toString()}
                            value={option.value.toString()}
                        >
                            {option.label}
                        </SelectItem>
                    ))}
                </SelectContent>
            </Select>
            {hasValue && (
                <Button
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8 -ml-1"
                    onClick={handleReset}
                >
                    <X className="h-4 w-4"/>
                </Button>
            )}
        </div>
    );
}
