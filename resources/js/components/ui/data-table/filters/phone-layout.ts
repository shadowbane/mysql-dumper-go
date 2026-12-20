/**
 * How a table's filters sit on a phone. Each filter's fixed width (180px and
 * up) fits only one to a row there, so a filter takes half the row instead and
 * its trigger fills that half; the `!` beats the trigger's inline width.
 */

/** A filter's wrapper on a phone: half the row, beside the next filter. */
export const PHONE_HALF_ROW = "max-sm:w-[calc(50%-0.25rem)]";

/** A filter's wrapper on a phone when it needs the whole row, as a date range does. */
export const PHONE_FULL_ROW = "max-sm:w-full";

/** A filter's trigger on a phone: whatever its wrapper leaves beside the clear button. */
export const PHONE_FILL_TRIGGER = "max-sm:!w-auto max-sm:!min-w-0 max-sm:!max-w-none max-sm:flex-1";
