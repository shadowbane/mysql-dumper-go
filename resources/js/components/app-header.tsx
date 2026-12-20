import { Breadcrumbs } from '@/components/breadcrumbs';
import { DynamicIcon } from '@/components/dynamic-icon';
import { Icon } from '@/components/icon';
import { hasActiveDescendant } from '@/components/scripts/menu-utils';
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Button } from '@/components/ui/button';
import {
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
} from '@/components/ui/collapsible';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    NavigationMenu,
    NavigationMenuItem,
    NavigationMenuList,
    navigationMenuTriggerStyle,
} from '@/components/ui/navigation-menu';
import {
    Sheet,
    SheetContent,
    SheetHeader,
    SheetTitle,
    SheetTrigger,
} from '@/components/ui/sheet';
import { Skeleton } from '@/components/ui/skeleton';
import { UserMenuContent } from '@/components/user-menu-content';
import { useInitials } from '@/hooks/use-initials';
import { useSidebarMenu } from '@/hooks/use-sidebar-menu';
import { cn, isSameUrl } from '@/lib/utils';
import { dashboard } from '@/routes';
import { type BreadcrumbItem, type MenuItemData, type NavItem, type SharedData } from '@/types';
import { Link, usePage } from '@inertiajs/react';
import { ChevronDown, ChevronRight, LayoutGrid, Menu } from 'lucide-react';
import { useState } from 'react';
import AppLogoIcon from './app-logo-icon';

const mainNavItems: NavItem[] = [
    {
        title: 'Dashboard',
        href: dashboard(),
        icon: LayoutGrid,
    },
];

const activeItemStyles =
    'text-neutral-900 dark:bg-neutral-800 dark:text-neutral-100';

// Recursive component for rendering nested menu items in header dropdown
function HeaderMenuSubItem({ item, currentUrl, depth = 0 }: { item: MenuItemData; currentUrl: string; depth?: number }) {
    const hasChildren = item.children && item.children.length > 0;
    const isActive = item.link && item.link !== '#' ? currentUrl.startsWith(item.link) : false;
    const shouldBeOpen = hasActiveDescendant(item, currentUrl);
    const [isOpen, setIsOpen] = useState(shouldBeOpen);

    if (hasChildren) {
        return (
            <Collapsible defaultOpen={shouldBeOpen} onOpenChange={setIsOpen}>
                <CollapsibleTrigger className="flex w-full items-center justify-between rounded-sm px-3 py-2 text-sm hover:bg-accent">
                    <div className="flex items-center gap-2">
                        <DynamicIcon name={item.icon} className="size-4" />
                        <span>{item.name}</span>
                    </div>
                    <ChevronRight className={cn(
                        "size-4 transition-transform duration-200",
                        isOpen && "rotate-90"
                    )} />
                </CollapsibleTrigger>
                <CollapsibleContent>
                    <div className="ml-4 border-l pl-2">
                        {item.children.map((child) => (
                            <HeaderMenuSubItem key={child.id} item={child} currentUrl={currentUrl} depth={depth + 1} />
                        ))}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        );
    }

    return item.link && item.link !== '#' ? (
        <Link
            href={item.link}
            prefetch
            className={cn(
                'flex items-center gap-2 rounded-sm px-3 py-2 text-sm hover:bg-accent',
                isActive && 'bg-accent font-medium',
            )}
        >
            <DynamicIcon name={item.icon} className="size-4" />
            <span>{item.name}</span>
        </Link>
    ) : (
        <div className="flex items-center gap-2 px-3 py-2 text-sm text-muted-foreground">
            <DynamicIcon name={item.icon} className="size-4" />
            <span>{item.name}</span>
        </div>
    );
}

