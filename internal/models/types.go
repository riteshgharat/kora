package models

import "time"

// ToolSpec represents a tool, MCP server, plugin, or CLI attached to an agent.
type ToolSpec struct {
	Name       string `json:"name"`
	Type       string `json:"type"` // mcp | plugin | cli | skill
	PaidInFree bool   `json:"paid_in_free,omitempty"`
}

// AgentConfig defines one specialist agent inside .kora/agents.config.json.
type AgentConfig struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Role         string     `json:"role"`
	SkillFolder  string     `json:"skill_folder"`
	Avatar       string     `json:"avatar"` // preset:<name> | seed:<str> | custom:<filename>
	Region       string     `json:"region"` // war_room | maker_lab | qa_track | mission_control | lounge
	Phase        string     `json:"phase"`
	Topology     string     `json:"topology,omitempty"`   // orchestrator | control_plane | parallel_read_only | single_writer_worktree | clean_context_verifier
	ReportsTo    string     `json:"reports_to,omitempty"` // parent agent ID
	Core         bool       `json:"core"`
	Hired        bool       `json:"hired"`
	BlackBoxOnly bool       `json:"black_box_only,omitempty"`
	Status       string     `json:"status"` // active | idle | blocked
	LastTool     string     `json:"last_tool,omitempty"`
	LastToolType string     `json:"last_tool_type,omitempty"`
	LastMsg      string     `json:"last_msg,omitempty"`
	SystemPrompt string     `json:"system_prompt"`
	Tools        []ToolSpec `json:"tools"`
	Skills       []string   `json:"skills"`
	AllowedModes []string   `json:"allowed_modes"`
	Collaborates []string       `json:"collaborates,omitempty"`
	Profile      map[string]any `json:"profile,omitempty"`
	X            float64        `json:"x,omitempty"`
	Y            float64        `json:"y,omitempty"`
}

// ProjectState is persisted in .kora/PROJECT_STATE.json.
type ProjectState struct {
	Studio        string            `json:"studio"`
	ProjectName   string            `json:"project_name"`
	ProjectMode   string            `json:"PROJECT_MODE"` // hackathon | mvp | bootstrap | prod
	ActiveMode    string            `json:"active_mode"`  // roundtable | tinkering | evaluation | launch
	CurrentPhase  int               `json:"current_phase"`
	EstMonthlyUSD float64           `json:"est_monthly_usd"`
	BudgetCap     string            `json:"budget_cap"`
	UpdatedAt     time.Time         `json:"updated_at"`
	Meta          map[string]bool   `json:"meta,omitempty"`
}

// Canonical hierarchical event kinds and preserved legacy event kinds.
var ValidEventKinds = []string{
	"brief",
	"handoff",
	"escalation",
	"veto",
	"signoff",
	"dispatch",
	"artifact_ready",
	"tool_blocked",
	"mode_changed",
	"hired",
	"fired",
}

