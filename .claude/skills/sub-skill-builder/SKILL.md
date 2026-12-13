---
name: sub-skill-builder
description: Synthesizes reusable open-standard SKILL.md sub-skills under .agents/skills/<name>/SKILL.md when an agent discovers a repeatable domain workflow during a project.
---

# Sub-Skill Builder

When a repeatable multi-step workflow emerges (e.g., custom dataset ETL, ONNX quantization pipeline, Optics test pattern):
1. Create `.agents/skills/<kebab-case-name>/SKILL.md` with valid YAML frontmatter (`name`, `description`).
2. Keep instructions concise, deterministic, and cross-harness compatible (never place `README.md` or `CHANGELOG.md` inside skill directories).
3. Reference any helper scripts under `.agents/skills/<name>/scripts/`.
4. Register the new sub-skill in `vdocs/Active_Context.md` and emit `varena emit --tool "sub-skill-builder" --tool-type "skill"`.
