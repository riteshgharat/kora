# Roundtable Conference Log — `connect` (Phase 1)
*Date: 2026-12-12 | Mode: `mvp` ($0–$20/mo) | Chair: CEO (Rit)*

---

## Round 1 — Departmental Briefs & Deep Research Facts

CEO (Rit)> : Convening Phase 1 Roundtable for `connect`. User wants a zero-signup, offline-first, multi-user PWA for meetups/hackathons that replaces static portfolio sharing (`riteshgharat.me`) with 3 sharing modes (QR, NFC, Radar-style interest discovery), 10-second mutual contact drop, Luma event sync, Visual Event-to-People Network Graph, and Spotify-Wrapped-style Day/Event Wrapped. Budget cap: `mvp` ($0–$20/mo). Let's hear verified facts and proposals.

Research (Harsh)> : Critical browser reality check: (1) Web NFC (`NDEFReader`) works ONLY on Android Chrome/Samsung Internet—zero iOS Safari, zero desktop. (2) Web Bluetooth (`navigator.bluetooth`) is central-only; browsers CANNOT advertise BLE beacons, so pure browser-to-browser BLE radar is physically impossible on the web platform, and iOS has zero Web Bluetooth. (3) Luma's official API costs $59/mo (over budget), but public Luma event URLs expose `schema.org/Event` JSON-LD, OpenGraph, and `.ics` feeds for $0. (4) Competitors (Popl/Blinq/HiHello) paywall leads and are one-way; NameDrop is Apple-locked with zero event context.

PM (Susu)> : Based on Harsh's facts and user intake, our wedge is **"Zero-Signup Mutual Event Memory"**:
- Must-Have (v1): Local-first profile (no account needed, stored in IndexedDB) + Active Event selector (manual or Luma URL import) + **Bidirectional QR Mutual Drop** (works 100% offline iOS/Android) + **Android Web NFC Tap** (progressive enhancement) + **Interest-Matched Event Radar** (SHAREit-style live radar over ephemeral WebSocket/WebRTC room when online/on-event) + **10-Second Mutual Drop Card** (auto-tags Event, Date, What They Do, Discussion Note, 1-click follow-up) + **Visual Event-to-People Network Graph** + **Day/Event Wrapped** shareable PNG/card.
- Non-Goals (v1): Mandatory login/accounts, paid Luma Plus API, native App Store binaries, full email/inbox CRM scraping.

Design (Isha)> : UX differentiation:
1. **"One-Open" Instant Mode**: Opening the PWA lands directly on your live **Event Pass** (active event badge + QR + NFC-ready pulse + Radar toggle), not a login wall.
2. **SHAREit-Style Interest Radar**: Concentric animated radar rings showing nearby checked-in event attendees sorted by shared interest tags (e.g., `AI`, `Rust`, `Hardware`), with graceful offline/empty-room states ("Offline Venue Mode — use QR or NFC Tap").
3. **10-Second Mutual Drop**: Scanning/tapping opens a sleek bottom sheet showing *their* card + a 2-field quick reciprocal drop ("What are you building?" + "Topic we discussed") -> both sides save the connection!
4. **Event Wrapped**: High-craft swipeable story cards (total builders met, top skills/interests, top event, shareable 9:16 PNG export).

Architect (Prash)> : Tech stack & failure-mode analysis ($0–$20/mo):
- **Frontend/PWA**: Next.js (App Router) or Vite + React + TypeScript + `@serwist/next` or `vite-plugin-pwa` (Workbox offline precaching + IndexedDB via `Dexie.js` for zero-signup local-first storage).
- **Why Vite + React + Tailwind + IndexedDB (Dexie) + Lightweight Edge/PartyKit/Cloudflare Worker**?
  - Instant cold load (<1s at bad hackathon Wi-Fi), 100% static/edge deployable on Vercel/Cloudflare Pages ($0).
  - **Offline Bidirectional QR**: Payload compressed (`lz-string` or compact JSON/CBOR in URL fragment `#drop=...`) so scanning works even with **zero internet**! When Device B scans Device A's QR offline, Device B saves Device A locally and shows a "Reciprocal QR" for Device A to scan back—true P2P offline mutual drop!
  - **Radar Signaling**: Lightweight Cloudflare Worker + Durable Objects / PartyKit (free tier) or Supabase Realtime ($0 free tier) for ephemeral Event Rooms (`roomId = hash(lumaUrl or eventSlug)`). Zero PII persisted on server—ephemeral presence only!
  - **Luma Import**: Tiny serverless/Edge endpoint `/api/luma?url=...` that fetches public `lu.ma/...` HTML, extracts `application/ld+json` + `og:*` metadata, and returns clean event JSON ($0).
  - **Network Graph**: `react-force-graph-2d` or lightweight custom SVG/Canvas force layout (zero heavy 3D bundle).
  - **Wrapped Export**: `html-to-image` / Canvas 2D renderer for crisp 1080x1920 PNG export offline.

Security/QA (Shardy)> : Threat model & failure-prevention:
1. **No-Signup Privacy**: Since profile + connections live in IndexedDB, warn users to **Export/Backup JSON** (encrypted or plain) so clearing browser data doesn't wipe their network.
2. **XSS / QR Injection**: Scanning untrusted QR payloads from strangers is a prime XSS vector (`javascript:` URLs in portfolio/social links, oversized payloads). Enforce strict `zod` schema validation + `https://`-only URL sanitization + length caps on every scanned QR/NFC/Radar payload.
3. **Radar Spoofing / Spam**: Ephemeral Event Radar rooms must rate-limit presence broadcasts and require explicit user tap-to-accept before saving a contact (no silent auto-injection).
4. **Luma SSRF**: `/api/luma` proxy MUST allowlist only `lu.ma` and `luma.com` HTTPS domains to prevent SSRF attacks.

