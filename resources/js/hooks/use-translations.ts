import en from '@/lang/en';
import id from '@/lang/id';
import { type SharedData } from '@/types';
import { usePage } from '@inertiajs/react';

type Dictionary = Record<string, string>;

const dictionaries: Record<string, Record<string, Dictionary>> = {
    en,
    id,
};

type TranslationValues = Record<string, string | number>;

export function useTranslations() {
    const { props } = usePage<SharedData>();
    const locale = props.locale === 'id' ? 'id' : 'en';
    const dictionary = dictionaries[locale];

    const t = (key: string, values: TranslationValues = {}) => {
        const [namespace, dictionaryKey] = key.includes('.')
            ? key.split('.', 2)
            : ['common', key];
        const template =
            dictionary[namespace]?.[dictionaryKey] ??
            dictionaries.en[namespace]?.[dictionaryKey] ??
            key;

        return Object.entries(values).reduce(
            (translation, [name, value]) =>
                translation.replace(`:${name}`, String(value)),
            template,
        );
    };

    return { locale, t };
}
