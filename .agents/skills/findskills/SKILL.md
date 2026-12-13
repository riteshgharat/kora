---
name: findskills
description: Dynamic capability discovery skill. Scans .agents/skills/, harness plugins, and connected MCP servers when an agent hits a domain gap before reinventing workflows or escalating to mcp-builder / sub-skill-builder.
---

# FindSkills — Dynamic Capability Discovery

When an agent encounters an unfamiliar framework, audit requirement, or domain workflow:
1. Inspect `.agents/skills/` frontmatter (`name` + `description`) for an existing local skill.
2. Check active harness plugins and connected MCP servers (e.g., Context7, Firecrawl, Hugging Face, Figma, Optics).
3. If a matching skill exists, load it on demand and log usage via `varena emit --tool "<skill>" --tool-type "skill"`.
4. If no skill or MCP covers the recurring gap, hand off to `sub-skill-builder` (for procedural workflows) or `mcp-builder` (for external API/tool integration).
