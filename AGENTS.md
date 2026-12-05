# AGENTS.md

crm is a Weft app: Go serves the API (a `warp.App`, from `github.com/flakerimi/weft/warp`, with a list of modules) and the pages the build writes, in one binary. Weft 1.1.3 is unpacked in `.weft/`, which `weft` writes and you do not edit.
Go gets Warp from GitHub: `go.mod` requires `github.com/flakerimi/weft` at the tag of this app's Weft release, and `go.sum` holds its checksums; commit both, and move the version with `weft upgrade`, not by hand.

It is a CRM, made with `weft create --dashboard`: four resources as `weft scaffold` writes them, `companies`, `contacts` (each with an optional company), `deals` (a stage of lead, qualified, proposal, won or lost, with an optional company and contact) and `activities` (a note, call, email or meeting on an optional contact and deal). The front page draws the workspace sales overview (`web/components/DashboardScreen.vue`, `web/components/PipelineOverview.vue`) from `GET /api/deals/stats`, recent deals by stage and open follow-up activities, `/pipeline` is the deals as a stage board (`web/components/PipelineBoard.vue`), and record views link companies, contacts, deals and activities with inline activity logging (`web/components/LogActivityDialog.vue`). Every signed-in page is one island, its screen (`web/components/<Name>Screen.vue`), which draws `web/components/AppFrame.vue` (the Juniper sidebar, `WorkspaceSwitcher.vue`, search in `Launcher.vue`, `NotificationsMenu.vue`, `Help` and the account popover in `SessionBar.vue`) over `web/workspace.ts` (tab-scoped workspace selection, `setBase('/w/' + id)`, role checks and `useWorkspaceLive`), including `/members`, `/integrations`, `/notifications`, `/settings` and `/help`. `weft scaffold` does not do this: it writes a page with an island per table and no frame, so make a screen for each page it writes, put the table or view in it, and add the page to the sidebar and to `Launcher.vue`. See `docs/ui.md` for the workspace UI contract.

## Workspaces

Every record of the four resources belongs to one workspace, and each account has a role per workspace (viewer, member, administrator, owner); `docs/workspaces.md` is the contract and `app/workspaces` keeps it. People join a workspace by an invitation mailed as `/invitation#token=…` (7 days, once, revocable) and an owner hands the workspace on with a transfer. A request names its workspace with `/w/<id>` in front of `/api` or the header `X-Workspace`; the server never guesses one. A resource of a workspace embeds `workspaces.In`, lists its relations in a `Links` method, and registers with `workspaces.Resource`, never `data.Resource`, whose routes and live topics are app-wide. `weft scaffold` writes `data.Resource`: change what it writes. In the web, `AppFrame` opens the tab on a workspace (`web/workspace.ts`, which calls `setBase('/w/<id>')`) before it draws a page's content, and `useWorkspaceLive` takes the place of `useLive` and `DataTable`'s `live`.

## Commands

```sh
weft dev        # run the app, rebuilding pages and Go as you save
weft build      # build the pages, then the binary
weft gen        # write web/.weft-types/api.ts, the typed client, from the Go
weft scaffold product name:string:required price:float   # a resource: app/products/, its test, its pages
weft routes     # every route, with its module, name and permission
weft db         # show how the database differs from the app's records
weft upgrade    # move the app to the Weft version of the weft you run
weft catalog    # the components; weft catalog <Name> for one, --find <word> to search
weft check      # Weft's lint rules, the type check and go vet
go test ./...   # the Go tests; in a fresh clone, run weft unpack first
pnpm lint       # Weft's lint rules over web/; each finding names what to use instead
pnpm typecheck  # check the Vue files
pnpm test:web   # the web's own tests (node --test web/*.test.ts)
```

