---
name: ui-data-and-state
description: Use when UI code in `ui/src` fetches, polls, streams or saves data, handles the session or permissions, navigates, or shows a loading, empty, failed, forbidden or gone state.
---

# UI data, session and page states

Paths relative to `ui/`.

## Loading, empty and failed states

- Loaders: `FullPageLoader` (pages), `ListLoader` (lists), `FancySpinner` elsewhere, never antd `Spin` or `LoadingOutlined`. Consecutive loaders look identical: no nested route `Suspense`, nothing during rehydration (`PersistGate loading={null}`), and a details page shows `FullPageLoader minHeight={HEADER_LAYOUT.MIN_HEIGHT}` until its record is known.
- A list page picks its state from the slice's `loaded` flag (passed to `PageLayout`), never `loading`; a page-sized empty state also sets `fullPageLoading`.
- A failed load renders `DataViewError`, never a card or a toast. Connectivity failures all show `CONNECTIVITY_CONSTANTS.UNREACHABLE`; `ListToolbar`'s `unreachable` disables its actions.
- Check "feature off" before "no data yet". A value missing for a known reason names it ("No pull seen"), never a bare dash.
- A resource is gone only on `error.normalized.isNotFound`, never any rejection.
- Custom failure text still shows the server's reason for an unmapped refusal (`serverMessage`).
- A fetching effect cancels on cleanup (`canceled` flag), then sets no state and toasts nothing.

## Fetching, polling and streams

- Pollers use `pollWhileVisible` in their effect, one per source (other consumers share its data). A state-dependent rate gets its own effect (`useApplicationDetails`); an unchanged answer keeps the old state object (`useDiscoveryStatus`).
- Server-sent events use `keepEventStream`, never `EventSource` or a URL token; 401 or 403 raises `SESSION_CHECK_EVENT`. Streams close while hidden (a port-forward puts every API on one origin, and browsers allow 6 HTTP/1.1 connections per origin), reconnect as the refetch, and poll while down (`useNotifications`); insights streams stay open.

## Session, permissions and saves

- The session is auth's HttpOnly cookie; no JS touches a token. Requests use `src/api/client/instances.ts`; a raw `fetch` adds `credentials: 'include'`, plus `X-Requested-With` for a change. Signed in = `isSignedIn`; this device's session = `GET auth/sessions/self`. Only auth can clear the cookie, so logout clears local state only once auth answers; a failed one keeps the user signed in and shows a retry error.
- Permission checks (`usePermission`, `PermissionGate`) use the last known permissions, never `permissions.loading`; `ProtectedRoute` holds gated routes until `ready`. A refetch after an access change that reads as denied swaps the route for `NoPermissionCard`, unmounting the page and any open panel.
- A PATCH sends only changed fields, never a spread stored record (`{ ...user.status, phase }`): the exporter refuses service-only fields.
- Repeatable saves of one record run serially and store every answer for rollback (`useSaveThemePreference`).
- People show as usernames (`useUsernamesByIds`, `ActorDisplay`); raw ids only in a hover `title`.

## Navigation

- Clear a one-shot `navigate` state after reading it: `navigate(location, { replace: true, state: null })`.
- `AuthLayout` uses `useOutlet()`: `<Outlet/>` renders the incoming page inside the exiting card mid-animation.
- The rendered settings nav is `SettingsMenuItems.tsx`, not `SETTINGS_CONSTANTS.SECTIONS`.