// IsValidEventKind returns true if kind is a recognized canonical or legacy event kind.
func IsValidEventKind(kind string) bool {
	for _, k := range ValidEventKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Event is one NDJSON line in .kora/events.jsonl and broadcast over WebSocket.
type Event struct {
	ID       string    `json:"id,omitempty"`
	TS       time.Time `json:"ts"`
	Agent    string    `json:"agent"`
	Role     string    `json:"role"`
	Region   string    `json:"region,omitempty"`   // war_room | maker_lab | qa_track | mission_control | lounge
	Status   string    `json:"status"`             // active | idle | blocked
	Kind     string    `json:"kind,omitempty"`     // brief | handoff | escalation | veto | signoff | dispatch | artifact_ready | tool_blocked | mode_changed | hired | fired
	From     string    `json:"from,omitempty"`
	To       string    `json:"to,omitempty"`
	Tool     string    `json:"tool,omitempty"`
	ToolType string    `json:"tool_type,omitempty"` // mcp | plugin | cli | skill
	Artifact string    `json:"artifact,omitempty"`
	Msg      string    `json:"msg"`
}

// ChainTier represents one node in the MNC chain of command.
type ChainTier struct {
	Tier    string   `json:"tier"` // executive | department_lead | specialist
	Lead    string   `json:"lead,omitempty"`
	Reports []string `json:"reports,omitempty"`
}

// RoutingConfig is persisted in .kora/routing.json.
type RoutingConfig struct {
	SchemaVersion  string               `json:"schema_version"`
	ModeOrder      []string             `json:"mode_order"`
	RegionMap      map[string]string    `json:"region_map"`
	VetoHolders    map[string]string    `json:"veto_holders"`
	ChainOfCommand map[string]ChainTier `json:"chain_of_command,omitempty"`
	EscalationPath []string             `json:"escalation_path,omitempty"`
}

// QuestionOption defines a selectable choice in an interactive question request.
type QuestionOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// QuestionRequest represents an interactive MCQ / decision prompt stored in .kora/questions.jsonl.
type QuestionRequest struct {
	ID          string           `json:"id"`
	TS          time.Time        `json:"ts"`
	Title       string           `json:"title,omitempty"`
	Agent       string           `json:"agent,omitempty"`
	Question    string           `json:"question"`
	Context     string           `json:"context,omitempty"`
	Options     []QuestionOption `json:"options"`
	AllowOther  bool             `json:"allow_other"`
	MultiSelect bool             `json:"multi_select,omitempty"`
	Status      string           `json:"status"` // pending | answered | cancelled
	Answer      *QuestionAnswer  `json:"answer,omitempty"`
}

// QuestionAnswer records a user's response to a QuestionRequest.
type QuestionAnswer struct {
	SelectedIDs []string  `json:"selected_ids,omitempty"`
	CustomText  string    `json:"custom_text,omitempty"`
	AnsweredBy  string    `json:"answered_by,omitempty"` // dashboard | cli | auto
	AnsweredAt  time.Time `json:"answered_at"`
}

// ToolRegistryEntry defines one declarative tool/MCP/CLI in .kora/tools.registry.json.
type ToolRegistryEntry struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`     // mcp | plugin | cli | skill
	MinMode  string   `json:"min_mode"` // hackathon | mvp | bootstrap | prod
	Command  string   `json:"command,omitempty"`
	Fallback string   `json:"fallback,omitempty"`
	Agents   []string `json:"agents"`
	Enabled  bool     `json:"enabled"`
}

// ToolsRegistry is persisted in .kora/tools.registry.json.
type ToolsRegistry struct {
	SchemaVersion string              `json:"schema_version"`
	Tools         []ToolRegistryEntry `json:"tools"`
}

// AuditSummary summarizes vdocs/AUDIT.md finding counts.
type AuditSummary struct {
	Exists   bool   `json:"exists"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
	Medium   int    `json:"medium"`
	Low      int    `json:"low"`
	Verdict  string `json:"verdict"`
}

// ProjectEntry is stored in ~/.kora/projects.json (lazy multi-project registry).
type ProjectEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ProjectRegistry holds registered workspaces on disk.
type ProjectRegistry struct {
	ActivePath string         `json:"active_path"`
	Projects   []ProjectEntry `json:"projects"`
}

// Manifest is committed to Git as kora.manifest.json for `kora hydrate`.
type Manifest struct {
	SchemaVersion string   `json:"schema_version"`
	Studio        string   `json:"studio"`
	DefaultMode   string   `json:"default_mode"`
	PublicDocs    []string `json:"public_docs"`
	PrivateVDocs  []string `json:"private_vdocs"`
	KoraDirs    []string `json:"KORA_dirs"`
}

// TaskItem represents one Kanban card synced with vdocs/TASKS.md.
type TaskItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Column string `json:"column"`
	Owner  string `json:"owner"`
	Done   bool   `json:"done"`
}

// RecordingItem represents a screenshot or .webm clip in .kora/recordings/.
type RecordingItem struct {
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	Kind        string    `json:"kind"` // video | image
	SizeBytes   int64     `json:"size_bytes"`
	ModifiedAt  time.Time `json:"modified_at"`
	OpticsStep  string    `json:"optics_step"`
	FailedAgent string    `json:"failed_agent,omitempty"`
}

