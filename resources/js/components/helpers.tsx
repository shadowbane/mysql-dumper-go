export function formatCurrency(
    amount: number,
    currency: string | null = 'IDR',
    showCurrency: boolean = false,
    isAbsolute: boolean = false
): string {
    // ToDO: Get separators and decimal settings from company settings
    const thousandsSeparator = ','
    const decimalSeparator = '.';
    const useDecimal = true;
    const decimalPrecision = 2;

    // If decimals are disabled, round the amount to integer
    const roundedAmount = useDecimal ? amount : Math.round(amount);

    if (isAbsolute) {
        amount = Math.abs(roundedAmount);
    } else {
        amount = roundedAmount;
    }

    // Check if amount is negative
    let isNegative = false;
    if (amount < 0) {
        isNegative = true;
        amount = Math.abs(amount);
    }

    // IMPORTANT CHANGE: Always use consistent decimal places for chart tooltips
    // Remove the isWholeNumber check for consistent decimal places in tooltips
    const config = {
        style: "decimal",
        currency: currency,
        minimumFractionDigits: useDecimal ? decimalPrecision : 0,
        maximumFractionDigits: useDecimal ? decimalPrecision : 0,
        useGrouping: true, // Enable thousand separators
    } as Intl.NumberFormatOptions;

    if (showCurrency) {
        config.style = "currency";
    }

    // Format the number using Intl.NumberFormat
    const formatted = new Intl.NumberFormat(getLang(), config).format(amount);

    // Get the default separators
    const defaultThousandsSeparator = Intl.NumberFormat(getLang()).format(1000).charAt(1);
    const defaultDecimalSeparator = Intl.NumberFormat(getLang()).format(1.1).substring(1, 2);

    // Check which separators need to be replaced
    const needsThousandsReplacement = thousandsSeparator !== defaultThousandsSeparator;
    const needsDecimalReplacement = decimalSeparator !== defaultDecimalSeparator;

    // If no replacements needed, return as-is
    if (!needsThousandsReplacement && !needsDecimalReplacement) {
        return (isNegative ? "(" : "")
            + formatted
            + (isNegative ? ")" : "");
    }

    let result = formatted;

    // Handle replacements safely to avoid conflicts
    if (needsThousandsReplacement && needsDecimalReplacement) {
        // Both need replacement - use temporary placeholders to avoid conflicts
        const tempThousandsPlaceholder = '§THOUSANDS§';
        const tempDecimalPlaceholder = '§DECIMAL§';

        result = result
            .replace(new RegExp('\\' + defaultThousandsSeparator, 'g'), tempThousandsPlaceholder)
            .replace(defaultDecimalSeparator, tempDecimalPlaceholder)
            .replace(new RegExp(tempThousandsPlaceholder, 'g'), thousandsSeparator)
            .replace(tempDecimalPlaceholder, decimalSeparator);
    } else if (needsThousandsReplacement) {
        // Only thousands separator needs replacement
        result = result.replace(new RegExp('\\' + defaultThousandsSeparator, 'g'), thousandsSeparator);
    } else if (needsDecimalReplacement) {
        // Only decimal separator needs replacement
        result = result.replace(defaultDecimalSeparator, decimalSeparator);
    }

    return (isNegative ? "(" : "")
        + result
        + (isNegative ? ")" : "");
}

// Get navigator lang
function getLang() {
    if (navigator.languages !== undefined)
        return navigator.languages[0];
    return navigator.language;
}
