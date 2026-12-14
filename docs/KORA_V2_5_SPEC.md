# Kora v2.5 — Collaborative Multi-Device Mesh Specification (`kora collab`)

*Extension of Kora v2.0 for multi-device, multi-harness team orchestration.*

## 1. Executive Summary

`kora collab` extends Kora v2.0 into a **T3 Code–style multiplayer orchestrator** built for hackathons and distributed teams, allowing up to **6 devices** (1 Session Host + up to 5 Teammates) running heterogeneous harnesses to co-build a single codebase without integration breakdowns or account-sharing violations.

Kora v2.5 builds directly on Kora v2.0's SQLite OCC state store, TTL lease table, `gemini-decision-1` System 1 gating, and three bounded execution topologies.

---

## 2. Research Foundation: Multi-Device Coordination & Failover

| Failure Mode | Root Cause in Naive Multi-Device Swarms | Kora v2.5 Architectural Countermeasure |
| :--- | :--- | :--- |
| **Coordination Brittleness** | Ad-hoc agent conventions collapse (100% -> 57% success) when a new device/agent joins or drops. | **3 Bounded Execution Topologies** + explicit `NodeCapabilityCard` contracts + **Lease Watchdog** failover. |
| **Credential & ToS Violations** | Pooling or proxying personal LLM/MCP session tokens across teammates breaks provider ToS and leaks auth. | **ToS-Safe Multi-Harness Execution** + **Owner-Pinned Execution** with **Artifact Handoff** and optional **Read-Only Tool Broker**. |
| **Host Single Point of Failure** | If the session host laptop sleeps or disconnects, all active leases, queues, and state are lost. | Continuous **SQLite OCC Log replication** to a designated **Standby Host** with automatic promotion. |

---

## 3. Collaborative Multi-Device Mesh (`kora collab`)

### 3.1 Network Transport & Compliance Boundary
- **LAN Mode:** Zero-config peer discovery via **mDNS** over encrypted **QUIC** streams (ideal for in-person hackathons).
- **Internet Mode:** Authenticated peer-to-peer mesh over **WireGuard / Tailscale** with ephemeral session invite tokens.
- **ToS-Safe Multi-Harness Execution:** Each teammate executes their own legitimately authenticated local harnesses (e.g., Host on Antigravity/Codex, Dev 2 on Claude Code, Dev 3 on Pi, Dev 4 on OpenCode, Dev 5 on Hermes, Dev 6 on QA/ADB). No harness session tokens or provider accounts are ever pooled or proxied across users—cost and rate limits are naturally distributed across each member's own subscription.

### 3.2 `NodeCapabilityCard` & Automatic Agent Distribution (`Disha`)

When a device joins a session, its local Kora daemon probes its environment and publishes a signed `NodeCapabilityCard` to the Host:

```yaml
node_id: "dev-2-macbook"
role: "peer" # host | standby_host | peer
hardware:
  cpu_cores: 12
  ram_gb: 24
  gpu: "apple-m3-pro"
  adb_devices: ["pixel-9-local"]
harnesses:
  - name: "claude-code"
    protocol: "acp"
    status: "authenticated"
  - name: "opencode"
    protocol: "acp"
    status: "authenticated"
verified_tools:
  - name: "playwright-mcp"
    auth_scope: "local"
  - name: "postgres-mcp"
    auth_scope: "owner_pinned"
  - name: "flutter-cli"
    auth_scope: "local"
```

Using all connected `NodeCapabilityCard`s, **Disha** automatically:
1. Checks required tools for assigned agents and auto-installs missing open-source CLIs/MCPs locally (`kora tools sync`).
2. Scores each device by hardware capacity, harness fit, and verified tool authentication.
3. Distributes the 20 agents across the 6-device mesh so heavy builds, mobile emulators/ADB tests, and frontend/backend worktrees run on the best-equipped machine.

### 3.3 Credential & Auth Isolation (Artifact Handoff + Read-Only Broker)

