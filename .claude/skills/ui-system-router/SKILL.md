---
name: ui-system-router
description: Cross-platform non-slop UI foundation router. Selects @base-ui/react, @heroui/react, custom primitives, SwiftUI, Jetpack Compose, Flutter ThemeExtension, or Tauri/Electron instead of defaulting to generic shadcn/v0 cards.
---

# Cross-Platform Custom UI System Router

Check `VARENA_UI_LIBRARY` in `.varena/.env` (`auto | base-ui | heroui | custom | shadcn`). Follow the **3-Layer Custom Component Pattern**: *Semantic Tokens (`docs/DESIGN.md`) -> Headless Behavior/A11y Primitive -> Branded Surface Component*.

## Platform & Library Selection Matrix
| Target | Preferred Foundation | When to Choose | Custom Component Rule |
| :--- | :--- | :--- | :--- |
| **Web / React / PWA (Bespoke)** | **`@base-ui/react`** + CSS Tokens + Tailwind v4 | Custom brand identity, editorial apps, non-generic SaaS | Wrap headless Base UI primitives (`Dialog`, `Menu`, `Popover`, `Tabs`) in `components/ui/` styled strictly via `tokens.css` & `data-state`. |
| **Web / React / PWA (Motion SaaS)** | **`@heroui/react`** (HeroUI) | Interactive consumer/SaaS dashboards needing spring motion | Override theme tokens in `tailwind.config` / `HeroUIProvider`; never ship default purple/blue templates. |
| **Web / Creative / Ultra-Light** | **Custom Semantic HTML + CSS Vars** | `< 20 MB` RAM tools, canvas apps, zero-build UIs | Build lightweight custom components with native `<dialog>`, `:focus-visible`, and `prefers-reduced-motion`. |
| **Web (Opt-In Only)** | `shadcn/ui` | Only when user explicitly asks for shadcn | Customize radius, surface contrast, and typography heavily so it never looks like default v0. |
| **iOS (Native)** | **SwiftUI** (`DesignTokens` struct) | Native Apple apps | Custom `ButtonStyle`, `ViewModifier` (`.surfaceCard()`, `.tactilePress()`), and `sensoryFeedback`. |
| **Android (Native)** | **Jetpack Compose** (`CompositionLocal`) | Native Android apps | Custom `LocalTokens` + `Modifier` extensions; ban default Material 3 purple templates. |
| **Cross-Platform Mobile** | **Flutter `ThemeExtension`** / RN `Unistyles` | Shared iOS + Android codebases | Shared `ui_kit/` package consuming only token extensions; zero hardcoded `Colors.blue`. |
| **Desktop** | **Tauri / Electron** + `@base-ui/react` | Local-first desktop apps | Native drag titlebars, `Cmd/Ctrl+K` command palettes, dense split-pane toolbars, OS theme sync. |
