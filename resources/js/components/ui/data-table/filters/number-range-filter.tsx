import React from 'react';
import {SlidersHorizontal, X} from 'lucide-react';
import {Button} from '@/components/ui/button';
import {Input} from '@/components/ui/input';
import {Popover, PopoverContent, PopoverTrigger} from '@/components/ui/popover';
import {Label} from '@/components/ui/label';
import {cn} from '@/lib/utils';
import {PHONE_FILL_TRIGGER, PHONE_HALF_ROW} from './phone-layout';

interface NumberRangeOptions {
    prefix?: string;
    suffix?: string;
    step?: number;
    min?: number;
    max?: number;
}

interface ExtendedNumberRangeFilterProps {
    identifier: string;
    label: string;
    options?: NumberRangeOptions;
    onFilterChange: (identifier: string, value: [number | undefined, number | undefined] | null) => void;
    initialValue?: [number | undefined, number | undefined];
    resetSignal?: number;
    minWidth?: string;
    className?: string;
}

type Draft = { min: string; max: string };

const EMPTY_DRAFT: Draft = {min: '', max: ''};

const toDraft = (value?: [number | undefined, number | undefined]): Draft =>
    value ? {min: value[0] !== undefined ? String(value[0]) : '', max: value[1] !== undefined ? String(value[1]) : ''} : EMPTY_DRAFT;

export function NumberRangeFilter({
                                       identifier,
                                       label,
                                       options = {},
                                       onFilterChange,
                                       initialValue,
                                       resetSignal,
                                       minWidth = '230px',
                                       className,
                                   }: ExtendedNumberRangeFilterProps) {
    const committed = toDraft(initialValue);

    const [open, setOpen] = React.useState(false);
    const [draft, setDraft] = React.useState<Draft>(committed);

    // Keep the draft in sync with the committed value whenever it changes
    // from outside (e.g. browser back/forward navigation).
    React.useEffect(() => {
        setDraft(committed);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [initialValue?.[0], initialValue?.[1]]);

    React.useEffect(() => {
        if (resetSignal) {
            setDraft(EMPTY_DRAFT);
        }
    }, [resetSignal]);

    const hasCommittedValue = committed.min !== '' || committed.max !== '';
    const isInvalid = draft.min !== '' && draft.max !== '' && Number(draft.min) > Number(draft.max);
    const isDirty = draft.min !== committed.min || draft.max !== committed.max;

    const format = (v: string) => `${options.prefix ?? ''}${Number(v).toLocaleString()}${options.suffix ?? ''}`;

    const getDisplayValue = () => {
        if (!hasCommittedValue) return label;
        if (committed.min !== '' && committed.max !== '') return `${format(committed.min)} - ${format(committed.max)}`;
        if (committed.min !== '') return `From ${format(committed.min)}`;

        return `Up to ${format(committed.max)}`;
    };

    const commit = (next: Draft) => {
        if (next.min === '' && next.max === '') {
            onFilterChange(identifier, null);
        } else {
            onFilterChange(identifier, [
                next.min === '' ? undefined : Number(next.min),
                next.max === '' ? undefined : Number(next.max),
            ]);
        }
    };

    const handleApply = () => {
        if (isInvalid) return;
        commit(draft);
        setOpen(false);
    };

    const handleClear = () => {
        setDraft(EMPTY_DRAFT);
        commit(EMPTY_DRAFT);
        setOpen(false);
    };

    const handleKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'Enter') {
            e.preventDefault();
            handleApply();
        }
    };

    return (
        <div className={cn("flex items-center gap-2", PHONE_HALF_ROW, className)}>
            <Popover open={open} onOpenChange={(next) => {
                setOpen(next);
                if (next) {
                    // Re-sync to the last committed value each time it's opened,
                    // so a dismissed edit never leaks into the next session.
                    setDraft(committed);
                }
            }}>
                <PopoverTrigger asChild>
                    <Button
                        variant="outline"
                        className={cn(
                            "justify-start text-left font-normal bg-background truncate",
                            PHONE_FILL_TRIGGER,
                            hasCommittedValue && "border-primary/50 text-foreground"
                        )}
                        style={{minWidth, width: minWidth}}
                    >
                        <SlidersHorizontal className="mr-2 h-4 w-4 shrink-0 opacity-70"/>
                        <span className="truncate">{getDisplayValue()}</span>
                    </Button>
                </PopoverTrigger>
                <PopoverContent className="w-72 p-4" align="start">
                    <div className="space-y-3">
                        <p className="text-sm font-medium">{label}</p>
                        <div className="flex items-start gap-2">
                            <div className="grid gap-1.5 flex-1">
                                <Label className="text-xs text-muted-foreground font-normal">Min</Label>
                                <div className="relative">
                                    {options.prefix && (
                                        <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
                                            {options.prefix}
                                        </span>
                                    )}
                                    <Input
                                        autoFocus
                                        type="number"
                                        inputMode="decimal"
                                        step={options.step ?? 0.01}
                                        min={options.min}
                                        max={options.max}
                                        value={draft.min}
                                        onChange={(e) => setDraft(prev => ({...prev, min: e.target.value}))}
                                        onKeyDown={handleKeyDown}
                                        placeholder={options.min !== undefined ? String(options.min) : '0'}
                                        className={cn(options.prefix && "pl-7")}
                                    />
                                </div>
                            </div>
                            <span className="text-muted-foreground mt-8">–</span>
                            <div className="grid gap-1.5 flex-1">
                                <Label className="text-xs text-muted-foreground font-normal">Max</Label>
                                <div className="relative">
                                    {options.prefix && (
                                        <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
                                            {options.prefix}
                                        </span>
                                    )}
                                    <Input
                                        type="number"
                                        inputMode="decimal"
                                        step={options.step ?? 0.01}
                                        min={options.min}
                                        max={options.max}
                                        value={draft.max}
                                        onChange={(e) => setDraft(prev => ({...prev, max: e.target.value}))}
                                        onKeyDown={handleKeyDown}
                                        placeholder="No limit"
                                        className={cn(options.prefix && "pl-7")}
                                    />
                                </div>
                            </div>
                        </div>
                        {isInvalid && (
                            <p className="text-xs text-destructive">Min amount can&apos;t be greater than max.</p>
                        )}
                        <div className="flex items-center justify-between pt-1">
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={handleClear}
                                disabled={draft.min === '' && draft.max === '' && !hasCommittedValue}
                                className="text-muted-foreground"
                            >
                                Clear
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                onClick={handleApply}
                                disabled={isInvalid || (!isDirty && !hasCommittedValue)}
                            >
                                Apply
                            </Button>
                        </div>
                    </div>
                </PopoverContent>
            </Popover>
            {hasCommittedValue && (
                <Button
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
                    onClick={handleClear}
                >
                    <X className="h-4 w-4"/>
                </Button>
            )}
        </div>
    );
}