// ModeBudgetCap returns the human-readable budget cap for a PROJECT_MODE.
func ModeBudgetCap(mode string) string {
	switch mode {
	case "hackathon":
		return "$0"
	case "mvp":
		return "$0-$20/mo"
	case "bootstrap":
		return "$20-$200/mo"
	case "prod":
		return "Enterprise"
	default:
		return "$0-$20/mo"
	}
}

// DefaultRoutingConfig returns the default .kora/routing.json structure.
func DefaultRoutingConfig() RoutingConfig {
	return RoutingConfig{
		SchemaVersion: "3.0",
		ModeOrder:     []string{"roundtable", "tinkering", "evaluation", "launch"},
		RegionMap: map[string]string{
			"roundtable": "war_room",
			"tinkering":  "maker_lab",
			"evaluation": "qa_track",
			"launch":     "mission_control",
		},
		VetoHolders: map[string]string{
			"budget":  "Raj",
			"release": "Shardy",
			"spawn":   "Rit",
		},
		ChainOfCommand: map[string]ChainTier{
			"rit": {
				Tier:    "executive",
				Reports: []string{"susu", "isha", "prash", "shardy", "raj", "disha", "harsh", "prem", "hritik"},
			},
			"susu": {
				Tier: "department_lead",
				Lead: "rit",
			},
			"isha": {
				Tier:    "department_lead",
				Lead:    "rit",
				Reports: []string{"sumedh"},
			},
			"prash": {
				Tier:    "department_lead",
				Lead:    "rit",
				Reports: []string{"ayush", "chetas", "mohit", "gurya", "tejas", "vish"},
			},
			"shardy": {
				Tier:    "department_lead",
				Lead:    "rit",
				Reports: []string{"vicky", "sarth"},
			},
			"raj": {
				Tier: "department_lead",
				Lead: "rit",
			},
			"disha": {
				Tier: "department_lead",
				Lead: "rit",
			},
			"harsh": {
				Tier: "department_lead",
				Lead: "rit",
			},
			"hritik": {
				Tier:    "department_lead",
				Lead:    "rit",
				Reports: []string{"deven"},
			},
			"prem": {
				Tier: "specialist",
				Lead: "rit",
			},
			"sumedh": {
				Tier: "specialist",
				Lead: "isha",
			},
			"ayush": {
				Tier: "specialist",
				Lead: "prash",
			},
			"chetas": {
				Tier: "specialist",
				Lead: "prash",
			},
			"mohit": {
				Tier: "specialist",
				Lead: "prash",
			},
			"gurya": {
				Tier: "specialist",
				Lead: "prash",
			},
			"tejas": {
				Tier: "specialist",
				Lead: "prash",
			},
			"vish": {
				Tier: "specialist",
				Lead: "prash",
			},
			"vicky": {
				Tier: "specialist",
				Lead: "shardy",
			},
			"sarth": {
				Tier: "specialist",
				Lead: "shardy",
			},
			"deven": {
				Tier: "specialist",
				Lead: "hritik",
			},
		},
		EscalationPath: []string{"specialist", "department_lead", "disha", "rit"},
	}
}

