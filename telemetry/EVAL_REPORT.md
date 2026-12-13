# Evaluation & QA Report (`EVAL_REPORT.md`)

> **Phase 5 (`evaluation`):** Alpha QA (`Vicky`), Live GUI Beta QA (`Sarth`), Security Audit (`Shardy`)
> **Date:** 2026-12-12 | **Target:** `http://localhost:3000` (Production Vite PWA build)

---

## 1. Alpha QA (`Vicky`) — Build, Manifest & SW
- `tsc -b && vite build`: **PASS** (0 TypeScript errors, 1690 modules)
- `dist/manifest.webmanifest`: **PASS** (`CONNECT — Field Ticket`, `display: standalone`, 3 icons: `192x192` PNG, `512x512` PNG, `icon.svg`)
- `dist/sw.js` (`vite-plugin-pwa` Workbox): **PASS** (`33` precached entries, `2224.34 KiB`)

## 2. Live GUI Black-Box E2E (`Sarth`) — Playwright (MS Edge Headless)
- **Desktop Viewport (`1440x900`):** Ink Wash landing, kinetic `CONNECT`, QR launch card (`Scan to launch on phone`), `by > rit` link — **PASS (0 console/page errors)**
- **Mobile Viewport (`390x844`):**
  - First-time welcome landing (`Create My Field Ticket` CTA, no QR launch card) — **PASS**
  - Clean onboarding form -> IndexedDB profile save -> Field Ticket QR Pass — **PASS**
  - `Radar` tab (`Interest Radar`) — **PASS**
  - `Graph` tab (Full-screen Canvas) — **PASS**
  - `Events` tab (`Upcoming | Past` Luma timeline) — **PASS**
- **Recordings:** `.varena/recordings/qa-*.png` (6 screenshots captured, 0 errors)
- **Android USB Device (`SM_A236E` / `RZCW11Y4VGW`):** Verified live via `adb reverse tcp:3000 tcp:3000` on `http://localhost:3000`; captured [android-device-live.png](file:///D:/dev/etc/connect/.varena/recordings/android-device-live.png) — Ink Wash backdrop, floating `CONNECT · Field Ticket` pill, `Instrument Serif` hero, 4 feature pills, `Create My Field Ticket` button, and monospace `by > rit` footer all render cleanly.
