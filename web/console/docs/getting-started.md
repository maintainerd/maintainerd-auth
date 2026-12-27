# Getting started

How to work on the admin console. It lives in `web/console` of the
[maintainerd-auth](https://github.com/maintainerd/maintainerd-auth) repository, next to the server and
the hosted sign-in app. To just use it, run the [quick start](../../../examples/quickstart/README.md).

## Set up

You need **Node.js 22**. Clone the repository as described in the
[main guide](../../../docs/contributing/getting-started.md#get-the-code), then install both web apps at once:

```bash
cd web
npm ci
```

## Run it

| To | Do |
|---|---|
| Edit with live reload, sign-in included | Use the `maintainerd-dev/` Docker Compose environment: it runs the server, both dev servers and nginx |
| Start only this dev server | Start the [quick start](../../../examples/quickstart/README.md) as the backend, then `npm run dev` in `web/console`: http://localhost:5173 |
| See the app inside the real server | `cd web/e2e && npm run stack:build`, then run the browser tests ([web/e2e](../../e2e/README.md)) |

The dev server forwards `/api` to `console-api.auth.maintainerd.local` (the control plane) and
`/public-api` to `identity-api.auth.maintainerd.local` (the public API), as nginx names them.

Signing in goes through the registered `https://…auth.maintainerd.local` hostnames, so on
`localhost` you only reach pages that need no session. If your server is elsewhere, change the
`target` in `vite.config.ts`.

## Scripts

Run these in `web/console`:

```bash
npm run dev        # dev server with live reload
npm run lint       # ESLint, and knip for unused code
npm test           # unit tests (Vitest)
npm run test:cov   # the same with coverage, as CI runs it
npm run build      # type-check, then build into dist/
```

## Project structure

```
src/
├── main.tsx           # Entry point
├── App.tsx            # Providers
├── app/               # Boot queries and the route table
├── pages/             # One folder per route group
├── components/        # Components of this app
├── hooks/             # TanStack Query hooks over the services
├── services/api/      # Typed API calls, one folder per resource
├── lib/, utils/       # Helpers without React
├── i18n/              # All visible text
└── test/              # Test setup and helpers
```

Buttons, inputs and other basics come from `@maintainerd/maintainerd-ui`; code both apps share is in
`web/platform`. [Architecture](architecture.md) explains the layers.

## Before you open a pull request

Run `npm run lint`, `npm test` and `npm run build`, add screenshots for visible changes, and follow
[CONTRIBUTING.md](../../../CONTRIBUTING.md).
