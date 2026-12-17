# Frontend

This project uses Angular 22 and the [Angular CLI](https://github.com/angular/angular-cli).

## Development server

To start a local development server, run:

```bash
ng serve
```

Once the server is running, open your browser and navigate to `http://localhost:4200/`. The application will automatically reload whenever you modify any of the source files.

## Code scaffolding

Angular CLI includes powerful code scaffolding tools. To generate a new component, run:

```bash
ng generate component component-name
```

For a complete list of available schematics (such as `components`, `directives`, or `pipes`), run:

```bash
ng generate --help
```

## Building

To build the project run:

```bash
ng build
```

This will compile your project and store the build artifacts in the `dist/` directory. By default, the production build optimizes your application for performance and speed.

## Running unit tests

Unit tests run with Vitest in browser mode through Angular's `@angular/build:unit-test` builder. The Playwright browser provider uses a Chromium-based browser resolved from `CHROME_BIN` (the verification script auto-detects Brave/Chromium when it is unset):

```bash
CHROME_BIN=/usr/bin/brave npx ng test --watch=false
```

To run the suite with coverage and enforce the thresholds configured in `angular.json`:

```bash
CHROME_BIN=/usr/bin/brave npm run test:coverage
```

## Linting

Run `npm run lint` to lint the source with oxlint (`oxlint src`).

## Additional Resources

For more information on using the Angular CLI, including detailed command references, visit the [Angular CLI Overview and Command Reference](https://angular.dev/tools/cli) page.
