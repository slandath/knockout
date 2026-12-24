# Knockout — Design Language (Primer CSS)

> House rules, file template, and project layout contract: [ORGANIZATION.md](/Users/tomslanda/Projects/ORGANIZATION.md)

Primer CSS ([pinned build](https://unpkg.com/@primer/css@22.3.3/dist/primer.css), loaded in
`resources/views/layout.html`) is the design language. Prefer its components over
hand-written CSS: `Box`/`Box-header`/`Box-body` for sections, `btn`/`btn-primary`/
`btn-danger` for buttons, `form-control`/`form-select` for inputs, `flash` for banners.

- New hand-written CSS in `resources/css/app.css` is limited to what Primer cannot do:
  the bracket renderer (fixed card geometry, pseudo-element connectors), the native
  `<details>` disclosure wiring, and `.pill` status tags. Keep those blocks commented
  with their rationale.
- Primer v22 gotchas, verified against the pinned build: theme attributes are required
  on `<html>` (`data-color-mode="light" data-light-theme="light" data-dark-theme="dark"`)
  or component colors silently do not apply; colored `Label`s were removed upstream, so
  status tags use the local `.pill` class instead.
- Icons: inline Octicon SVGs (Primer-native, no JS) for new work; the Material Symbols
  `.icon` font remains only on pre-existing buttons until migrated.
- Navigation: every page renders the same navbar (brand + hamburger). The hamburger
  toggles a right-side off-canvas panel via a pure-CSS checkbox hack (`#nav-toggle`);
  all nav links (tournaments, admin dashboard, sign in/out) live in the panel, never
  in the header.
- Button colors are intentional: save/approve actions are green (`btn-primary`),
  cancel/delete are red (`btn-danger`), and login/logout/page-navigation buttons are
  neutral (plain `btn`, never green or red). Unclassed `<button>` elements fall back
  to the neutral base style — green and red must always be an explicit choice.
