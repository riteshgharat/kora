---
name: webapp-testing
description: Automated browser verification and E2E testing toolkit inspired by anthropics/skills webapp-testing. Runs Playwright flows, manages dev server lifecycles, captures screenshots to .varena/recordings/, and asserts zero console or network errors.
---

# Web Application Testing (Playwright & Optics Support)

1. Manage dev server startup/readiness/teardown cleanly.
2. Test every Must-have flow in `docs/SPEC.md` and `docs/PRD.md`, including unauthorized and malformed-input paths.
3. Fail on uncaught `pageerror`, `console.error`, unexpected `5xx`/`4xx`, or horizontal overflow on mobile/desktop.
4. Save visual evidence and reproduction clips to `.varena/recordings/`.
