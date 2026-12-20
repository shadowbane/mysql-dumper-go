import { ColumnDef } from "@tanstack/react-table";
import { format } from "date-fns";
import { Badge } from "@/components/ui/badge";
import { DataTableColumnHeader } from "@/components/ui/data-table-column-header";
import { cn } from "@/lib/utils";
import {
    BadgeColumnConfig,
    BadgeVariant,
    BooleanColumnConfig,
    ColorColumnConfig,
    ColumnConfig,
    CurrencyColumnConfig,
    CustomColumnConfig,
    DateColumnConfig,
    DateTimeColumnConfig,
    NumberColumnConfig,
    SelectFromArrayColumnConfig,
    TextColumnConfig,
} from "./types";
import { formatCurrency } from "@/components/helpers";
import { ReactNode } from "react";

type DateValue = string | number | Date;

function isValidDateValue(value: unknown): value is DateValue {
    return (
        typeof value === "string" ||
        typeof value === "number" ||
        value instanceof Date
    );
}

const DATE_PART = /^(\d{4})-(\d{2})-(\d{2})/;
const CALENDAR_DATE = /^(\d{4})-(\d{2})-(\d{2})(?:$|T00:00:00(?:\.0+)?(?:Z|\+00:00)$)/;

const SUCCESS_BADGE_CLASSES =
    "border-green-200 bg-green-100 text-green-800 hover:bg-green-100/80 dark:border-green-800 dark:bg-green-950/20 dark:text-green-300";

function dateColumnValue(value: DateValue, dateOnly: boolean | undefined): Date {
    if (typeof value === "string" && dateOnly !== false) {
        const match = (dateOnly ? DATE_PART : CALENDAR_DATE).exec(value.trim());
        if (match) {
            return new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
        }
    }
    return new Date(value);
}

function viewerTimezoneLabel(value: DateValue): string {
    return new Date(value).toLocaleTimeString("en-US", { timeZoneName: "short" }).split(" ")[2] ?? "";
}

function isValidIndexKey(value: unknown): value is string | number {
    return typeof value === "string" || typeof value === "number";
}

