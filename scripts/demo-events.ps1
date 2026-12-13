param(
    [double]$DelaySec = 1.8,
    [string]$Bin = "varena"
)

$ErrorActionPreference = "Continue"

function Send-Event {
    param(
        [string]$Agent,
        [string]$Role,
        [string]$Region,
        [string]$Status = "active",
        [string]$Kind = "dispatch",
        [string]$From = "",
        [string]$To = "",
        [string]$Tool = "",
        [string]$ToolType = "skill",
        [string]$Artifact = "",
        [string]$Msg = ""
    )

    $argsList = @(
        "emit",
        "--agent", $Agent,
        "--role", $Role,
        "--region", $Region,
        "--status", $Status,
        "--kind", $Kind,
        "--msg", $Msg
    )
    if ($From)     { $argsList += @("--from", $From) }
    if ($To)       { $argsList += @("--to", $To) }
    if ($Tool)     { $argsList += @("--tool", $Tool, "--tool-type", $ToolType) }
    if ($Artifact) { $argsList += @("--artifact", $Artifact) }

    Write-Host "[$Region] $Agent ($Kind) -> $Msg" -ForegroundColor Cyan
    & $Bin @argsList
    Start-Sleep -Seconds $DelaySec
}

Write-Host "`n=== STARTING VARENA 4-MODE VISUAL DEMO ===" -ForegroundColor Green
Write-Host "Make sure 'varena up' is running and Auto-Follow is ON.`n" -ForegroundColor Yellow

# MODE 1: THE WAR ROOM
Send-Event -Agent 'Rit' -Role 'CEO & Orchestrator' -Region 'war_room' -Kind 'mode_changed' -Msg 'Entering Mode 1: Round-Table (mvp)'
Send-Event -Agent 'Harsh' -Role 'Deep Research & Strategy' -Region 'war_room' -Tool 'Firecrawl MCP' -ToolType 'mcp' -Artifact 'vdocs/REFERENCES.md' -Kind 'artifact_ready' -From 'Harsh' -To 'Susu' -Msg 'Competitor teardown + negative reviews ready'
Send-Event -Agent 'Hritik' -Role 'Growth, Business & GTM' -Region 'war_room' -Kind 'dispatch' -From 'Rit' -To 'Hritik' -Msg 'Commercial PS detected: joining Round-Table for pricing/distribution'
Send-Event -Agent 'Raj' -Role 'CFO & FinOps Manager' -Region 'war_room' -Tool 'Cost Estimator' -ToolType 'cli' -Kind 'veto' -From 'Raj' -To 'Rit' -Artifact 'vdocs/BUDGET.md' -Msg 'Round 2 Debate: MVP cap $20/mo - block paid GPU cluster'
Send-Event -Agent 'Shardy' -Role 'QA Lead & Security Auditor' -Region 'war_room' -Artifact 'docs/SECURITY.md' -Kind 'artifact_ready' -From 'Shardy' -To 'Prash' -Msg 'DPDP consent, deletion & auth red lines locked'
Send-Event -Agent 'Susu' -Role 'Product Manager' -Region 'war_room' -Artifact 'docs/PRD.md' -Kind 'artifact_ready' -From 'Susu' -To 'Rit' -Msg 'Round 3 Tie-Break passed: MVP scope locked'

# HR STAFFING: STUDIO LOUNGE & HR ENTRY DOOR
Send-Event -Agent 'Disha' -Role 'HR & Talent Provisioner' -Region 'lounge' -Kind 'dispatch' -From 'Rit' -To 'Disha' -Msg 'Running varena staff from PRD + ARCHITECTURE'
Send-Event -Agent 'Tejas' -Role 'AI & ML Integration Expert' -Region 'lounge' -Kind 'hired' -From 'Disha' -To 'Tejas' -Tool 'Hugging Face MCP' -ToolType 'mcp' -Msg 'Hired via HR Entry Door -> walking to Maker Lab'
Send-Event -Agent 'Ayush' -Role 'Web Frontend Engineer' -Region 'lounge' -Kind 'hired' -From 'Disha' -To 'Ayush' -Tool 'landing-page-design' -ToolType 'skill' -Msg 'Hired via HR Entry Door -> walking to Maker Lab'
Send-Event -Agent 'Chetas' -Role 'Backend Engineer' -Region 'lounge' -Kind 'hired' -From 'Disha' -To 'Chetas' -Tool 'Postgres/Supabase MCP' -ToolType 'mcp' -Msg 'Hired via HR Entry Door -> walking to Maker Lab'
Send-Event -Agent 'Sumedh' -Role 'Media & Assets Specialist' -Region 'lounge' -Kind 'hired' -From 'Disha' -To 'Sumedh' -Tool 'pptx' -ToolType 'skill' -Msg 'Hired for launch slides, PDFs & social animations'

