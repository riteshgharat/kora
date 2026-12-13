---
name: vibe-architect
description: Project documentation bootstrapper. Audits context, asks up to 10 targeted MCQs (3-5 per phase), and populates public docs/ blueprints (Role Titles only) plus private vdocs/ scratchpads.
---

# Vibe Architect (`varena` Edition)

1. **Audit Context**: Scan chat, mockups, and `vdocs/REFERENCES.md`; summarize known facts in 3–5 bullets.
2. **MCQ Discovery**: Ask concise lettered MCQs (`A/B/C/D (Recommended)` + `E) Other: <type your own>`) scoped strictly to the active phase. Wait for answers.
3. **Populate Split Docs**:
   - Public `docs/` (Role Titles ONLY, zero personal names): `PRD.md`, `SPEC.md`, `DESIGN.md`, `ARCHITECTURE.md`, `SCHEMA.md`, `API.md`, `SECURITY.md`.
   - Private `vdocs/` (Git-ignored): `Active_Context.md`, `BUDGET.md`, `GTM.md`, `REFERENCES.md`, `ROUNDTABLE_LOG.md`, `PHASES.md`, `TASKS.md`, `LESSONS.md`, `LOG.md`.