export function createDynamicColumns<T extends object>(
    configs: ColumnConfig[],
): ColumnDef<T>[] {
    return configs.map((config): ColumnDef<T> => {
        const baseColumn: Partial<ColumnDef<T>> = {
            accessorKey: config.name as keyof T & string,
            meta: { label: config.label, hideOnMobile: config.hideOnMobile ?? false },
            header: ({ column }) => (
                <div className={config.headerClassName}>
                    <DataTableColumnHeader column={column} title={config.label} />
                </div>
            ),
            enableSorting: config.sortable ?? false,
        };

        switch (config.type) {
            case "date":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const dateConfig = config as DateColumnConfig;
                        if (dateConfig.transform) {
                            return dateConfig.transform(value, row.original);
                        }
                        if (!value || !isValidDateValue(value)) return null;
                        return format(
                            dateColumnValue(value, dateConfig.dateOnly),
                            dateConfig.format || "MMM d, yyyy",
                        );
                    },
                };

            case "datetime":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        if (!value) return null;
                        const dateTimeConfig = config as DateTimeColumnConfig;
                        if (dateTimeConfig.transform) {
                            return dateTimeConfig.transform(value, row.original);
                        }
                        if (!isValidDateValue(value)) return null;
                        const formatted = format(
                            dateColumnValue(value, false),
                            dateTimeConfig.format || "MMM d, yyyy HH:mm",
                        );
                        return dateTimeConfig.showTimeZone
                            ? `${formatted} ${viewerTimezoneLabel(value)}`
                            : formatted;
                    },
                };

            case "number":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const numberConfig = config as NumberColumnConfig;
                        if (numberConfig.transform) {
                            return (
                                <div className={cn("font-mono", config.className)}>
                                    {numberConfig.transform(value, row.original)}
                                </div>
                            );
                        }
                        const { prefix, suffix, decimals } = numberConfig;
                        const formattedValue = Number(value).toLocaleString(undefined, {
                            minimumFractionDigits: 0,
                            maximumFractionDigits: decimals,
                        });
                        return (
                            <div className={cn("font-mono", config.className)}>
                                {prefix}
                                {formattedValue}
                                {suffix}
                            </div>
                        );
                    },
                };

            case "currency":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    header: ({ column }) => (
                        <div className="text-right">
                            <DataTableColumnHeader column={column} title={config.label} />
                        </div>
                    ),
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const currencyConfig = config as CurrencyColumnConfig;
                        if (currencyConfig.transform) {
                            return (
                                <div className={cn("text-right font-mono", config.className)}>
                                    {currencyConfig.transform(value, row.original)}
                                </div>
                            );
                        }
                        const { currencyCode, currencyField, showCurrencyCode } = currencyConfig;
                        const originalData = row.original as Record<string, unknown>;
                        const actualCurrencyCode = currencyField
                            ? String(originalData[currencyField] ?? "USD")
                            : currencyCode || "USD";
                        return (
                            <div className={cn("text-right font-mono", config.className)}>
                                {formatCurrency(Number(value), actualCurrencyCode, showCurrencyCode)}
                            </div>
                        );
                    },
                };

            case "badge":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const badgeConfig = config as BadgeColumnConfig;
                        const { variant, transform, transformVariant } = badgeConfig;
                        const displayValue = transform
                            ? transform(value, row.original)
                            : String(value ?? "");
                        const badgeVariant: BadgeVariant | undefined = transformVariant
                            ? transformVariant(value, row.original)
                            : variant;
                        if (!displayValue) return null;
                        const resolvedVariant = badgeVariant || "secondary";
                        const isSuccess = resolvedVariant === "success";
                        return (
                            <Badge
                                variant={isSuccess ? "outline" : resolvedVariant}
                                className={cn(isSuccess && SUCCESS_BADGE_CLASSES, config.className)}
                            >
                                {displayValue}
                            </Badge>
                        );
                    },
                };

            case "boolean":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const booleanConfig = config as BooleanColumnConfig;
                        if (booleanConfig.transform) {
                            const transformedValue = booleanConfig.transform(value, row.original);
                            return transformedValue
                                ? booleanConfig.trueLabel || "Yes"
                                : booleanConfig.falseLabel || "No";
                        }
                        const { trueLabel, falseLabel } = booleanConfig;
                        return value ? trueLabel || "Yes" : falseLabel || "No";
                    },
                };

            case "color":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const colorConfig = config as ColorColumnConfig;
                        const { showColorValue = true, swatchSize = "md", transform } = colorConfig;
                        const displayValue = transform
                            ? transform(value, row.original)
                            : String(value ?? "");
                        const swatchSizes = { sm: "w-3 h-3", md: "w-4 h-4", lg: "w-5 h-5" };
                        return (
                            <div className={cn("flex items-center", config.className)}>
                                <div
                                    className={cn(swatchSizes[swatchSize], "rounded-full mr-2")}
                                    style={{ backgroundColor: displayValue }}
                                />
                                {showColorValue && displayValue}
                            </div>
                        );
                    },
                };

            case "select":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        let value = row.getValue(config.name);
                        const selectConfig = config as SelectFromArrayColumnConfig;
                        const { options, transform } = selectConfig;
                        if (transform) {
                            const transformedValue = transform(value, row.original);
                            if (!isValidIndexKey(transformedValue) || !options.data[transformedValue]) {
                                return String(transformedValue);
                            }
                            value = transformedValue;
                        }
                        if (value === null || value === undefined) return "-";
                        if (!isValidIndexKey(value)) return String(value);
                        const option = options.data[value];
                        if (!option) return String(value);
                        if (options.displayCallback) {
                            return options.displayCallback(option, row.original);
                        }
                        if (options.displayTemplate) {
                            return options.displayTemplate.replace(/{(\w+)}/g, (match, field: string) => {
                                const optionRecord = option as Record<string, unknown>;
                                return String(optionRecord[field] ?? match);
                            });
                        }
                        if (options.displayField) {
                            const optionRecord = option as Record<string, unknown>;
                            return String(optionRecord[options.displayField] ?? "");
                        }
                        return String(option);
                    },
                };

            case "custom":
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const customConfig = config as CustomColumnConfig;
                        return (
                            <div className={config.className}>
                                {customConfig.transform(value, row.original) as ReactNode}
                            </div>
                        );
                    },
                };

            case "text":
            default:
                return {
                    ...baseColumn,
                    accessorKey: config.name as keyof T & string,
                    cell: ({ row }) => {
                        const value = row.getValue(config.name);
                        const textConfig = config as TextColumnConfig;
                        const { prefix, suffix, limit, transform, transformEmpty } = textConfig;
                        let displayValue =
                            value === null || value === undefined ? "-" : String(value);
                        if (transform && (value !== null || transformEmpty)) {
                            displayValue = transform(value, row.original);
                        }
                        if (limit && displayValue.length > limit) {
                            displayValue = `${displayValue.substring(0, limit)}...`;
                        }
                        return (
                            <div className={config.className}>
                                {prefix}
                                {displayValue}
                                {suffix}
                            </div>
                        );
                    },
                };
        }
    });
}