// Mobile menu item component with collapsible children
function MobileMenuItem({ item, currentUrl }: { item: MenuItemData; currentUrl: string }) {
    const hasChildren = item.children && item.children.length > 0;
    const isActive = item.link && item.link !== '#' ? currentUrl.startsWith(item.link) : false;
    const shouldBeOpen = hasActiveDescendant(item, currentUrl);
    const [isOpen, setIsOpen] = useState(shouldBeOpen);

    if (hasChildren) {
        return (
            <Collapsible defaultOpen={shouldBeOpen} onOpenChange={setIsOpen}>
                <CollapsibleTrigger className="flex w-full items-center justify-between font-medium">
                    <div className="flex items-center space-x-2">
                        <DynamicIcon name={item.icon} className="h-5 w-5" />
                        <span>{item.name}</span>
                    </div>
                    <ChevronRight className={cn(
                        "h-4 w-4 transition-transform duration-200",
                        isOpen && "rotate-90"
                    )} />
                </CollapsibleTrigger>
                <CollapsibleContent>
                    <div className="mt-2 ml-6 space-y-2 border-l pl-3">
                        {item.children.map((child) => (
                            <MobileMenuItem key={child.id} item={child} currentUrl={currentUrl} />
                        ))}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        );
    }

    return item.link && item.link !== '#' ? (
        <Link
            href={item.link}
            prefetch
            className={cn(
                'flex items-center space-x-2 font-medium',
                isActive && 'text-primary',
            )}
        >
            <DynamicIcon name={item.icon} className="h-5 w-5" />
            <span>{item.name}</span>
        </Link>
    ) : (
        <div className="flex items-center space-x-2 text-muted-foreground">
            <DynamicIcon name={item.icon} className="h-5 w-5" />
            <span>{item.name}</span>
        </div>
    );
}

interface AppHeaderProps {
    breadcrumbs?: BreadcrumbItem[];
}

