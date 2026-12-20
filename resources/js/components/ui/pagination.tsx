import { Button } from "@/components/ui/button";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select";
import { router } from "@inertiajs/react";
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from "lucide-react";

interface PaginationProps {
    currentPage: number;
    lastPage: number;
    total: number;
    from: number;
    to: number;
    perPage?: number;
    pageName: string;
    /** Props to reload on page changes (for partial reloads) */
    only?: string[];
}

const DEFAULT_PER_PAGE_OPTIONS = [10, 15, 20, 25, 50, 100];

export function Pagination({
    currentPage,
    lastPage,
    total,
    from,
    to,
    perPage = 15,
    pageName = "page",
    only,
}: PaginationProps) {
    const getCurrentPerPage = () => {
        if (typeof window !== "undefined") {
            const url = new URL(window.location.href);
            const urlPerPage = url.searchParams.get("perPage") || url.searchParams.get("per_page");
            if (urlPerPage) return urlPerPage;
        }
        return String(perPage);
    };

    const currentPerPage = getCurrentPerPage();
    const perPageOptions = Array.from(
        new Set(
            [...DEFAULT_PER_PAGE_OPTIONS, perPage, Number(currentPerPage)].filter(
                (n) => Number.isFinite(n) && n > 0,
            ),
        ),
    ).sort((a, b) => a - b);

    const navigate = (page: number) => {
        const url = new URL(window.location.href);
        url.searchParams.set(pageName, page.toString());
        changePage(url);
    };

    function changePage(url: URL) {
        if (only) {
            router.get(url.pathname + url.search, {}, {
                preserveState: true,
                preserveScroll: true,
                only,
            });
        } else {
            router.get(url.pathname + url.search, {}, {
                preserveState: true,
                preserveScroll: true,
            });
        }
    }

    const changePerPage = (value: string) => {
        const url = new URL(window.location.href);
        url.searchParams.delete("per_page");
        url.searchParams.set("perPage", value);
        url.searchParams.set(pageName, "1");
        changePage(url);
    };

    return (
        <div className="flex flex-col md:flex-row md:items-center justify-between px-2 py-4 gap-4 border-t border-border">
            <div className="flex flex-col sm:flex-row sm:items-center space-y-2 sm:space-y-0 sm:space-x-4">
                <div className="flex items-center space-x-2">
                    <span className="text-sm text-muted-foreground">Items per page:</span>
                    <Select value={currentPerPage} onValueChange={changePerPage}>
                        <SelectTrigger className="w-20 h-9 bg-background">
                            <SelectValue placeholder={currentPerPage} />
                        </SelectTrigger>
                        <SelectContent>
                            {perPageOptions.map((opt) => (
                                <SelectItem key={opt} value={String(opt)}>
                                    {opt}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                </div>

                <p className="text-sm text-muted-foreground">
                    Showing <span className="font-medium text-foreground">{from}</span> to{" "}
                    <span className="font-medium text-foreground">{to}</span> of{" "}
                    <span className="font-medium text-foreground">{total}</span> results
                </p>
            </div>

            <div className="flex items-center space-x-2">
                <Button
                    variant="outline"
                    size="icon"
                    className="h-9 w-9 bg-background"
                    disabled={currentPage <= 1}
                    onClick={() => navigate(1)}
                    aria-label="First page"
                >
                    <ChevronsLeft className="h-4 w-4" />
                </Button>

                <Button
                    variant="outline"
                    size="icon"
                    className="h-9 w-9 bg-background"
                    disabled={currentPage <= 1}
                    onClick={() => navigate(currentPage - 1)}
                    aria-label="Previous page"
                >
                    <ChevronLeft className="h-4 w-4" />
                </Button>

                <span className="text-sm text-foreground mx-2">
                    Page <span className="font-medium">{currentPage}</span> of{" "}
                    <span className="font-medium">{lastPage}</span>
                </span>

                <Button
                    variant="outline"
                    size="icon"
                    className="h-9 w-9 bg-background"
                    disabled={currentPage >= lastPage}
                    onClick={() => navigate(currentPage + 1)}
                    aria-label="Next page"
                >
                    <ChevronRight className="h-4 w-4" />
                </Button>

                <Button
                    variant="outline"
                    size="icon"
                    className="h-9 w-9 bg-background"
                    disabled={currentPage >= lastPage}
                    onClick={() => navigate(lastPage)}
                    aria-label="Last page"
                >
                    <ChevronsRight className="h-4 w-4" />
                </Button>
            </div>
        </div>
    );
}