# MODE 2: THE MAKER LAB
Send-Event -Agent 'Rit' -Role 'CEO & Orchestrator' -Region 'maker_lab' -Kind 'mode_changed' -Msg 'Entering Mode 2: Tinkering'
Send-Event -Agent 'Isha' -Role 'Product Designer (UI/UX)' -Region 'maker_lab' -Tool 'Figma MCP' -ToolType 'mcp' -Artifact 'docs/DESIGN.md' -Kind 'artifact_ready' -From 'Isha' -To 'Ayush' -Msg 'Tokens, edge states & WCAG AA/AAA ready'
Send-Event -Agent 'Prash' -Role 'Tech Lead / Architect' -Region 'maker_lab' -Tool 'Context7 MCP' -ToolType 'mcp' -Artifact 'docs/API.md' -Kind 'artifact_ready' -From 'Prash' -To 'Chetas' -Msg 'OpenAPI + Zod contracts locked'
Send-Event -Agent 'Tejas' -Role 'AI & ML Integration Expert' -Region 'maker_lab' -Status 'blocked' -Kind 'tool_blocked' -Tool 'Colab MCP' -ToolType 'mcp' -Msg 'Colab MCP disconnected - connect or use local ONNX fallback'
Send-Event -Agent 'Tejas' -Role 'AI & ML Integration Expert' -Region 'maker_lab' -Status 'active' -Tool 'Hugging Face CLI' -ToolType 'cli' -Artifact 'docs/AI_EVALS.md' -Kind 'artifact_ready' -From 'Tejas' -To 'Chetas' -Msg 'Fallback active: RAG pipeline + evals wired'
Send-Event -Agent 'Ayush' -Role 'Web Frontend Engineer' -Region 'maker_lab' -Tool 'Playwright MCP' -ToolType 'mcp' -Kind 'dispatch' -From 'Ayush' -To 'Vicky' -Msg 'Core web workflow built and verified'
Send-Event -Agent 'Chetas' -Role 'Backend Engineer' -Region 'maker_lab' -Tool 'Pytest/Vitest' -ToolType 'cli' -Artifact 'docs/API.md' -Kind 'artifact_ready' -From 'Chetas' -To 'Vicky' -Msg 'API + Auth + DPDP deletion ready for QA'

# MODE 3: QA TEST TRACK & SECURITY VAULT
Send-Event -Agent 'Rit' -Role 'CEO & Orchestrator' -Region 'qa_track' -Kind 'mode_changed' -Msg 'Entering Mode 3: Evaluation (Mandatory Alpha + Beta + Security)'
Send-Event -Agent 'Vicky' -Role 'Alpha QA & Test Architect' -Region 'qa_track' -Tool 'Optics Runner' -ToolType 'cli' -Kind 'dispatch' -From 'Vicky' -To 'Sarth' -Msg 'Optics Alpha PASS (XPath -> OCR recovery on 1 locator)'
Send-Event -Agent 'Sarth' -Role 'Beta & Chaos End-User' -Region 'qa_track' -Tool 'Optics Exploratory' -ToolType 'cli' -Artifact 'vdocs/EVAL_REPORT.md' -Kind 'artifact_ready' -From 'Sarth' -To 'Shardy' -Msg 'Black-box Beta complete: 0 blockers, clips saved'
Send-Event -Agent 'Shardy' -Role 'QA Lead & Security Auditor' -Region 'qa_track' -Status 'blocked' -Kind 'veto' -From 'Shardy' -To 'Chetas' -Tool 'ponytail-audit' -ToolType 'skill' -Artifact 'vdocs/AUDIT.md' -Msg 'MERGE VETO: 1 High - CORS allow_origins=* with credentials'
Send-Event -Agent 'Chetas' -Role 'Backend Engineer' -Region 'maker_lab' -Tool 'ponytail-review' -ToolType 'skill' -Kind 'artifact_ready' -From 'Chetas' -To 'Shardy' -Msg 'Approved fix applied: exact live domain allowlist'
Send-Event -Agent 'Shardy' -Role 'QA Lead & Security Auditor' -Region 'qa_track' -Status 'active' -Kind 'artifact_ready' -From 'Shardy' -To 'Prem' -Artifact 'vdocs/AUDIT.md' -Msg 'OWASP PASS: 0 Critical/High open - Shardy Gate OPEN'

# MODE 4: MISSION CONTROL
Send-Event -Agent 'Rit' -Role 'CEO & Orchestrator' -Region 'mission_control' -Kind 'mode_changed' -Msg 'Entering Mode 4: Launch Stage (GA)'
Send-Event -Agent 'Prem' -Role 'DevOps & SRE' -Region 'mission_control' -Tool 'GitHub Actions MCP' -ToolType 'mcp' -Kind 'dispatch' -From 'Prem' -To 'Hritik' -Msg 'Production live with Sentry alerting & rollback verified'
Send-Event -Agent 'Hritik' -Role 'Growth, Business & GTM' -Region 'mission_control' -Tool 'PostHog MCP' -ToolType 'mcp' -Artifact 'vdocs/GTM.md' -Kind 'artifact_ready' -From 'Hritik' -To 'Deven' -Msg 'Funnels, pricing & Product Hunt page live'
Send-Event -Agent 'Sumedh' -Role 'Media & Assets Specialist' -Region 'mission_control' -Tool 'FFmpeg CLI' -ToolType 'cli' -Kind 'artifact_ready' -From 'Sumedh' -To 'Deven' -Msg 'Launch deck (PPTX), PDF one-pager & 30s demo reel rendered'
Send-Event -Agent 'Deven' -Role 'Social Media & Trends' -Region 'mission_control' -Tool 'Firecrawl Trends' -ToolType 'mcp' -Kind 'dispatch' -From 'Deven' -To 'Rit' -Msg 'Launch thread + demo clip published across X & LinkedIn'

# WRAP-UP: SLEEP AGENTS TO LOUNGE / IDLE BENCH
foreach ($a in @('Harsh','Susu','Isha','Prash','Tejas','Ayush','Chetas','Vicky','Sarth','Shardy','Prem','Hritik','Deven','Sumedh')) {
    Send-Event -Agent $a -Role 'Studio Agent' -Region 'lounge' -Status 'idle' -Kind 'dispatch' -Msg 'Task complete -> returning to Lounge'
}

Write-Host "`n=== DEMO COMPLETE ===" -ForegroundColor Green
