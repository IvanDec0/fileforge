import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';
import {
  RouteReuseStrategy,
  provideRouter,
  withRouterConfig,
} from '@angular/router';
import { provideHttpClient, withXhr } from '@angular/common/http';

import { routes } from './app.routes';
import { ReloadRouteReuseStrategy } from './app-route-reuse.strategy';
import { I18nService } from './services/i18n.service';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes, withRouterConfig({ onSameUrlNavigation: 'reload' })),
    { provide: RouteReuseStrategy, useClass: ReloadRouteReuseStrategy },
    provideHttpClient(withXhr()),
    provideAppInitializer(() => {
      const i18n = inject(I18nService);
      if (i18n.locale() === 'es') {
        return i18n.ensureSpanishLoaded();
      }

      void i18n.ensureSpanishLoaded();
      return;
    }),
  ],
};
