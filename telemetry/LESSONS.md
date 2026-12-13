# Lessons Learned (`LESSONS.md`)

> **Format Standard (User Rule 2026-12-12):** Every lesson entry MUST include: **Edited By (Agent Name & Role)**, **Problem**, **Step-by-Step Actions (with exact tool/code details)**, **Final Outcome**, and **What We Learned**.

---

## Lesson 1: Stitch Canvas Organization & Modify-In-Place (`edit_screens`)
- **Edited By:** Isha (`Product Designer - UI/UX`), reviewed by Rit (`CEO & Orchestrator`)
- **Date:** 2026-12-12
- **Problem:**
  1. Calling `generate_screen_from_text` when asked to tweak an existing screen spawned duplicate, unaligned screens below the main row on the Stitch canvas instead of modifying the existing layout.
  2. The initial Events screen (`8173aaca0dc54ded9d198adfb1ce23da`) was card-boxed instead of a full-screen Luma-style vertical timeline.
- **Step-by-Step Actions:**
  1. Inspected Stitch MCP schemas (`edit_screens.json`, `delete_project.json`) to confirm in-place editing parameters (`projectId`, `selectedScreenIds`, `prompt`).
  2. Called `edit_screens` on `projectId: "8457927226119560322"` with `selectedScreenIds: ["8173aaca0dc54ded9d198adfb1ce23da"]` to redesign the Events screen into a full-screen `#F7F4EE` Warm Paper dashed vertical timeline (`Upcoming | Past`, `+ Add / Luma`, icons-only 4-tab bottom bar).
  3. Extracted the updated screen ID (`add683a8c93e49098d18e23b13c2c9e9`) and downloaded `projects/8457927226119560322/files/2a7ae92d8601499d9601add0a5185a9c` via `download_file` to `.varena/inspirations/concepts/07-field-ticket-events.png`.
  4. Updated `docs/DESIGN.md` with the new screen ID and ran `varena scrub` (`0` personal names in `docs/*.md`).
- **Final Outcome:**
  - Full-screen Luma-style Events Timeline (`07-field-ticket-events.png`) matching the Field Ticket Warm Paper & Ink theme, with `docs/DESIGN.md` and `docs/SPEC.md` synced.
- **What We Learned:**
  1. **Always use `edit_screens`** with the exact `selectedScreenIds` when modifying an existing screen—never `generate_screen_from_text` for tweaks.
  2. **Always organize Stitch canvases** cleanly by flow/platform (e.g., Mobile App Flow in one row, Desktop in another row, Experiments in a dedicated center cluster) with zero clutter.

---