To add a resource (a model and its six routes), run `weft scaffold` with its name and typed fields (https://weft.base.al/docs/reference/scaffold); it writes the pages too (a `DataTable` and the record's page), or only the Go with `--api`. To add a route, add it in a module's `Register` with `warp.Get(app, "/path", fn)`; to add a module, make `app/<name>/` with a `Module()` and list it in `app/modules.go`. `weft dev` restarts the Go server when a `.go` file or `.env` changes.

The app keeps its records in SQLite (`data.Module()`, the file `DB_URL` names in `.env`), sends mail (`mail.Module()`, which prints each message to standard error until `MAIL=smtp`), keeps uploaded files on disk (`storage.Module()`, under `STORAGE_DIR`), emits events after commit (`events.Module()`) and streams them over server-sent events at `/api/live` (`live.Module()`), and signs people in (`auth.Module()`) with four roles, owner, administrator, member and viewer. The owner's email is `AUTH_OWNER_EMAIL` in `.env`. At its first start, while no user exists, the app makes the owner with `AUTH_OWNER_PASSWORD`, if `.env` has one (`weft create` writes one made for the app), and otherwise logs a one-time link, `/setup#token=…`, that sets the owner's password. Others come by invitation (`AUTH_REGISTRATION=invite`, the default), and every mailed link opens `/password#token=…`. `middleware.Module()` adds security headers, one log line per request, a request timeout and a rate limit on `/api`. `GET /api/hello` answers anyone.

Until the first `weft build`, `web/dist` holds only an empty marker (`weft create` writes it, `weft unpack` puts it back in a fresh clone), so Go commands work; a binary built from it refuses to start, saying the pages are not built.

## Layout

| Path | What it is |
| --- | --- |
| `main.go`, `dist.go`, `dist_dev.go` | The server. `main.go` makes the `warp.App` and serves it; `dist.go` embeds `web/dist`; with `-tags dev`, as `weft dev` builds it, `dist_dev.go` embeds nothing |
| `app/modules.go` | The one list of the app's modules: `middleware`, `data`, `mail`, `events`, `storage`, `auth`, `live`, `workspaces`, `companies`, `contacts`, `deals`, `activities` |
| `app/<name>/routes.go` | One module: its routes, under `/api` |
| `.env`, `.env.sample` | The settings: the port, the database, `AUTH_SECRET` and `AUTH_OWNER_EMAIL`, and the login's, mail's, middleware's, storage's and live's, commented with their defaults; `.env` is not committed, `.env.sample` is and says what each one is |
| `eslint.config.js`, `.mcp.json` | Weft's lint rules for your editor and `weft check`, and the MCP server (`weft mcp`) a client such as Claude Code starts |
| `data/` | The SQLite database and uploaded files, not committed |
| `web/pages/` | One page per `.vue` file; its path is the route. `login.vue` signs in, `setup.vue` sets the owner's password, `register.vue` and `forgot.vue` ask for a mailed link, `password.vue` sets a password from one, `account.vue` is the signed-in user's own, `users.vue` lists users and invitations |
| `web/components/` | Your components; an island is one used with `Island`, and the only thing that runs in the browser: a form, a menu, tabs, a dialog, an accordion, a table that edits or an `AppShell` drawn outside one does nothing when pressed. An island takes props, not slots, and may be a `@weft/ui` component itself (`<Island when="visible" :component="Faq" :props="{ items }" />`) |
| `web/styles/app.css` | The app's own look over Weft's components, in `--weft-*` tokens; `AppFrame` brings it to every signed-in page |
| `web/public/` | Files served as they are; `favicon.svg` is the icon in the browser's tab, yours to replace |
| `web/answers.ts` | `formProblem`, what a form shows for a failed call |
| `web/session-check.ts` | Fails `pnpm typecheck` when the generated `Me` stops fitting `@weft/ui`'s `SessionUser` |
| `web/.weft-types/api.ts` | The typed client `weft gen` writes; every call to the server goes through it |

## Rules

- Call the server only through `api` from `web/.weft-types/api.ts`; never write `fetch` or a URL under `/api`.
- Who is signed in is `useSession()` from `@weft/ui`; show an island only to some accounts with `<Guard perm="reports:read">`, and a button with `perm`. They hide and guard nothing: the route's `auth.Per` or `auth.Can` decides. In a signed-in page's `catch`, a 401 means the session ended: call `sessionEnded()` from `@weft/ui`, which sends the visitor to sign in.
- What opens, switches or sends when pressed works only in an `Island`.
- Use a Weft component wherever one exists: never write a raw `<button>`, `<input>`, `<select>` or `<dialog>`, and never hand-roll a menu, a popover or a date field.
- Before you write markup, run `weft catalog` for the list of components, then `weft catalog <Name>` for each one you use: its props, events, slots and an example; `weft catalog --find <word>` when you do not know the name. Never read `.weft/catalog/components.json` whole: it is too large.
- Lay pages out with `Page`, `Section`, `Stack` and `Grid`, not with custom CSS.
- Every component is `<script setup vapor lang="ts">`. Never use the Options API, `getCurrentInstance` or VNode render functions, nor another UI library.
- Weft components (`Page`, `Card`, `Button` and the rest) need no import in a `.vue` file. `useHead` is a function, so import it from `@weft/ui`.
- Styles use only `--weft-*` tokens, each with a fallback.
- Components adapt from inside; do not write a mobile variant of a component.
- Go: use the standard library and `github.com/flakerimi/weft/warp`; add a dependency only for what the standard library cannot do, such as a database driver.
- Do not edit `.weft/` or `web/.weft-types/`: `weft` writes them.

More for agents: https://weft.base.al/index.md and https://weft.base.al/llms.txt