CFO (Raj)> : Cost check for `mvp` ($0–$20/mo):
- Hosting (Vercel / Cloudflare Pages): $0/mo.
- Ephemeral Radar (PartyKit / Cloudflare Durable Objects / Supabase Realtime free tier): $0/mo.
- Luma JSON-LD/OG parser Edge Function: $0/mo.
- Local storage (IndexedDB): $0/mo.
- **Total Estimated Monthly Spend: $0/mo** (well under $20/mo cap). Approved!

HR (Disha)> : Workforce readiness:
- Phase 2 (Design): Isha (`designer-isha`) — Stitch MCP / UI craft (`impeccable-design`).
- Phase 3 (Arch): Prash (`architect-prash`) — Context7 verification of Dexie, Web NFC types, QR libs, PartyKit/Realtime.
- Phase 4 (Build): Ayush (`frontend-ayush`) + Chetas (`backend-chetas` for Luma edge proxy + Radar room).
- Phase 5 (QA): Vicky (`alpha-qa-vicky`) + Sarth (`chaos-qa-sarth` live GUI test) + Shardy (`qa-security-shardy` 85-check).
- Let's verify tools via `varena tools doctor` when transitioning to Phase 2/3.

---

## Round 2 — Cross-Examination & Stress-Test

PM (Susu)> : @Architect (Prash) — If two people are offline in a basement hackathon, how does the 10-second mutual drop feel *instant* without tedious 2-step QR scanning?
Architect (Prash)> : Great catch. When **online**: Device B scans Device A's QR -> opens `/connect#p=<compressed_payload>` -> Device B taps "Send Mine Back" -> sends via ephemeral WebRTC/Realtime channel directly to Device A's open screen in <1s (1-scan mutual drop!). When **completely offline**: Device B scans Device A's QR (saves A instantly) -> Device B's screen immediately flips to "Show My Return QR" -> Device A scans B's return QR -> both have each other offline! Best of both worlds.

Security/QA (Shardy)> : @Design (Isha) — What if a user on iOS Safari sees "NFC" or "Bluetooth" buttons and thinks the app is broken?
Design (Isha)> : Capability-aware UI! On iOS/Desktop, we detect `'NDEFReader' in window` and `'bluetooth' in navigator`. Unsupported hardware modes show a subtle capability pill (e.g., *"Android Chrome only"* or *"Use QR / Event Radar"*), never a broken dead button. QR + Event Radar are always front-and-center.

Research (Harsh)> : @Architect (Prash) — Watch out for `lu.ma` HTML changes or bot-protection on serverless fetches.
Architect (Prash)> : Good point. `/api/luma` will parse `application/ld+json` first, fall back to `og:*` meta tags, and if Luma blocks the fetch, gracefully fall back to a 5-second manual event form (Event Name, Date, Venue) so the user is never blocked at an event!

---

## Round 3 — Binding Decision, Kanban & Doc Generation (`CEO (Rit)`)

CEO (Rit)> : Consensus reached. Applying tie-breaker (**Security > Reliability > UX > Simplicity > Speed**):
1. **Architecture Locked**: Offline-first PWA (Vite + React + TypeScript + Tailwind + IndexedDB/Dexie + Workbox PWA) + Serverless Edge `/api/luma` (SSRF-allowlisted `lu.ma`/`luma.com`) + Ephemeral Event Radar room (no PII stored on server).
2. **3-Mode Sharing Locked**:
   - **Mode 1 (Universal Offline)**: Smart QR Handshake (1-scan mutual drop when online; 2-scan return QR when offline).
   - **Mode 2 (Android Progressive Enhancement)**: Web NFC Tap (`NDEFReader`).
   - **Mode 3 (Interest Radar)**: SHAREit-style animated Event Radar showing checked-in attendees at the same event sorted by shared interests, with 1-tap mutual drop.
3. **Core Experience Locked**: Zero-signup local profile (with JSON Export/Import backup), Luma event sync, 10-second mutual drop + discussion note + 1-click follow-up, Visual Event-to-People Network Graph, and Day/Event Spotify-Wrapped PNG export.
4. **Next**: Generate `docs/PRD.md`, `docs/SPEC.md`, `docs/SECURITY.md`, update `vdocs/BUDGET.md`, `vdocs/TASKS.md`, `vdocs/PHASES.md`, `vdocs/Active_Context.md`, run `varena scrub`, and present Phase 1 Gate MCQ to the user!

---

## Focused Roundtable Sync — Desktop Landing & Skill Alignment (2026-12-12)
- `HR (Disha)> :` Provisioned `landing-page-design` & `figma-designer` from `elayadesign/ai-design-skills`. Verified `.agents/skills/landing-page-design/SKILL.md` is ready.
- `Design (Isha)> :` Per `landing-page-design`, remove the 3-background toggle on desktop, keep `Ink Wash` (`bg-ink-landscape.webp`) flat & clean, restore `<KineticText text="CONNECT" effect="kinetic" />` in the floating pill header, and add the 3-step How It Works strip.
- `Web Frontend (Ayush)> :` Updating `src/components/DesktopMobileShell.tsx` and verifying with `tsc -b && vite build`.
- `CEO (Rit)> :` Approved—build and verify.