## Lesson 2: Plan Exact Stitch Requirements Upfront (Avoid Unrequested Screen Nodes)
- **Edited By:** Isha (`Product Designer - UI/UX`), reviewed by Rit (`CEO & Orchestrator`)
- **Date:** 2026-12-12
- **Problem:** Stitch MCP has no `delete_screen` or canvas X/Y positioning API, and `edit_screens` creates a new output node on the canvas. Generating unrequested variations or iterating mid-flight leaves unwanted screens on the Stitch web canvas.
- **Step-by-Step Actions:**
  1. Inspected `update_screen.json` and `edit_screens.json` schemas in `C:\Users\RITESH\.gemini\antigravity-cli\mcp\stitch\`.
  2. Confirmed `update_screen` only updates `htmlCodeBase64` / `screenshotBase64`, not canvas coordinates, and no `delete_screen` endpoint exists.
  3. Added a mandatory pre-Stitch planning rule in `vdocs/LESSONS.md`.
- **Final Outcome:** Documented strict pre-Stitch checklist for all future design phases.
- **What We Learned:**
  1. Lock every layout & navigation detail (icons-only vs labeled nav, full-screen vs card, conditional hardware controls, exact screen list) **before** calling Stitch MCP.
  2. Generate **only** the screens explicitly required by the user—zero speculative extras.

---

## Lesson 3: Delegate All Assets, Logos & Background Media to Sumedh (`media-sumedh`)
- **Edited By:** Rit (`CEO & Orchestrator`) & Sumedh (`Media, Assets & Document Specialist`)
- **Date:** 2026-12-12
- **Problem:** Background extraction, resolution checks, SVG/WebP optimization, and asset styling were handled across Design/Frontend instead of routing directly to **Sumedh** (`media-sumedh`), who owns media, assets, logos, and document creation.
- **Step-by-Step Actions:**
  1. Provisioned `sumedh` from the vault via `varena hire sumedh`.
  2. Kept all 4 original extracted textures (`bg-indigo-check.jpg`, `bg-stipple-nebula.jpg`, `bg-aurora-grain.jpg`, `bg-ascii-glow.jpg`) and converted them to `.webp` (`orig-*.webp`) in `public/backgrounds/` using `ffmpeg -c:v libwebp -q:v 88`.
  3. Preserved the 4 procedural vector `.svg`s and 3 high-res generated `.webp`s in `src/lib/prefs.ts` (`BACKGROUND_PRESETS`).
- **Final Outcome:** Full 12-preset background library (4 original `.webp` + 4 crisp `.svg` + 3 high-res `.webp` + `Paper Vector`) plus custom WebP upload.
- **What We Learned:** Always delegate **all** asset discovery, logo design, background generation/conversion (`.webp`/`.svg`), and media styling to **Sumedh (`media-sumedh`)**.

---

## Lesson 4: Clean First-Time Onboarding Flow (Zero Fake Pre-Filled Data & Zero Clutter)
- **Edited By:** Ayush (`Web Frontend Engineer`) & Susu (`Product Manager`), reviewed by Rit (`CEO`)
- **Date:** 2026-12-12
- **Problem:** `src/lib/seed.ts` pre-populated IndexedDB with hardcoded sample profile, events, and connections on first open, skipping the real first-time user onboarding flow; later onboarding iterations also included wordy instructional copy (`"Step 1 of 2"`, `"Stored locally in your browser..."`, `"Step 2: Connect this card to an Event"`).
- **Step-by-Step Actions:**
  1. Emptied `ensureInitialData()` in `src/lib/seed.ts` so first-time users start with a completely clean IndexedDB.
  2. Created `src/components/OnboardingTicketCard.tsx` so first-time users enter their Name, What They Build, Portfolio URL, Interests, and Socials before their Field Ticket card appears.
  3. Wired `!profile` -> `<OnboardingTicketCard />` and `!hasProfile` first-time landing gate in `src/App.tsx` and `src/components/DesktopMobileShell.tsx` (hiding top-bar notifications/customize icons during setup via `isSetup` in `src/components/TopNavbar.tsx`).
  4. Stripped instructional subtitles and removed the `"Step 2: Connect this card to an Event"` banner from `src/components/FieldTicketPass.tsx`.
- **Final Outcome:** Clean, clutter-free first-time flow: **1) One-time concise welcome (`!hasProfile`) -> 2) Fill Your Info -> 3) Show Field Ticket Card -> 4) Link Event via Top Navbar / Events Tab**.
- **What We Learned:** Never pre-fill a zero-signup local-first app with fake data, never show the welcome landing again once a profile exists, and strip instructional prose from setup screens.

---

## Lesson 5: HR (`hr-disha`) Skill Provisioning + Roundtable Alignment Before Execution
- **Edited By:** Disha (`HR & Talent Provisioner`) & Rit (`CEO & Orchestrator`)
- **Date:** 2026-12-12
- **Problem:** External skills (such as `elayadesign/ai-design-skills`) were installed mid-implementation without running a quick Roundtable alignment first, resulting in extra toggles, missing kinetic logo animation, and incomplete application of the installed skill's conversion/layout rules.
- **Step-by-Step Actions:**
  1. Provisioned `elayadesign/ai-design-skills` (`landing-page-design`, `figma-designer`) via `npx skills add https://github.com/elayadesign/ai-design-skills.git --skill '*' -y`.
  2. Read `.agents/skills/landing-page-design/SKILL.md` (Part A conversion structure & Part B typography/spacing/motion).
  3. Convened a focused Roundtable sync (`Rit`, `Disha`, `Isha`, `Ayush`) in `vdocs/ROUNDTABLE_LOG.md` before editing `src/components/DesktopMobileShell.tsx`.
  4. Removed the desktop background toggle, locked `Ink Wash` (`bg-ink-landscape.webp`), added `<KineticText text="CONNECT" effect="kinetic" />` to the floating pill header, and added the 3-step How It Works + nested-radius outcome cards.
