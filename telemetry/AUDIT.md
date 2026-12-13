# Security & Privacy Audit (`AUDIT.md`)

> **Auditor:** Shardy (`qa-security-shardy`) | **Date:** 2026-12-12 | **Verdict:** **PASS (0 Open Criticals)**

---

## Security & Privacy Checklist
- [x] **Zero Server PII:** All user profiles, events, connections, and custom backgrounds stay local in IndexedDB/`localStorage`.
- [x] **QR / NFC Payload Sanitization:** `DropPayloadSchema` (`zod`) validates all decoded `#drop=` payloads; `sanitizeExternalUrl` restricts links to `https://`, `http://`, `mailto:` (blocks `javascript:` XSS).
- [x] **SSRF Protection (`api/luma.ts`):** `validateLumaUrl` allowlists `lu.ma`, `www.lu.ma`, `luma.com`, `www.luma.com` over `https:` only, disables blind redirects, enforces 5s timeout & 1MB body limit.
- [x] **Privacy Scrub (`varena scrub`):** `0` personal agent names or secrets found in `docs/*.md`.