Personal authenticated tools (such as **Google Stitch MCP**, private cloud CLIs, or personal DB credentials) **never leave the owner's device**:
- **Owner-Pinned Execution:** If Device 1 owns the authenticated Google Stitch MCP account, Disha pins `Isha` (UI/UX Designer) to Device 1.
- **Artifact Handoff (Default):** `Isha` exports clean, credential-free artifacts (design tokens, component specs, SVG/WebP assets, `docs/DESIGN.md`) into the synced session workspace so `Ayush` (Frontend Engineer on Device 2) consumes them directly without needing Device 1's Stitch auth.
- **Read-Only Tool Broker (Optional):** If a peer agent explicitly needs a read-only query against an owner-pinned MCP, the Host routes a scoped, owner-approved read request to Device 1 and returns only the sanitized response payload—never cookies, OAuth tokens, or write access.

### 3.4 Lease Watchdog & Automatic Failover

Every active agent assignment holds a short-TTL heartbeat lease in the Host's **Shared SQLite OCC Log**:
- **Peer Disconnect / Shutdown:** If a teammate's laptop sleeps or loses network, the Lease Watchdog detects the expired heartbeat, snapshots the last committed worktree checkpoint, and re-assigns the orphaned agents to the highest-scoring remaining nodes with compatible tools.
- **Host Disconnect (Standby Promotion):** The Host continuously replicates its SQLite OCC event log to a designated **Standby Host** (Device 2). If Device 1 drops offline, Device 2 promotes itself to Host automatically, preserving session state, Git integration queues, and active leases with zero data loss.

### 3.5 Unified Git Worktree Integration
- Each device works in isolated, task-scoped Git worktrees synced over the mesh and mirrored to the shared remote Git repository.
- Before any branch merges into the integration branch, **Prash**'s contract checks, **Gemini Decision 1** diff triage, and **Shardy**'s clean-context test suite validate compatibility—preventing the classic hackathon "midnight merge catastrophe."

---

## 4. Multi-Device Agent Distribution Highlights

- **Disha (`lounge`)**: Runs the `NodeCapabilityCard` scheduler across up to 6 connected devices, matching agents to hardware (e.g., GPU/RAM for builds, local ADB devices for `Mohit`/`Gurya`/`Vicky`/`Sarth`).
- **Isha (`maker_lab`)**: Owner-pinned for Google Stitch MCP when authenticated on a single device; publishes credential-free artifacts to `docs/DESIGN.md` and `.kora/` asset directories for mesh peers.
- **Prash, Ayush, Chetas, Mohit, Gurya, Tejas, Vish (`maker_lab`)**: Execute in Single-Writer / Isolated Git Worktree mode on assigned peer nodes with exclusive file-scope leases tracked in the Host's SQLite OCC `leases` table.
- **Shardy, Vicky, Sarth (`qa_track`)**: Run clean-context verification against unified integration branches and live device/browser targets.

---

## 5. CLI Surface & v2.5 Implementation Roadmap

### Mesh CLI Commands
- `kora collab host --max-devices 6` — Starts a v2.5 multi-device session host over LAN QUIC or WireGuard/Tailscale, advertising mDNS or generating an ephemeral invite token.
- `kora collab join <token>` — Connects a teammate device, publishes its signed `NodeCapabilityCard`, and begins receiving scheduled agent worktrees and leases.

### Phase 3 Build Plan (Kora v2.5 Collaborative Mesh)
1. **Transport Layer:** Build mDNS/QUIC discovery for LAN mode and WireGuard/Tailscale authenticated peer-to-peer mesh for Internet mode.
2. **Capability Scheduler:** Implement `NodeCapabilityCard` environment probing, hardware/harness/tool scoring, and Disha's 20-agent mesh distribution.
3. **Auth Isolation:** Implement owner-pinned execution, Artifact Handoff sync, and the optional scoped Read-Only Tool Broker.
4. **Failover & Worktree Sync:** Implement Lease Watchdog heartbeats, SQLite OCC log replication to Standby Host, automatic Standby promotion, and unified Git worktree merge gating.