- **Final Outcome:** Clean, cohesive Field Ticket Desktop Landing + QR launch card with zero conflicting toggles and full `landing-page-design` compliance.
- **What We Learned:** Whenever a new skill or requirement is introduced, **Disha** must provision and verify it first, followed by a brief **Roundtable alignment** so Design & Frontend execute the exact spec in one clean pass.

---

## Lesson 6: Capability-Gated Web Hardware (`Web NFC` / `Web Bluetooth`) & Radar Noise Removal
- **Edited By:** Harsh (`Deep Research & Strategy`), Prash (`Tech Lead / Architect`), Isha (`Product Designer`)
- **Date:** 2026-12-12
- **Problem:** Users expect Apple NameDrop / SHAREit-style QR + NFC + Bluetooth proximity radar in a PWA, but Web NFC (`NDEFReader`) only works on Android Chrome and Web Bluetooth (`navigator.bluetooth`) is central-only (browsers cannot broadcast BLE beacons; iOS Safari supports neither). Showing dead hardware buttons or `"No matching peers..."` text degrades trust.
- **Step-by-Step Actions:**
  1. Audited MDN & Can I Use browser support in Phase 1 (`vdocs/REFERENCES.md`).
  2. Implemented universal bidirectional QR (`encodeDropPayload` / `decodeDropInput` with `lz-string` + `zod` URL sanitization in `src/lib/validation.ts`) plus `jsqr` camera/paste scanner (`src/components/QrScannerModal.tsx`).
  3. Gated NFC in `src/components/FieldTicketPass.tsx` behind `'NDEFReader' in window` so unsupported devices show **Scan QR** only.
  4. Built Interest Radar (`src/components/InterestRadarView.tsx` + `src/lib/radar.ts`) using `BroadcastChannel` + `countSharedInterests`, and removed empty-state helper strings (`"No matching peers on Radar..."`).
- **Final Outcome:** Cross-platform QR + conditional Android NFC + clean Interest Radar with zero broken hardware buttons or noisy empty states.
- **What We Learned:** Verify web hardware APIs before promising cross-OS parity, hide unsupported hardware controls completely, and keep Radar empty states silent and clean.

---

## Lesson 7: Plan B Micro-Serverless Helper for Luma CORS Without a User Database
- **Edited By:** Prash (`Tech Lead / Architect`) & Chetas (`Backend Engineer`)
- **Date:** 2026-12-12
- **Problem:** Luma's official API requires Luma Plus ($59/mo, breaking the `$0–$20/mo` `mvp` cap), while pure client `fetch("https://lu.ma/...")` fails due to browser CORS. At the same time, user data must remain 100% local-first with zero user database.
- **Step-by-Step Actions:**
  1. Kept all user profiles, events, connections, and custom backgrounds in local IndexedDB (`ConnectDatabase` in `src/db/database.ts`) + client `.ics` import (`parseIcsText` in `src/lib/validation.ts`).
  2. Implemented `api/luma.ts` (`fetchLumaMetadata`, `validateLumaUrl`, `parseLumaHtml`) and wired it into `vite.config.ts` dev middleware (`/api/luma`) with strict HTTPS `lu.ma`/`luma.com` SSRF allowlisting, manual redirect checks, 5s timeout, and 1MB cap.
- **Final Outcome:** Zero-database `$0/mo` architecture supporting 1-paste Luma metadata sync, `.ics` upload, and 5-second manual fallback.
- **What We Learned:** A 100% local-first app can still use one stateless, SSRF-hardened edge parser strictly for third-party CORS metadata without introducing accounts or a server database.

---

## Lesson 8: Layout Discipline, Card Perforation Clipping, Shared Tactile Motion & Signature Credit
- **Edited By:** Isha (`Product Designer`) & Ayush (`Web Frontend Engineer`)
- **Date:** 2026-12-12
- **Problem:**
  1. Initial Graph and Events views were card-boxed instead of full-screen, bottom nav had text labels, and Wrapped was a top-level tab instead of unlocking inside Past Events.
  2. Desktop view initially rendered a 390×844 phone simulator frame, scrolled vertically, leaked `.ticket-perforation` side-notch circles inside a `p-6` card without `overflow-hidden`, and rendered verbose textbook copy.
  3. Card tilt and pill CTA styles were duplicated across components without mobile accelerometer support.
