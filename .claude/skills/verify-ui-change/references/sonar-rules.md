# SonarCloud rules

Don't reintroduce these; a rule with a core ESLint equivalent is enabled in `eslint.config.mjs`.

- Regex: no nested or overlapping quantifiers (root `AGENTS.md`; S5852, S8786); prefer string methods and prove a rewrite matches the same groups. `\d`, not `[0-9]` or `[\d]` (S6353, S6397); `[cm]`, not `(c|m)` (S6035).
- `sort()`/`toSorted()` take a comparator (S2871): `localeCompare` for read text, `(a, b) => a - b` for numbers, `compareCodeUnits` for keys and equality checks and generated files (`localeCompare` equates some distinct strings).
- `Number.parseFloat`, `parseInt`, `isNaN` (S7773); `replaceAll` for literal global replaces (S7781).
- Inline `svg`: `aria-hidden` as decoration, else `role="img"` and `aria-label` (S1077).
- `Dockerfile`: `images-and-releases` → Images (S6505, S6504); nginx owns only paths it writes at runtime.
- A self-handling async helper returns `void` and ends in `.catch` (S9383); never `void somePromise` (S3735).
- No new `!important` (S9423): use an antd part's inline `style`, or a `#root`/`:root` selector. Only rules beating inline styles keep it (focus rings over `all: unset`, the `#root *` font, `.manifest-code`, sidebar-drag and theme-switch `transition: none`); an inline style they override is dead, delete it.
- Keyboard-reachable tooltip text is a `<button type="button">` with `TOOLTIP_TEXT_BUTTON` and `KEYBOARD_TOOLTIP_TRIGGER`, not a `tabIndex` span (S6845).
- No nested ternaries (S3358); one import per module (S3863); `Set` for membership lists (S7776); a named `renderX` const for JSX prop functions not named `render*` (`popupRender`, `optionRender`, `quickFilter`, `trigger`; S6478).
- Cognitive complexity: new or modified functions stay at 12 or less (Sonar flags 15, S3776; measure per Cognitive complexity below, no lint enforces it). Extract helpers, child components or a `let body`. Nesting at most five deep (S2004): store a component as `{ Controls }`, not via a `() => loaded` updater.
- Narrow `unknown` or objects before `String()` or templates (S6551); catch parameters are `error` or `err` (S7718).
- Modern idioms: `a?.b !== x` (S6582), `??` (S6606), `.at(-1)` (S7755), `Date.now()` (S7759), `.includes` (S7765), `.map(String)` (S7770), one multi-item `push` (S7778), default parameters (S7760), `Array.from(str, fn)` (S7747), `RegExp.exec()` (S6594), `String.raw` (S7780); no `?? {}` before a spread (S7744) or length check before `some`/`every` (S7745).
- No redundant union members (S6571), `?:` with `| undefined` (S4782) or single-child fragments (S6749); props `Readonly<…>` (S6759); `[x, setX]` pairs (S6754); `useReducer` forces re-renders.
- `while` for loops not testing a counter (S1994); no duplicate function bodies (S4144) or nested template literals (S4624); remove no-ops, never `void state` (S3735) or unread props (S6767).
- Keys use identity (id, offset), not the index (S6479).
- Native elements over ARIA roles (S6819, S6847, S6848): the panel frame is `<dialog open>` reset by `SLIDE_OUT.PANEL`; compare native looks in Chromium and Firefox. A click-stopping wrapper is `role="none"`; clickable rows holding controls follow `list-and-table-pages` → Clickable rows and cards.
- `await` in a loop only when steps depend on each other (S9382, the stream's reconnect backoff); else `Promise.all`.
