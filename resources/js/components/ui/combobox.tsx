"use client";

import * as React from "react";
import {Check, ChevronsUpDown} from "lucide-react";
import {cn} from "@/lib/utils";
import {Button} from "@/components/ui/button";
import {
    Command,
    CommandEmpty,
    CommandGroup,
    CommandInput,
    CommandItem,
    CommandList,
} from "@/components/ui/command";
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from "@/components/ui/popover";
import {Badge} from "@/components/ui/badge";

interface ComboboxProps<T extends { id: string | number; name: string; disabled?: boolean }> {
    options?: T[];
    placeholder?: string;
    searchPlaceholder?: string;
    emptyText?: string;
    className?: string;
    value?: T | T[] | null;
    onChange: (value: T | T[] | null) => void;
    multiple?: boolean;
    disabled?: boolean;
    allowClear?: boolean;
}

export function Combobox<T extends { id: string | number; name: string; disabled?: boolean }>({
                                                                              options = [],
                                                                              placeholder = "Select...",
                                                                              searchPlaceholder = "Search...",
                                                                              emptyText = "No options found.",
                                                                              className,
                                                                              value,
                                                                              onChange,
                                                                              multiple = false,
                                                                              disabled = false,
                                                                              allowClear = false,
                                                                          }: ComboboxProps<T>) {
    const [open, setOpen] = React.useState(false);
    const [search, setSearch] = React.useState("");
    const safeOptions = Array.isArray(options) ? options : [];

    const filteredOptions = safeOptions.filter(option =>
        option.name.toLowerCase().includes(search.toLowerCase())
    );

    const handleSelect = (option: T) => {
        if (option.disabled) return;
        if (multiple) {
            const currentValue = Array.isArray(value) ? value : [];
            if (currentValue.some(item => item.id === option.id)) {
                onChange(currentValue.filter(item => item.id !== option.id));
            } else {
                onChange([...currentValue, option]);
            }
        } else {
            onChange(option);
            setOpen(false);
        }
        setSearch("");
    };

    const isSelected = (option: T) => {
        if (multiple) {
            return Array.isArray(value) && value.some(item => item.id === option.id);
        }
        return !Array.isArray(value) && value?.id === option.id;
    };

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={open}
                    disabled={disabled}
                    className={cn(
                        "w-full justify-between rounded-lg border-input px-3 text-left text-base bg-background",
                        "hover:bg-accent hover:text-accent-foreground",
                        "data-[state=open]:bg-accent/50",
                        "min-h-10",
                        multiple ? "py-2 h-auto" : "h-10 py-2",
                        className,
                    )}
                >
                    <div className="flex flex-col w-full gap-1 overflow-hidden">
                        {multiple ? (
                            Array.isArray(value) && value.length > 0 ? (
                                <div className="flex flex-wrap items-start gap-1 w-full">
                                    {value.map(item => (
                                        <Badge
                                            key={item.id}
                                            variant="secondary"
                                        >
                                            {item.name}
                                        </Badge>
                                    ))}
                                </div>
                            ) : (
                                <span className="text-muted-foreground py-1">{placeholder}</span>
                            )
                        ) : (
                            <span className={cn(
                                !value && "text-muted-foreground",
                                "py-1 truncate",
                                "text-ellipsis overflow-hidden whitespace-nowrap"
                            )}>
                                {!Array.isArray(value) && value ? value.name : placeholder}
                            </span>
                        )}
                    </div>
                    <div className="flex items-center gap-1">
                        <ChevronsUpDown className="ml-1 h-4 w-4 shrink-0 opacity-50"/>
                    </div>
                </Button>
            </PopoverTrigger>
            <PopoverContent
                className="w-[var(--radix-popover-trigger-width)] p-0"
                align="start"
            >
                <Command className="w-full rounded-lg border border-input shadow-md">
                    <CommandInput
                        placeholder={searchPlaceholder}
                        className="py-3 px-3 text-base"
                        value={search}
                        onValueChange={setSearch}
                    />
                    <CommandList>
                        <CommandEmpty className="py-4 text-center text-sm text-muted-foreground">
                            {emptyText}
                        </CommandEmpty>
                        <CommandGroup>
                            {allowClear && !multiple && value && (
                                <CommandItem
                                    onSelect={() => {
                                        onChange(null);
                                        setOpen(false);
                                        setSearch("");
                                    }}
                                    className="px-4 py-3 text-base aria-selected:bg-accent text-muted-foreground"
                                >
                                    <Check className="mr-2 h-4 w-4 opacity-0" />
                                    Clear selection
                                </CommandItem>
                            )}
                            {multiple && filteredOptions.length > 1 && (
                                <CommandItem
                                    onSelect={() => {
                                        if (multiple) {
                                            const allSelected = Array.isArray(value) &&
                                                value.length === filteredOptions.length;
                                            onChange(allSelected ? [] : [...filteredOptions.filter(o => !o.disabled)]);
                                        }
                                    }}
                                    className="px-4 py-3 text-base aria-selected:bg-accent"
                                >
                                    <Check
                                        className={cn(
                                            "mr-2 h-4 w-4",
                                            multiple &&
                                            Array.isArray(value) &&
                                            value.length === filteredOptions.length
                                                ? "opacity-100"
                                                : "opacity-0",
                                        )}
                                    />
                                    {multiple &&
                                    Array.isArray(value) &&
                                    value.length === filteredOptions.length
                                        ? "Deselect All"
                                        : "Select All"}
                                </CommandItem>
                            )}
                            {filteredOptions.map((option) => (
                                <CommandItem
                                    key={option.id}
                                    value={option.name}
                                    onSelect={() => handleSelect(option)}
                                    className={cn(
                                        "px-4 py-3 text-base aria-selected:bg-accent",
                                        option.disabled && "opacity-50 cursor-not-allowed"
                                    )}
                                    disabled={option.disabled}
                                >
                                    <Check
                                        className={cn(
                                            "mr-2 h-4 w-4",
                                            isSelected(option) ? "opacity-100" : "opacity-0",
                                        )}
                                    />
                                    {option.name}
                                </CommandItem>
                            ))}
                        </CommandGroup>
                    </CommandList>
                </Command>
            </PopoverContent>
        </Popover>
    );
}