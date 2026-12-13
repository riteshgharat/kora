---
name: mcp-builder
description: Synthesizes lightweight, reusable Model Context Protocol (MCP) server wrappers or tool scripts on the fly when an agent hits a recurring external integration gap not covered by existing harness MCPs.
---

# MCP Builder (Dynamic Tool Synthesis)

Used primarily by **Prash**, **Ritesh**, and **Chetas** when a recurring API/DB/ML integration lacks a connected MCP server:
1. Confirm `PROJECT_MODE` permits the target service (check `vdocs/BUDGET.md` with **Raj**).
2. Design minimal, strictly typed tool schemas (Zod/Pydantic) with explicit read vs. write boundaries and zero hardcoded secrets.
3. Implement a clean local MCP server or CLI wrapper with `--help`, healthcheck, and deterministic JSON output.
4. Verify with a smoke test, run `/ponytail-review`, and document connection instructions in `vdocs/REFERENCES.md`.
