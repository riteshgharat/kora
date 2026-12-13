---
name: stitch-design-workflow
description: Google Stitch MCP multi-screen staging, design-system sync, and design-to-code handoff workflow (https://stitch.googleapis.com/mcp). Used by Isha to stage prototypes and by Ayush/Mohit/Gurya to read approved screens.
---

# Google Stitch MCP Design-to-Code Workflow

Endpoint: `https://stitch.googleapis.com/mcp` · Auth Header: `X-Goog-Api-Key: $STITCH_API_KEY` (stored in `.varena/.env`, never committed).

## Setup / Provisioning (Handled by Disha if Missing)
```bash
# Claude Code HTTP MCP registration
claude mcp add --transport http --scope user stitch https://stitch.googleapis.com/mcp --header "X-Goog-Api-Key: $STITCH_API_KEY"

# Official Google Labs Stitch Skills pack
npx skills add google-labs-code/stitch-skills --skill '*'
```

## Phase 2 (Isha — Staging & Prototyping)
1. `Create Project` -> create Stitch workspace for the product.
2. `Upload Design Markdown` + `Create Design System From Markdown` -> upload `docs/DESIGN.md` tokens (palette, type scale, spacing, radii).
3. `Generate Screen` -> generate primary flows plus empty, loading, error, and mobile/desktop breakpoints.
4. `Edit Screens` -> refine using steering verbs (`bolder`, `quieter`, `typeset`, `distill`, `polish`).
5. `Apply Design System` -> enforce one cohesive design system across all screens.
6. Record approved `project_id` and `screen_ids` in `docs/DESIGN.md`.

## Phase 4 (Ayush / Mohit / Gurya — Faithful Implementation)
1. `Get Screen` / `Download Screen File` -> inspect approved screen structure, layout proportions, and tokens.
2. **Never blindly copy-paste raw generated HTML.** Map screens into the project's chosen UI foundation (`ui-system-router`: `@base-ui/react`, `@heroui/react`, custom primitives, SwiftUI, Compose, or Flutter `ThemeExtension`).
3. Verify live rendered UI against Stitch screenshots at mobile (`390x844`) and desktop (`1440x900`) viewports via Playwright MCP.
