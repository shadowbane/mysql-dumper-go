import { Card, CardContent } from '@/components/ui/card';
import { useTranslations } from '@/hooks/use-translations';
import { type Quote } from '@/types/dashboard';

interface WelcomeCardProps {
    userName: string;
    quote: Quote;
}

export function WelcomeCard({ userName, quote }: WelcomeCardProps) {
    const { t } = useTranslations();

    return (
        <Card>
            <CardContent className="pt-0">
                <h2 className="text-xl font-semibold">
                    {t('greeting', { name: userName })}
                </h2>
                <p className="mt-2 text-muted-foreground italic">
                    {quote.message}
                    {quote.author && (
                        <span className="not-italic"> - {quote.author}</span>
                    )}
                </p>
            </CardContent>
        </Card>
    );
}