- **Step-by-Step Actions:**
  1. Converted `src/components/BottomNav.tsx` to 4 icons only (`Pass | Radar | Graph | Events`).
  2. Built full-screen `src/components/NetworkGraphView.tsx` (Excalidraw dot-grid + `d3-force` zoom-dependent semantic density) and full-screen Luma-style `src/components/EventsTimelineView.tsx` -> `src/components/EventWrappedView.tsx` (actual connections list, `View in Graph`, `.vcf` export, 1080×1920 PNG export).
  3. Rebuilt `src/components/DesktopMobileShell.tsx` into a single-screen (`h-dvh overflow-hidden`) Ink Wash landing (`bg-ink-landscape.webp`) with a 3D-tilting QR launch card (clean `border-t border-dashed` + `overflow-hidden`), concise mobile first-time welcome, and simple monospace `by > rit` link (`https://riteshgharat.github.io`).
  4. Extracted `src/components/ui/TicketButton.tsx` (shared pill + arrow badge CTA across all primary flows) and `src/lib/useCardTilt.ts` (`deviceorientation` ±5° gyro tilt + pointer hover tilt + `prefers-reduced-motion`).
  5. Locked `backgroundPreset: 'ink-landscape'` as default in `src/lib/prefs.ts` and kept fixed non-stretching SVG/WebP layers in `src/components/FixedBackdrop.tsx`.
- **Final Outcome:** Cohesive, zero-scroll desktop + minimal mobile Field Ticket experience verified at `0` console/page errors.
- **What We Learned:** Clip card effects cleanly with `overflow-hidden`, never let landing pages turn into textbook walls of copy, extract shared button/motion primitives early, and match background aspect ratios with `position: fixed` `object-cover` SVG/WebP assets.

---

## Lesson 9: Android PWA Installability, Adaptive Icon Safe Zone, ADB & Optics Verification
- **Edited By:** Vicky (`Alpha QA`), Sarth (`Beta QA`), Sumedh (`Media & Assets`)
- **Date:** 2026-12-12
- **Problem:**
  1. Vite dev mode disables SW registration; `beforeinstallprompt` can fire before child views mount; initial PNG icons filled 62–70% of the canvas and clipped under Android's circle/squircle launcher masks.
  2. `optics-framework 1.11.7` was installed on the system, yet `optics doctor` reported missing `playwright`/`appium` engines in its `uv` venv and no `config.yaml`, causing QA to bypass Optics initially.
- **Step-by-Step Actions:**
  1. Added module-level `beforeinstallprompt` capture in `src/lib/usePwaInstall.ts` and surfaced `Install App` on both `DesktopMobileShell.tsx` and `FieldTicketPass.tsx`.
  2. Built `dist/` with `vite-plugin-pwa` (`dist/sw.js`, `dist/manifest.webmanifest`), served via `npx vite preview --port 3000 --host`, forwarded via `adb reverse tcp:3000 tcp:3000` to Samsung `SM_A236E` (`RZCW11Y4VGW`), and captured live screenshots in `.varena/recordings/`.
  3. Resized the Field Ticket QR emblem in `public/icon.svg`, `public/pwa-192x192.png`, and `public/pwa-512x512.png` to the inner `46% × 52%` Android safe zone and verified HTTP `200` on `manifest.webmanifest`, both PNGs, and `sw.js` plus `0` Playwright console/page errors.
  4. Ran `optics doctor` (`5 ok, 18 warning(s), 0 failure(s)`) and surfaced exact missing engine dependencies (`optics setup --install playwright`) to the user.
- **Final Outcome:** Production PWA installable over Android USB port forwarding with a centered safe-zone icon, verified E2E on desktop, mobile viewport, and real Samsung `SM_A236E`.
- **What We Learned:** Always test PWA installability on a production `vite preview` build via `adb reverse`, capture `beforeinstallprompt` at module load, keep maskable icons inside the ~50% center safe zone, and run `<tool> doctor` upfront whenever a QA framework like Optics is present.
