import { DynamicIcon } from '@/components/dynamic-icon';
import {
    hasActiveDescendant,
    translateMenu,
} from '@/components/scripts/menu-utils';
import {
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
} from '@/components/ui/collapsible';
import {
    SidebarGroup,
    SidebarGroupLabel,
    SidebarMenu,
    SidebarMenuButton,
    SidebarMenuItem,
    SidebarMenuSub,
    SidebarMenuSubButton,
    SidebarMenuSubItem,
} from '@/components/ui/sidebar';
import { Skeleton } from '@/components/ui/skeleton';
import { useTranslations } from '@/hooks/use-translations';
import { cn } from '@/lib/utils';
import { type MenuItemData } from '@/types';
import { Link, usePage } from '@inertiajs/react';
import { ChevronRight } from 'lucide-react';
import { useState } from 'react';

interface NavMainDynamicProps {
    items: MenuItemData[];
    isLoading?: boolean;
}

// Recursive component for rendering nested menu items
function NavMenuSubItem({
    item,
    currentUrl,
}: {
    item: MenuItemData;
    currentUrl: string;
}) {
    const { t } = useTranslations();
    const hasChildren = item.children && item.children.length > 0;
    const isActive =
        item.link && item.link !== '#'
            ? currentUrl.startsWith(item.link)
            : false;
    const shouldBeOpen = hasActiveDescendant(item, currentUrl);
    const [isOpen, setIsOpen] = useState(shouldBeOpen);

    if (hasChildren) {
        return (
            <SidebarMenuSubItem>
                <Collapsible
                    asChild
                    defaultOpen={shouldBeOpen}
                    onOpenChange={setIsOpen}
                >
                    <div>
                        <CollapsibleTrigger asChild>
                            <SidebarMenuSubButton className="cursor-pointer">
                                <DynamicIcon name={item.icon} />
                                <span>
                                    {translateMenu(item.name, t, item.link)}
                                </span>
                                <ChevronRight
                                    className={cn(
                                        'ml-auto transition-transform duration-200',
                                        isOpen && 'rotate-90',
                                    )}
                                />
                            </SidebarMenuSubButton>
                        </CollapsibleTrigger>
                        <CollapsibleContent>
                            <SidebarMenuSub>
                                {item.children.map((child) => (
                                    <NavMenuSubItem
                                        key={child.id}
                                        item={child}
                                        currentUrl={currentUrl}
                                    />
                                ))}
                            </SidebarMenuSub>
                        </CollapsibleContent>
                    </div>
                </Collapsible>
            </SidebarMenuSubItem>
        );
    }

    return (
        <SidebarMenuSubItem>
            {item.link && item.link !== '#' ? (
                <SidebarMenuSubButton asChild isActive={isActive}>
                    <Link href={item.link} prefetch>
                        <DynamicIcon name={item.icon} />
                        <span>{translateMenu(item.name, t, item.link)}</span>
                    </Link>
                </SidebarMenuSubButton>
            ) : (
                <SidebarMenuSubButton>
                    <DynamicIcon name={item.icon} />
                    <span>{translateMenu(item.name, t, item.link)}</span>
                </SidebarMenuSubButton>
            )}
        </SidebarMenuSubItem>
    );
}

function NavMenuItem({ item }: { item: MenuItemData }) {
    const { t } = useTranslations();
    const page = usePage();
    const currentUrl = page.url;
    const hasChildren = item.children && item.children.length > 0;
    const isActive =
        item.link && item.link !== '#'
            ? currentUrl.startsWith(item.link)
            : false;
    const shouldBeOpen = hasActiveDescendant(item, currentUrl);
    const [isOpen, setIsOpen] = useState(shouldBeOpen);

    if (hasChildren) {
        return (
            <Collapsible
                asChild
                defaultOpen={shouldBeOpen}
                onOpenChange={setIsOpen}
            >
                <SidebarMenuItem>
                    <CollapsibleTrigger asChild>
                        <SidebarMenuButton
                            tooltip={translateMenu(item.name, t, item.link)}
                        >
                            <DynamicIcon name={item.icon} />
                            <span>
                                {translateMenu(item.name, t, item.link)}
                            </span>
                            <ChevronRight
                                className={cn(
                                    'ml-auto transition-transform duration-200',
                                    isOpen && 'rotate-90',
                                )}
                            />
                        </SidebarMenuButton>
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                        <SidebarMenuSub>
                            {item.children.map((child) => (
                                <NavMenuSubItem
                                    key={child.id}
                                    item={child}
                                    currentUrl={currentUrl}
                                />
                            ))}
                        </SidebarMenuSub>
                    </CollapsibleContent>
                </SidebarMenuItem>
            </Collapsible>
        );
    }

    return (
        <SidebarMenuItem>
            {item.link && item.link !== '#' ? (
                <SidebarMenuButton
                    asChild
                    isActive={isActive}
                    tooltip={translateMenu(item.name, t, item.link)}
                >
                    <Link href={item.link} prefetch>
                        <DynamicIcon name={item.icon} />
                        <span>{translateMenu(item.name, t, item.link)}</span>
                    </Link>
                </SidebarMenuButton>
            ) : (
                <SidebarMenuButton
                    tooltip={translateMenu(item.name, t, item.link)}
                >
                    <DynamicIcon name={item.icon} />
                    <span>{translateMenu(item.name, t, item.link)}</span>
                </SidebarMenuButton>
            )}
        </SidebarMenuItem>
    );
}

function NavMenuSkeleton() {
    return (
        <SidebarMenu>
            {[1, 2, 3, 4].map((i) => (
                <SidebarMenuItem key={i}>
                    <SidebarMenuButton>
                        <Skeleton className="size-4 rounded" />
                        <Skeleton className="h-4 w-24" />
                    </SidebarMenuButton>
                </SidebarMenuItem>
            ))}
        </SidebarMenu>
    );
}

export function NavMainDynamic({
    items,
    isLoading = false,
}: NavMainDynamicProps) {
    const { t } = useTranslations();
    if (isLoading) {
        return (
            <SidebarGroup className="px-2 py-0">
                <SidebarGroupLabel>
                    <Skeleton className="h-3 w-16" />
                </SidebarGroupLabel>
                <NavMenuSkeleton />
            </SidebarGroup>
        );
    }

    if (!items || items.length === 0) {
        return null;
    }

    // Group items by their grouping field
    const groupedItems = items.reduce(
        (acc, item) => {
            const group = item.grouping || 'Menu';
            if (!acc[group]) {
                acc[group] = [];
            }
            acc[group].push(item);
            return acc;
        },
        {} as Record<string, MenuItemData[]>,
    );

    return (
        <>
            {Object.entries(groupedItems).map(([groupName, groupItems]) => (
                <SidebarGroup key={groupName} className="px-2 py-0">
                    <SidebarGroupLabel>
                        {translateMenu(groupName, t)}
                    </SidebarGroupLabel>
                    <SidebarMenu>
                        {groupItems.map((item) => (
                            <NavMenuItem key={item.id} item={item} />
                        ))}
                    </SidebarMenu>
                </SidebarGroup>
            ))}
        </>
    );
}