export function AppHeader({ breadcrumbs = [] }: AppHeaderProps) {
    const page = usePage<SharedData>();
    const { auth } = page.props;
    const getInitials = useInitials();
    const { menuItems, isLoading } = useSidebarMenu();

    return (
        <>
            <div className="border-b border-sidebar-border/80">
                <div className="mx-auto flex h-16 items-center px-4 md:max-w-7xl">
                    {/* Mobile Menu */}
                    <div className="lg:hidden">
                        <Sheet>
                            <SheetTrigger asChild>
                                <Button
                                    variant="ghost"
                                    size="icon"
                                    className="mr-2 h-8.5 w-8.5"
                                >
                                    <Menu className="h-5 w-5" />
                                </Button>
                            </SheetTrigger>
                            <SheetContent
                                side="left"
                                className="flex h-full w-64 flex-col items-stretch justify-between bg-sidebar"
                            >
                                <SheetTitle className="sr-only">
                                    Navigation Menu
                                </SheetTitle>
                                <SheetHeader className="flex justify-start text-left">
                                    <AppLogoIcon className="h-6 w-6 fill-current text-black dark:text-white" />
                                </SheetHeader>
                                <div className="flex h-full flex-1 flex-col space-y-4 overflow-y-auto p-4">
                                    <div className="flex h-full flex-col justify-between text-sm">
                                        <div className="flex flex-col space-y-4">
                                            {/* Static Nav Items */}
                                            {mainNavItems.map((item) => (
                                                <Link
                                                    key={item.title}
                                                    href={item.href}
                                                    className="flex items-center space-x-2 font-medium"
                                                >
                                                    {item.icon && (
                                                        <Icon
                                                            iconNode={item.icon}
                                                            className="h-5 w-5"
                                                        />
                                                    )}
                                                    <span>{item.title}</span>
                                                </Link>
                                            ))}

                                            {/* Dynamic Menu Items */}
                                            {isLoading ? (
                                                <div className="space-y-3 pt-4 border-t">
                                                    <Skeleton className="h-5 w-32" />
                                                    <Skeleton className="h-5 w-28" />
                                                    <Skeleton className="h-5 w-24" />
                                                </div>
                                            ) : (
                                                menuItems && menuItems.length > 0 && (
                                                    <div className="pt-4 border-t space-y-2">
                                                        {menuItems.map((item) => (
                                                            <MobileMenuItem
                                                                key={item.id}
                                                                item={item}
                                                                currentUrl={page.url}
                                                            />
                                                        ))}
                                                    </div>
                                                )
                                            )}
                                        </div>
                                    </div>
                                </div>
                            </SheetContent>
                        </Sheet>
                    </div>

                    <Link
                        href={dashboard()}
                        prefetch
                        aria-label={page.props.name}
                        title={page.props.name}
                        className="flex shrink-0 items-center"
                    >
                        <AppLogoIcon className="size-8 shrink-0 rounded-lg shadow-xs" />
                    </Link>

                    {/* Desktop Navigation */}
                    <div className="ml-6 hidden h-full items-center space-x-6 lg:flex">
                        <NavigationMenu className="flex h-full items-stretch">
                            <NavigationMenuList className="flex h-full items-stretch space-x-2">
                                {mainNavItems.map((item, index) => (
                                    <NavigationMenuItem
                                        key={index}
                                        className="relative flex h-full items-center"
                                    >
                                        <Link
                                            href={item.href}
                                            className={cn(
                                                navigationMenuTriggerStyle(),
                                                isSameUrl(
                                                    page.url,
                                                    item.href,
                                                ) && activeItemStyles,
                                                'h-9 cursor-pointer px-3',
                                            )}
                                        >
                                            {item.icon && (
                                                <Icon
                                                    iconNode={item.icon}
                                                    className="mr-2 h-4 w-4"
                                                />
                                            )}
                                            {item.title}
                                        </Link>
                                        {isSameUrl(page.url, item.href) && (
                                            <div className="absolute bottom-0 left-0 h-0.5 w-full translate-y-px bg-black dark:bg-white"></div>
                                        )}
                                    </NavigationMenuItem>
                                ))}

                                {/* Dynamic Menu Items */}
                                {isLoading ? (
                                    <NavigationMenuItem className="flex items-center">
                                        <Skeleton className="h-9 w-20" />
                                    </NavigationMenuItem>
                                ) : (
                                    menuItems?.map((item) => {
                                        const hasChildren = item.children && item.children.length > 0;
                                        const isActive = item.link && item.link !== '#' ? page.url.startsWith(item.link) : false;
                                        const hasActiveChild = hasActiveDescendant(item, page.url);

                                        // If item has children, render as dropdown menu
                                        if (hasChildren) {
                                            return (
                                                <div key={item.id} className="relative flex h-full items-center">
                                                    <DropdownMenu>
                                                        <DropdownMenuTrigger
                                                            className={cn(
                                                                navigationMenuTriggerStyle(),
                                                                'h-9 px-3',
                                                                hasActiveChild && activeItemStyles,
                                                            )}
                                                        >
                                                            <DynamicIcon name={item.icon} className="mr-2 size-4" />
                                                            {item.name}
                                                            <ChevronDown className="ml-1 size-3" />
                                                        </DropdownMenuTrigger>
                                                        <DropdownMenuContent align="start" className="w-56">
                                                            {item.children.map((child) => (
                                                                <HeaderMenuSubItem
                                                                    key={child.id}
                                                                    item={child}
                                                                    currentUrl={page.url}
                                                                />
                                                            ))}
                                                        </DropdownMenuContent>
                                                    </DropdownMenu>
                                                    {hasActiveChild && (
                                                        <div className="absolute bottom-0 left-0 h-0.5 w-full translate-y-px bg-black dark:bg-white"></div>
                                                    )}
                                                </div>
                                            );
                                        }

                                        // If item has no children, render as direct link
                                        return (
                                            <NavigationMenuItem
                                                key={item.id}
                                                className="relative flex h-full items-center"
                                            >
                                                {item.link && item.link !== '#' ? (
                                                    <Link
                                                        href={item.link}
                                                        prefetch
                                                        className={cn(
                                                            navigationMenuTriggerStyle(),
                                                            isActive && activeItemStyles,
                                                            'h-9 cursor-pointer px-3',
                                                        )}
                                                    >
                                                        <DynamicIcon name={item.icon} className="mr-2 size-4" />
                                                        {item.name}
                                                    </Link>
                                                ) : (
                                                    <span className={cn(navigationMenuTriggerStyle(), 'h-9 px-3')}>
                                                        <DynamicIcon name={item.icon} className="mr-2 size-4" />
                                                        {item.name}
                                                    </span>
                                                )}
                                                {isActive && (
                                                    <div className="absolute bottom-0 left-0 h-0.5 w-full translate-y-px bg-black dark:bg-white"></div>
                                                )}
                                            </NavigationMenuItem>
                                        );
                                    })
                                )}
                            </NavigationMenuList>
                        </NavigationMenu>
                    </div>

                    <div className="ml-auto flex items-center space-x-2">
                        <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                                <Button
                                    variant="ghost"
                                    className="size-10 rounded-full p-1"
                                >
                                    <Avatar className="size-8 overflow-hidden rounded-full">
                                        <AvatarImage
                                            src={auth.user.avatar}
                                            alt={auth.user.name}
                                        />
                                        <AvatarFallback className="rounded-lg bg-neutral-200 text-black dark:bg-neutral-700 dark:text-white">
                                            {getInitials(auth.user.name)}
                                        </AvatarFallback>
                                    </Avatar>
                                </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent className="w-56" align="end">
                                <UserMenuContent user={auth.user} />
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </div>
                </div>
            </div>
            {breadcrumbs.length > 1 && (
                <div className="flex w-full border-b border-sidebar-border/70">
                    <div className="mx-auto flex h-12 w-full items-center justify-start px-4 text-neutral-500 md:max-w-7xl">
                        <Breadcrumbs breadcrumbs={breadcrumbs} />
                    </div>
                </div>
            )}
        </>
    );
}
