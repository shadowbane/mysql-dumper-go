import React from 'react';
import {Check, ChevronDown, X} from 'lucide-react';
import {Button} from '@/components/ui/button';
import {Popover, PopoverContent, PopoverTrigger} from '@/components/ui/popover';
import {
    Command,
    CommandEmpty,
    CommandGroup,
    CommandInput,
    CommandItem,
    CommandList,
} from '@/components/ui/command';
import {cn} from '@/lib/utils';
import {PHONE_FILL_TRIGGER, PHONE_HALF_ROW} from './phone-layout';
import {ComboboxFilterProps} from './types';

interface ExtendedComboboxFilterProps extends Omit<ComboboxFilterProps, 'type'> {
    resetSignal?: number;
    minWidth?: string;
    className?: string;
}

function parseInitialValues(
    initialValue: string | string[] | undefined,
    multiple: boolean,
): string[] {
    if (!initialValue) return [];
    if (Array.isArray(initialValue)) {
        const items = multiple
            ? initialValue.flatMap((v) => v.split(',').map((s) => s.trim()).filter(Boolean))
            : initialValue.map((v) => v.trim()).filter(Boolean);
        return Array.from(new Set(items));
    }
    if (multiple) {
        return Array.from(
            new Set(initialValue.split(',').map((s) => s.trim()).filter(Boolean)),
        );
    }
    return [initialValue];
}

export function ComboboxFilter({
    identifier,
    label,
    options,
    multiple = false,
    onFilterChange,
    initialValue,
    resetSignal,
    minWidth = '180px',
    className,
}: ExtendedComboboxFilterProps) {
    const [selected, setSelected] = React.useState<string[]>(() =>
        parseInitialValues(initialValue, multiple),
    );
    const [open, setOpen] = React.useState(false);
    const [search, setSearch] = React.useState('');

    React.useEffect(() => {
        setSelected(parseInitialValues(initialValue, multiple));
    }, [initialValue, multiple]);

    React.useEffect(() => {
        if (resetSignal) {
            setSelected([]);
        }
    }, [resetSignal]);

    const filteredOptions = options.filter(opt =>
        opt.label.toLowerCase().includes(search.toLowerCase())
    );

    const handleToggle = (value: string) => {
        if (multiple) {
            const next = selected.includes(value)
                ? selected.filter(v => v !== value)
                : Array.from(new Set([...selected, value]));
            setSelected(next);
            onFilterChange?.(identifier, next.length > 0 ? next : null);
        } else {
            const next = selected[0] === value ? [] : [value];
            setSelected(next);
            onFilterChange?.(identifier, next.length > 0 ? next[0] : null);
            setOpen(false);
        }
    };

    const handleReset = () => {
        setSelected([]);
        onFilterChange?.(identifier, null);
    };

    const getDisplayValue = () => {
        if (selected.length === 0) return label;
        if (!multiple || selected.length === 1) {
            const opt = options.find(o => o.value.toString() === selected[0]);
            return opt ? opt.label : label;
        }
        return `${selected.length} selected`;
    };

    return (
        <div className={cn('flex items-center gap-2', PHONE_HALF_ROW, className)}>
            <Popover open={open} onOpenChange={(isOpen) => {
                setOpen(isOpen);
                if (!isOpen) setSearch('');
            }}>
                <PopoverTrigger asChild>
                    <Button
                        variant="outline"
                        role="combobox"
                        aria-expanded={open}
                        className={cn('bg-background justify-between font-normal', PHONE_FILL_TRIGGER)}
                        style={{minWidth, width: minWidth, maxWidth: minWidth}}
                    >
                        <span className="truncate">{getDisplayValue()}</span>
                        <ChevronDown className="ml-2 h-4 w-4 shrink-0 opacity-50"/>
                    </Button>
                </PopoverTrigger>
                <PopoverContent
                    className="min-w-[var(--radix-popover-trigger-width)] w-max max-w-[min(28rem,calc(100vw-2rem))] p-0"
                    align="start"
                >
                    <Command shouldFilter={false}>
                        <CommandInput
                            placeholder="Search..."
                            value={search}
                            onValueChange={setSearch}
                        />
                        <CommandList className="max-h-[200px] overflow-y-auto [&::-webkit-scrollbar]:w-2 [&::-webkit-scrollbar-track]:bg-transparent [&::-webkit-scrollbar-thumb]:bg-gray-300 dark:[&::-webkit-scrollbar-thumb]:bg-gray-400 [&::-webkit-scrollbar-thumb]:rounded-full hover:[&::-webkit-scrollbar-thumb]:bg-gray-400">
                            <CommandEmpty className="py-4 text-center text-sm text-muted-foreground">
                                No options found.
                            </CommandEmpty>
                            <CommandGroup>
                                {filteredOptions.map((option) => {
                                    const isSelected = selected.includes(option.value.toString());
                                    return (
                                        <CommandItem
                                            key={option.value.toString()}
                                            value={option.value.toString()}
                                            onSelect={() => handleToggle(option.value.toString())}
                                            className="flex items-center gap-2 px-3 py-2 text-sm cursor-pointer"
                                        >
                                            <div className={cn(
                                                'flex h-4 w-4 shrink-0 items-center justify-center rounded border',
                                                isSelected ? 'bg-primary border-primary' : 'border-input'
                                            )}>
                                                {isSelected && <Check className="h-3 w-3 text-primary-foreground"/>}
                                            </div>
                                            <span className="whitespace-nowrap">{option.label}</span>
                                        </CommandItem>
                                    );
                                })}
                            </CommandGroup>
                        </CommandList>
                    </Command>
                </PopoverContent>
            </Popover>
            {selected.length > 0 && (
                <Button variant="ghost" size="icon" className="h-8 w-8 -ml-1" onClick={handleReset}>
                    <X className="h-4 w-4"/>
                </Button>
            )}
        </div>
    );
}