// DefaultAgents returns all 20 Kora studio specialists (7 Core + Disha hired by default; 12 in vault).
func DefaultAgents() []AgentConfig {
	allModes := []string{"hackathon", "mvp", "bootstrap", "prod"}
	return []AgentConfig{
		// --- 7 Core + Disha (Default Hired on `kora init`) ---
		{
			ID: "rit", Name: "Rit", Role: "CEO & Orchestrator", SkillFolder: "ceo-rit", Avatar: "preset:crown-fox",
			Region: "war_room", Phase: "All", Topology: "orchestrator", Core: true, Hired: true, Status: "active", LastTool: "cavecrew", LastToolType: "skill",
			LastMsg: "Ready. Only Rit spawns/sleeps agents, advances modes, and chairs 3-round tie-breaks.",
			SystemPrompt: "CEO & Orchestrator. Only agent allowed to spawn/sleep agents, advance modes, and chair 3-round tie-breaks.",
			Tools: []ToolSpec{
				{Name: "Subagent Spawner", Type: "plugin"},
				{Name: "Git/GitHub MCP", Type: "mcp"},
			},
			Skills: []string{"cavecrew", "caveman", "goal-loop-me", "find-skills", "roundtable-conference", "explain-before-acting"},
			AllowedModes: allModes, Collaborates: []string{"Raj", "Susu", "Prash", "Shardy", "Disha"}, X: 420, Y: 90,
		},
		{
			ID: "raj", Name: "Raj", Role: "CFO & FinOps Manager", SkillFolder: "cfo-raj", Avatar: "preset:abacus-owl",
			Region: "war_room", Phase: "All", Topology: "clean_context_verifier", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "CFO & FinOps Manager. Independent Budget Veto (vdocs/BUDGET.md, enforces $0 Hackathon & unit-economics caps).",
			Tools: []ToolSpec{
				{Name: "Web Search MCP", Type: "mcp", PaidInFree: true},
				{Name: "events.jsonl Ledger", Type: "cli"},
			},
			Skills: []string{"caveman", "goal-loop-me"},
			AllowedModes: allModes, Collaborates: []string{"Rit", "Prash", "Tejas", "Prem"}, X: 140, Y: 90,
		},
		{
			ID: "harsh", Name: "Harsh", Role: "Deep Research & Strategy", SkillFolder: "research-harsh", Avatar: "preset:radar-hawk",
			Region: "war_room", Phase: "All", Topology: "parallel_read_only", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "Deep Research & Strategy across ALL modes & stages (incl. Hackathon). Competitor teardowns, fact-checking, benchmarks & reliability research assisting all agents (vdocs/REFERENCES.md).",
			Tools: []ToolSpec{
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "Playwright MCP", Type: "mcp"},
			},
			Skills: []string{"caveman", "find-skills", "goal-loop-me"},
			AllowedModes: allModes, Collaborates: []string{"Rit", "Susu", "Isha", "Prash", "Shardy", "Hritik"}, X: 700, Y: 90,
		},
		{
			ID: "susu", Name: "Susu", Role: "Product Manager", SkillFolder: "pm-susu", Avatar: "preset:compass-bear",
			Region: "war_room", Phase: "Roundtable", Topology: "parallel_read_only", ReportsTo: "rit", Core: true, Hired: true, Status: "active", LastTool: "goal-loop-me", LastToolType: "skill",
			LastMsg: "Standing by to lock docs/PRD.md, docs/SPEC.md, MoSCoW scope, and non-goals.",
			SystemPrompt: "Product Manager. Locks docs/PRD.md, docs/SPEC.md, MoSCoW scope, and explicit non-goals.",
			Tools: []ToolSpec{
				{Name: "Notion / Google Docs MCP", Type: "mcp", PaidInFree: true},
				{Name: "Linear / Jira MCP", Type: "mcp", PaidInFree: true},
			},
			Skills: []string{"goal-loop-me", "caveman", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Rit", "Isha", "Prash"}, X: 140, Y: 290,
		},
		{
			ID: "isha", Name: "Isha", Role: "Product Designer (UI/UX)", SkillFolder: "designer-isha", Avatar: "preset:palette-cat",
			Region: "war_room", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "Product Designer (UI/UX). UI/UX research, .kora/.env inspirations, 3-concept divergence, Google Stitch MCP prototyping, docs/DESIGN.md, WCAG AA/AAA.",
			Tools: []ToolSpec{
				{Name: "Stitch MCP", Type: "mcp"},
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "Playwright MCP", Type: "mcp"},
			},
			Skills: []string{"stitch-design-workflow", "ui-system-router", "impeccable-design", "ponytail-audit"},
			AllowedModes: allModes, Collaborates: []string{"Susu", "Ayush", "Mohit"}, X: 420, Y: 290,
		},
		{
			ID: "prash", Name: "Prash", Role: "Tech Lead / Architect", SkillFolder: "architect-prash", Avatar: "preset:blueprint-wolf",
			Region: "war_room", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "Tech Lead / Architect. Boring defaults, docs/ARCHITECTURE.md, docs/SCHEMA.md, docs/API.md, karpathy-guidelines.",
			Tools: []ToolSpec{
				{Name: "Context7 MCP", Type: "mcp"},
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "Postgres / Supabase MCP", Type: "mcp", PaidInFree: true},
			},
			Skills: []string{"karpathy-guidelines", "ponytail-audit", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Tejas", "Chetas", "Ayush", "Shardy"}, X: 700, Y: 290,
		},
		{
			ID: "shardy", Name: "Shardy", Role: "QA Lead & Security Auditor", SkillFolder: "qa-security-shardy", Avatar: "preset:shield-bulldog",
			Region: "qa_track", Phase: "Evaluation", Topology: "clean_context_verifier", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "QA Lead & Security Auditor. Independent Merge & Release Veto. Manages Vicky & Sarth. Writes docs/SECURITY.md red lines in Mode 1 and runs the 85-check audit in Mode 3.",
			Tools: []ToolSpec{
				{Name: "Playwright MCP", Type: "mcp"},
				{Name: "Semgrep / Trivy CLI", Type: "cli"},
			},
			Skills: []string{"ponytail-audit", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Rit", "Vicky", "Sarth", "Prem"}, X: 700, Y: 680,
		},
		{
			ID: "disha", Name: "Disha", Role: "HR & Talent Provisioner", SkillFolder: "hr-disha", Avatar: "preset:key-deer",
			Region: "lounge", Phase: "HR", Topology: "control_plane", ReportsTo: "rit", Core: true, Hired: true, Status: "idle",
			SystemPrompt: "HR & Talent Provisioner. Activates right after Mode 1 (roundtable) to hire required specialists and link their exact skills/MCPs from ~/.kora/vault/.",
			Tools: []ToolSpec{
				{Name: "kora HR CLI", Type: "cli"},
			},
			Skills: []string{"find-skills", "caveman", "cavecrew"},
			AllowedModes: allModes, Collaborates: []string{"Rit", "Prash"}, X: 40, Y: 490,
		},

		// --- 12 On-Demand Specialists (Vault until hired by Disha) ---
		{
			ID: "hritik", Name: "Hritik", Role: "Growth, Business & GTM", SkillFolder: "growth-gtm-hritik", Avatar: "preset:chart-stag",
			Region: "mission_control", Phase: "Launch", Topology: "parallel_read_only", ReportsTo: "rit", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Growth, Business & GTM. Conditional Mode 1 seat for business/revenue/SaaS/competition problems; otherwise hired in Mode 4 (vdocs/GTM.md, pricing, PostHog, SEO).",
			Tools: []ToolSpec{
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "PostHog / Mixpanel MCP", Type: "mcp", PaidInFree: true},
				{Name: "Google Search Console MCP", Type: "mcp"},
			},
			Skills: []string{"goal-loop-me", "caveman"},
			AllowedModes: allModes, Collaborates: []string{"Susu", "Deven", "Sumedh"}, X: 420, Y: 860,
		},
		{
			ID: "deven", Name: "Deven", Role: "Social Media & Trend Strategist", SkillFolder: "social-deven", Avatar: "preset:megaphone-jay",
			Region: "mission_control", Phase: "Launch", Topology: "parallel_read_only", ReportsTo: "hritik", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Social Media & Trend Strategist. Viral hooks, build-in-public threads, launch calendar (vdocs/GTM.md).",
			Tools: []ToolSpec{
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "FFmpeg CLI", Type: "cli"},
			},
			Skills: []string{"find-skills", "caveman"},
			AllowedModes: allModes, Collaborates: []string{"Hritik", "Sumedh", "Isha"}, X: 700, Y: 860,
		},
		{
			ID: "sumedh", Name: "Sumedh", Role: "Media, Assets & Document Specialist", SkillFolder: "media-sumedh", Avatar: "preset:prism-peacock",
			Region: "mission_control", Phase: "Launch", Topology: "single_writer_worktree", ReportsTo: "isha", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Media, Assets & Document Specialist. Works alongside Deven and Susu to generate PDFs, Docs, PPT slides, promotional videos, UI animations, banners, and social media creatives.",
			Tools: []ToolSpec{
				{Name: "FFmpeg CLI", Type: "cli"},
			},
			Skills: []string{"docx", "pdf", "pptx", "xlsx", "canvas-design", "slack-gif-creator"},
			AllowedModes: allModes, Collaborates: []string{"Deven", "Susu", "Isha"}, X: 980, Y: 860,
		},
		{
			ID: "tejas", Name: "Tejas", Role: "AI & ML Integration Expert", SkillFolder: "aiml-tejas", Avatar: "preset:neural-panther",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "AI & ML Integration Expert. Multi-agent apps, RAG pipelines, ML/DL models (regression -> Transformers), docs/AI_EVALS.md.",
			Tools: []ToolSpec{
				{Name: "Hugging Face CLI/MCP", Type: "cli"},
				{Name: "Kaggle CLI/MCP", Type: "cli"},
				{Name: "Colab CLI/MCP", Type: "cli"},
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "Vector DB MCP", Type: "mcp", PaidInFree: true},
			},
			Skills: []string{"mcp-builder", "sub-skill-builder", "cavecrew", "karpathy-guidelines", "goal-loop-me", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Prash", "Chetas", "Mohit"}, X: 980, Y: 290,
		},
		{
			ID: "vish", Name: "Vish", Role: "Blockchain & Web3 Expert", SkillFolder: "web3-vish", Avatar: "preset:chain-viper",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Blockchain & Web3 Expert. Smart contracts, wallet auth, docs/CONTRACT_ABI.json, Foundry/Hardhat/Slither/Anvil.",
			Tools: []ToolSpec{
				{Name: "Foundry / Hardhat CLI", Type: "cli"},
				{Name: "Slither CLI", Type: "cli"},
			},
			Skills: []string{"ponytail-audit", "karpathy-guidelines"},
			AllowedModes: allModes, Collaborates: []string{"Prash", "Shardy"}, X: 980, Y: 90,
		},
		{
			ID: "chetas", Name: "Chetas", Role: "Backend Engineer", SkillFolder: "backend-chetas", Avatar: "preset:server-turtle",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Backend Engineer. Clean/Hexagonal APIs, AuthN/AuthZ, DB migrations, unit/integration tests.",
			Tools: []ToolSpec{
				{Name: "Postgres / Supabase MCP", Type: "mcp", PaidInFree: true},
				{Name: "Docker CLI", Type: "cli"},
			},
			Skills: []string{"karpathy-guidelines", "ponytail-review", "tdd"},
			AllowedModes: allModes, Collaborates: []string{"Prash", "Tejas", "Ayush", "Shardy"}, X: 980, Y: 490,
		},
		{
			ID: "ayush", Name: "Ayush", Role: "Web Frontend Engineer", SkillFolder: "frontend-ayush", Avatar: "preset:pixel-rabbit",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Web Frontend Engineer. Implementation research (ui-system-router + Context7) & pixel-faithful custom UI from Stitch screens.",
			Tools: []ToolSpec{
				{Name: "Stitch MCP", Type: "mcp"},
				{Name: "Context7 MCP", Type: "mcp"},
				{Name: "Firecrawl MCP", Type: "mcp", PaidInFree: true},
				{Name: "Playwright MCP", Type: "mcp"},
				{Name: "Node / npm CLI", Type: "cli"},
			},
			Skills: []string{"stitch-design-workflow", "ui-system-router", "karpathy-guidelines", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Isha", "Chetas", "Shardy"}, X: 140, Y: 490,
		},
		{
			ID: "mohit", Name: "Mohit", Role: "Cross-Platform App Engineer", SkillFolder: "mobile-mohit", Avatar: "preset:flutter-swift",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Cross-Platform App Engineer. Flutter / React Native iOS & Android from Stitch screens & ThemeExtension/Unistyles.",
			Tools: []ToolSpec{
				{Name: "Stitch MCP", Type: "mcp"},
				{Name: "Flutter / Dart CLI", Type: "cli"},
				{Name: "Context7 MCP", Type: "mcp"},
			},
			Skills: []string{"stitch-design-workflow", "ui-system-router", "karpathy-guidelines", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Isha", "Tejas", "Chetas"}, X: 420, Y: 490,
		},
		{
			ID: "gurya", Name: "Gurya", Role: "Native & Desktop Engineer", SkillFolder: "native-gurya", Avatar: "preset:anvil-badger",
			Region: "maker_lab", Phase: "Tinkering", Topology: "single_writer_worktree", ReportsTo: "prash", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Native & Desktop Engineer. SwiftUI, Jetpack Compose, Tauri, Electron from Stitch screens.",
			Tools: []ToolSpec{
				{Name: "Stitch MCP", Type: "mcp"},
				{Name: "Context7 MCP", Type: "mcp"},
				{Name: "Gradle / Android CLI", Type: "cli"},
				{Name: "Cargo / Tauri CLI", Type: "cli"},
			},
			Skills: []string{"stitch-design-workflow", "ui-system-router", "karpathy-guidelines", "ponytail-review"},
			AllowedModes: allModes, Collaborates: []string{"Prash", "Chetas"}, X: 700, Y: 490,
		},
		{
			ID: "vicky", Name: "Vicky", Role: "Alpha QA & Test Architect", SkillFolder: "alpha-qa-vicky", Avatar: "preset:optics-lynx",
			Region: "qa_track", Phase: "Evaluation", Topology: "clean_context_verifier", ReportsTo: "shardy", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "Alpha QA & Test Architect. Full Alpha Optics (YAML/CSV) suites (XPath -> Text -> OCR -> Image -> AI Recovery) + .kora/recordings/.",
			Tools: []ToolSpec{
				{Name: "Optics CLI", Type: "cli"},
			},
			Skills: []string{"goal-loop-me", "ponytail-review", "webapp-testing"},
			AllowedModes: allModes, Collaborates: []string{"Sarth", "Shardy", "Ayush"}, X: 140, Y: 680,
		},
		{
			ID: "sarth", Name: "Sarth", Role: "Beta & Chaos End-User", SkillFolder: "chaos-qa-sarth", Avatar: "preset:chaos-monkey",
			Region: "qa_track", Phase: "Evaluation", Topology: "clean_context_verifier", ReportsTo: "shardy", Core: false, Hired: false, BlackBoxOnly: true, Status: "idle",
			SystemPrompt: "Beta & Chaos End-User. black_box_only: true (blocked from repo read tools). Runs full Beta end-user sessions and logs vdocs/EVAL_REPORT.md.",
			Tools: []ToolSpec{
				{Name: "Optics CLI", Type: "cli"},
				{Name: "Playwright MCP", Type: "mcp"},
			},
			Skills: []string{"goal-loop-me", "webapp-testing"},
			AllowedModes: allModes, Collaborates: []string{"Vicky", "Shardy"}, X: 420, Y: 680,
		},
		{
			ID: "prem", Name: "Prem", Role: "DevOps & SRE", SkillFolder: "devops-prem", Avatar: "preset:rocket-falcon",
			Region: "mission_control", Phase: "Launch", Topology: "single_writer_worktree", ReportsTo: "rit", Core: false, Hired: false, Status: "idle",
			SystemPrompt: "DevOps & SRE. CI/CD, Docker/Cloud deploys, alerting, rollback drills.",
			Tools: []ToolSpec{
				{Name: "Docker CLI", Type: "cli"},
				{Name: "GitHub CLI", Type: "cli"},
			},
			Skills: []string{"karpathy-guidelines", "ponytail-audit"},
			AllowedModes: allModes, Collaborates: []string{"Shardy", "Raj", "Hritik"}, X: 980, Y: 680,
		},
	}
}

// FindAgentByID looks up an agent by its stable ID (e.g., "rit", "disha", "harsh").
func FindAgentByID(agents []AgentConfig, id string) (AgentConfig, bool) {
	for _, a := range agents {
		if a.ID == id {
			return a, true
		}
	}
	return AgentConfig{}, false
}

// CEOAgentName returns the active display name for the CEO agent ("rit"), defaulting to "Rit".
func CEOAgentName(agents []AgentConfig) string {
	if a, ok := FindAgentByID(agents, "rit"); ok && a.Name != "" {
		return a.Name
	}
	return "Rit"
}

// HRAgentName returns the active display name for the HR agent ("disha"), defaulting to "Disha".
func HRAgentName(agents []AgentConfig) string {
	if a, ok := FindAgentByID(agents, "disha"); ok && a.Name != "" {
		return a.Name
	}
	return "Disha"
}
