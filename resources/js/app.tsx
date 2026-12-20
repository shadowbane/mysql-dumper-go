import '../css/app.css';

import { createInertiaApp } from '@inertiajs/react';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { Toaster } from './components/ui/sonner';
import { initializeTheme } from './hooks/use-appearance';

const appName = import.meta.env.VITE_APP_NAME || 'MySQL Dumper';

const pages = import.meta.glob('./pages/**/*.tsx');

createInertiaApp({
    title: (title) => (title ? `${title} - ${appName}` : appName),
    resolve: (name) => {
        const loader = pages[`./pages/${name}.tsx`];
        if (!loader) {
            throw new Error(`Inertia page not found: ./pages/${name}.tsx`);
        }
        return loader() as Promise<never>;
    },
    setup({ el, App, props }) {
        initializeTheme();
        createRoot(el).render(
            <StrictMode>
                <App {...props} />
                <Toaster
                    expand={true}
                    position="bottom-right"
                    toastOptions={{
                        classNames: {
                            description: '!text-gray-400 !dark:text-gray-300',
                        },
                    }}
                />
            </StrictMode>,
        );
    },
    progress: {
        color: '#4B5563',
    },
});
