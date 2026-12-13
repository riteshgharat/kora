// varena v2.0 — Hybrid Illustrated Architectural Studio UI (< 18 MB RAM)
// Layer 1: Pre-rendered 1920x1080 Light & Dark WebP architectural backdrops (GPU drawImage)
// Layer 2: Hand-inked procedural character sprites + SVG Character Customizer
// Layer 3: Live Canvas overlays (Debate arcs, floating [MCP]/[CLI] badges, Shardy's Gate pulse, Artifact packets)

const WORLD_W = 1920;
const WORLD_H = 1080;
const MAX_RING = 200;
const SKIN_TONES = ["#fde8d7", "#f4cfa8", "#d59b6a", "#b87b4b", "#8d5524", "#6b3e26"];
const HAIR_COLORS = ["#1f1b18", "#3b2a22", "#5c3a21", "#8b5a2b", "#6b7280", "#d97706"];
const OUTFIT_COLORS = ["#3b6ea5", "#d97757", "#10b981", "#7c3aed", "#c8a97e", "#e11d48"];
const HAIR_STYLES = ["short", "quiff", "curly", "coils", "bob", "bun", "cap"];
const OUTFIT_STYLES = ["sweater", "hoodie", "blazer", "tee"];
const PROFILE_STORE_KEY = "varena_custom_profiles_v3";
const avatarImgCache = new Map();
const headSvgCache = new Map();

// High-Res 2720x1530 illustrated studio backdrops (razor-sharp up to 250% zoom)
const bgImages = { light: new Image(), dark: new Image() };
bgImages.light.src = "studio-light.webp";
bgImages.dark.src = "studio-dark.webp";

function loadSavedProfiles() {
  try { return JSON.parse(localStorage.getItem(PROFILE_STORE_KEY) || "{}"); } catch { return {}; }
}
function saveProfileLocal(agentId, profile) {
  if (!agentId) return;
  const all = loadSavedProfiles();
  all[agentId.toLowerCase()] = { ...profile };
  try { localStorage.setItem(PROFILE_STORE_KEY, JSON.stringify(all)); } catch {}
}
function getAvatarImage(url) {
  if (!url) return null;
  if (!avatarImgCache.has(url)) {
    const img = new Image();
    img.src = url;
    avatarImgCache.set(url, img);
  }
  const img = avatarImgCache.get(url);
  return img.complete && img.naturalWidth > 0 ? img : null;
}

// High-DPI SVG Head cache (160x160 vector rasterization -> 5.7x supersampled on floorplan)
function getHeadSpriteImage(profile) {
  const key = JSON.stringify([
    profile.gender, profile.skin, profile.hair, profile.hairStyle,
    !!profile.glasses, !!profile.headphones, !!profile.beard, profile.expression
  ]);
  if (!headSvgCache.has(key)) {
    const svgStr = buildCharacterSVG(profile, "head");
    const img = new Image();
    img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svgStr);
    if (headSvgCache.size > 120) headSvgCache.clear();
    headSvgCache.set(key, img);
  }
  const img = headSvgCache.get(key);
  return img.complete && img.naturalWidth > 0 ? img : null;
}

// Exact pixel-aligned coordinates on the 1920x1080 studio-light.webp / studio-dark.webp artwork
const ROOMS = {
  war_room: {
    id: "war_room", label: "1. THE WAR ROOM (Round-Table)", mode: "roundtable", modeNum: 1,
    tableCx: 555, tableCy: 452,
    desks: [
      { x: 555, y: 398 }, { x: 488, y: 412 }, { x: 624, y: 412 },
      { x: 452, y: 448 }, { x: 655, y: 448 }, { x: 486, y: 488 },
      { x: 555, y: 502 }, { x: 622, y: 488 }
    ],
    door: { x: 760, y: 495 }
  },
  maker_lab: {
    id: "maker_lab", label: "2. THE MAKER LAB (Tinkering)", mode: "tinkering", modeNum: 2,
    desks: [
      { x: 1198, y: 404 }, // Isha Drafting Desk
      { x: 1312, y: 466 }, // Ayush
      { x: 1376, y: 498 }, // Chetas
      { x: 1500, y: 405 }, // Tejas AI Rack
      { x: 1560, y: 438 }, // Mohit / Gurya / Vish
      { x: 1378, y: 428 }
    ],
    door: { x: 1160, y: 495 }
  },
  qa_track: {
    id: "qa_track", label: "3. QA TEST TRACK & SECURITY VAULT (Evaluation)", mode: "evaluation", modeNum: 3,
    gate: { x: 1156, y: 835 },
    desks: [
      { x: 1425, y: 835 }, // Vicky
      { x: 1485, y: 762 }, // Sarth
      { x: 1562, y: 805 }, // Shardy
      { x: 1350, y: 810 }
    ],
    door: { x: 1160, y: 695 }
  },
  mission_control: {
    id: "mission_control", label: "4. MISSION CONTROL (Launch)", mode: "launch", modeNum: 4,
    desks: [
      { x: 382, y: 795 }, // Prem
      { x: 555, y: 776 }, // Hritik
      { x: 718, y: 842 }, // Deven / Sumedh
      { x: 495, y: 868 }
    ],
    door: { x: 760, y: 695 }
  },
  lounge: {
    id: "lounge", label: "STUDIO LOUNGE & HR", mode: "overview", modeNum: 0,
    cx: 960, cy: 610,
    desks: [
      { x: 1018, y: 615 }, { x: 1098, y: 618 }, { x: 1012, y: 672 },
      { x: 1096, y: 678 }, { x: 865, y: 646 }, { x: 894, y: 634 }
    ],
    hrDoor: { x: 960, y: 792 }
  }
};

const REGION_CAMERAS = {
  overview:        { cx: 960, cy: 560, zoom: 0.78 },
  war_room:        { cx: 555, cy: 415, zoom: 1.52 },
  maker_lab:       { cx: 1365, cy: 415, zoom: 1.52 },
  qa_track:        { cx: 1365, cy: 765, zoom: 1.52 },
  mission_control: { cx: 555, cy: 765, zoom: 1.52 }
};


function createDefaultAgents() {
  const saved = loadSavedProfiles();
  const mk = (id, name, role, region, status, hair, outfit, glasses, expr, style, tools, extra = {}) => {
    const baseProfile = {
      gender: extra.gender || "male",
      skin: extra.skin || "#d59b6a",
      hair,
      hairStyle: extra.hairStyle || "short",
      outfit,
      outfitStyle: extra.outfitStyle || "sweater",
      glasses,
      headphones: !!extra.headphones,
      beard: !!extra.beard,
      avatarUrl: "",
      expression: expr,
      style,
      tone: 50
    };
    const merged = saved[id.toLowerCase()] ? { ...baseProfile, ...saved[id.toLowerCase()] } : baseProfile;
    return {
      id, name, role, region, status,
      profile: merged,
      system_prompt: `${role} in the varena studio. Follows karpathy-guidelines, ponytail-review, and caveman-protocol.`,
      tools: tools.map(([n, t]) => ({ name: n, type: t })),
      last_msg: status === "active" ? `Working in ${region.replace("_", " ")}` : "Resting in Studio Lounge"
    };
  };
  return [
    mk("rit", "Rit", "CEO & Orchestrator", "war_room", "active", "#1f1b18", "#3b6ea5", false, "Collaborative", "Pragmatic", [["cavecrew", "skill"], ["GitHub MCP", "mcp"]], { gender: "male", skin: "#d59b6a", hairStyle: "quiff", outfitStyle: "blazer", beard: true }),
    mk("raj", "Raj", "CFO & FinOps Manager", "war_room", "active", "#3b2a22", "#6b7280", true, "Analytical", "Strict", [["Budget Ledger", "cli"], ["caveman", "skill"]], { gender: "male", skin: "#b87b4b", hairStyle: "short", outfitStyle: "blazer" }),
    mk("harsh", "Harsh", "Deep Research & Strategy", "war_room", "active", "#3b2a22", "#d97757", false, "Focused", "Analytical", [["Firecrawl MCP", "mcp"], ["find-skills", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "curly", outfitStyle: "sweater", beard: true }),
    mk("susu", "Susu", "Product Manager", "war_room", "active", "#1f1b18", "#7c3aed", false, "Collaborative", "Pragmatic", [["Notion MCP", "mcp"], ["goal-loop-me", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "quiff", outfitStyle: "blazer" }),
    mk("isha", "Isha", "Product Designer (UI/UX)", "war_room", "active", "#5c3a21", "#c8a97e", true, "Creative", "Creative", [["Stitch MCP", "mcp"], ["impeccable-design", "skill"]], { gender: "female", skin: "#fde8d7", hairStyle: "curly", outfitStyle: "sweater" }),
    mk("prash", "Prash", "Tech Lead / Architect", "war_room", "active", "#1f1b18", "#10b981", false, "Focused", "Pragmatic", [["Context7 MCP", "mcp"], ["karpathy-guidelines", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "short", outfitStyle: "hoodie", beard: true }),
    mk("shardy", "Shardy", "QA Lead & Security Auditor", "qa_track", "active", "#1f1b18", "#e11d48", true, "Focused", "Strict", [["Playwright MCP", "mcp"], ["ponytail-audit", "skill"]], { gender: "male", skin: "#f4cfa8", hairStyle: "short", outfitStyle: "blazer", beard: true }),
    mk("disha", "Disha", "HR & Talent Provisioner", "lounge", "active", "#1f1b18", "#10b981", true, "Collaborative", "Pragmatic", [["find-skills", "skill"], ["varena HR CLI", "cli"]], { gender: "female", skin: "#d59b6a", hairStyle: "coils", outfitStyle: "sweater" }),
    mk("hritik", "Hritik", "Growth, Business & GTM", "mission_control", "idle", "#3b2a22", "#d97757", false, "Collaborative", "Creative", [["PostHog MCP", "mcp"], ["caveman", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "quiff", outfitStyle: "blazer" }),
    mk("deven", "Deven", "Social Media & Trend Strategist", "mission_control", "idle", "#1f1b18", "#7c3aed", false, "Creative", "Creative", [["Firecrawl MCP", "mcp"], ["FFmpeg CLI", "cli"]], { gender: "male", skin: "#f4cfa8", hairStyle: "cap", outfitStyle: "hoodie", headphones: true }),
    mk("sumedh", "Sumedh", "Media, Assets & Document Specialist", "mission_control", "idle", "#3b2a22", "#d97757", false, "Creative", "Creative", [["FFmpeg CLI", "cli"], ["canvas-design", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "curly", outfitStyle: "sweater" }),
    mk("tejas", "Tejas", "AI & ML Integration Expert", "maker_lab", "idle", "#1f1b18", "#3b6ea5", false, "Focused", "Analytical", [["Hugging Face CLI", "cli"], ["Kaggle CLI", "cli"]], { gender: "male", skin: "#d59b6a", hairStyle: "quiff", outfitStyle: "hoodie", headphones: true }),
    mk("vish", "Vish", "Blockchain & Web3 Expert", "maker_lab", "idle", "#1f1b18", "#10b981", false, "Neutral", "Strict", [["Foundry CLI", "cli"], ["Slither CLI", "cli"]], { gender: "male", skin: "#b87b4b", hairStyle: "cap", outfitStyle: "hoodie" }),
    mk("chetas", "Chetas", "Backend Engineer", "maker_lab", "idle", "#1f1b18", "#10b981", false, "Focused", "Pragmatic", [["Postgres / Supabase MCP", "mcp"], ["Docker CLI", "cli"]], { gender: "male", skin: "#d59b6a", hairStyle: "short", outfitStyle: "hoodie", beard: true }),
    mk("ayush", "Ayush", "Web Frontend Engineer", "maker_lab", "idle", "#1f1b18", "#d97757", false, "Focused", "Creative", [["Playwright MCP", "mcp"], ["Context7 MCP", "mcp"]], { gender: "male", skin: "#f4cfa8", hairStyle: "curly", outfitStyle: "tee", headphones: true }),
    mk("mohit", "Mohit", "Cross-Platform App Engineer", "maker_lab", "idle", "#3b2a22", "#3b6ea5", false, "Neutral", "Pragmatic", [["Flutter CLI", "cli"], ["Context7 MCP", "mcp"]], { gender: "male", skin: "#d59b6a", hairStyle: "short", outfitStyle: "tee" }),
    mk("gurya", "Gurya", "Native & Desktop Engineer", "maker_lab", "idle", "#3b2a22", "#6b7280", true, "Focused", "Strict", [["Stitch MCP", "mcp"], ["Context7 MCP", "mcp"]], { gender: "male", skin: "#b87b4b", hairStyle: "short", outfitStyle: "sweater", beard: true }),
    mk("vicky", "Vicky", "Alpha QA & Test Architect", "qa_track", "idle", "#3b2a22", "#7c3aed", false, "Focused", "Strict", [["Optics CLI", "cli"], ["webapp-testing", "skill"]], { gender: "male", skin: "#d59b6a", hairStyle: "quiff", outfitStyle: "sweater" }),
    mk("sarth", "Sarth", "Beta & Chaos End-User", "qa_track", "idle", "#1f1b18", "#3b6ea5", false, "Creative", "Caveman", [["Optics CLI", "cli"], ["Playwright MCP", "mcp"]], { gender: "male", skin: "#d59b6a", hairStyle: "cap", outfitStyle: "tee", headphones: true }),
    mk("prem", "Prem", "DevOps & SRE", "mission_control", "idle", "#1f1b18", "#3b6ea5", false, "Focused", "Pragmatic", [["Docker CLI", "cli"], ["GitHub CLI", "cli"]], { gender: "male", skin: "#b87b4b", hairStyle: "short", outfitStyle: "hoodie", headphones: true })
  ];
}

function createDefaultTools() {
  return [
    { name: "Stitch MCP", type: "mcp", min_mode: "hackathon", fallback: "docs/DESIGN.md + HTML wireframe", status: "OK (Native)", agents: ["isha", "ayush", "mohit", "gurya"] },
    { name: "Varena Question MCP", type: "mcp", min_mode: "hackathon", command: "varena", fallback: "Structured chat MCQ", status: "OK (Native)", agents: ["rit", "susu", "isha", "prash", "disha", "shardy", "raj"] },
    { name: "Context7 MCP", type: "mcp", min_mode: "hackathon", fallback: "Local framework docs", status: "OK (Native)", agents: ["prash", "tejas", "ayush", "mohit"] },
    { name: "Postgres / Supabase MCP", type: "mcp", min_mode: "mvp", fallback: "SQLite local", status: "OK (Native)", agents: ["prash", "chetas"] },
    { name: "Firecrawl MCP", type: "mcp", min_mode: "mvp", fallback: "Playwright MCP", status: "OK (Native)", agents: ["harsh", "isha", "prash", "ayush", "tejas", "hritik", "deven"] },
    { name: "Playwright MCP", type: "mcp", min_mode: "hackathon", command: "npx", fallback: "Local headless browser", status: "OK (Native)", agents: ["isha", "shardy", "ayush", "sarth", "harsh"] },
    { name: "Hugging Face CLI", type: "cli", min_mode: "hackathon", command: "huggingface-cli", fallback: "Local ONNX / scikit-learn", status: "ON_DEMAND", agents: ["tejas"] },
    { name: "Optics CLI", type: "cli", min_mode: "hackathon", command: "optics", fallback: "Playwright / Gradle test", status: "FALLBACK", agents: ["vicky", "sarth"] },
    { name: "FFmpeg CLI", type: "cli", min_mode: "hackathon", command: "ffmpeg", fallback: "Static PNG/SVG assets", status: "OK (Native)", agents: ["deven", "sumedh"] },
    { name: "ponytail-audit", type: "skill", min_mode: "hackathon", fallback: "Manual checklist", status: "OK (Native)", agents: ["shardy", "prash", "isha", "prem"] },
    { name: "karpathy-guidelines", type: "skill", min_mode: "hackathon", fallback: "Core rules", status: "OK (Native)", agents: ["prash", "ayush", "chetas", "tejas"] },
    { name: "caveman", type: "skill", min_mode: "hackathon", fallback: "Concise prose", status: "OK (Native)", agents: ["rit", "raj", "harsh", "susu", "hritik", "deven"] }
  ];
}

const appState = {
  theme: localStorage.getItem("varena_theme") || "light",
  activeView: "arena",
  activeRegion: "overview",
  autoFollow: true,
  activeMode: "roundtable",
  projectMode: "mvp",
  estSpend: 1.40,
  gateStatus: "pass",
  projects: [{ name: "varena-workspace", path: "." }],
  activeRoot: ".",
  agents: createDefaultAgents(),
  sprites: new Map(),
  packets: [],
  events: [],
  tasks: [
    { id: "t1", title: "Scope MVP & competitor teardown", column: "1. Round-Table", owner: "Susu", artifact: "PRD.md" },
    { id: "t2", title: "Design tokens & anti-slop audit", column: "2. Tinkering", owner: "Isha", artifact: "DESIGN.md" },
    { id: "t3", title: "Lock OpenAPI + Zod schema contracts", column: "2. Tinkering", owner: "Prash", artifact: "API.md" },
    { id: "t4", title: "Run Optics fallback & OWASP gate", column: "3. Evaluation", owner: "Shardy", artifact: "AUDIT.md" },
    { id: "t5", title: "Deploy staging + Product Hunt kit", column: "4. Launch", owner: "Prem", artifact: "GTM.md" }
  ],
  auditSummary: { passed: 18, failed: 1, cant_verify: 0, critical_open: 0 },
  recordings: [],
  toolsRegistry: createDefaultTools(),
  selectedToolName: "Stitch MCP",
  selectedAgentId: null,
  routing: null,
  questions: [],
  activeQuestion: null,
  dismissedQuestionIds: new Set(),
  selectedQuestionOptionIds: new Set(),
  commsOpen: true,
  wsConnected: false
};

const cam = {
  cx: 960, cy: 560, zoom: 0.78,
  targetCx: 960, targetCy: 560, targetZoom: 0.78,
  lerping: false, dragging: false, lastX: 0, lastY: 0
};

const $ = (id) => document.getElementById(id);
const canvas = $("studioCanvas");
const ctx = canvas.getContext("2d");
let rafId = null;
let lastFrameTs = 0;

function computeFitZoom() {
  const rect = $("arenaStage").getBoundingClientRect();
  return Math.min(rect.width / WORLD_W, rect.height / WORLD_H) * 1.04;
}

function syncSprites() {
  const counts = { war_room: 0, maker_lab: 0, qa_track: 0, mission_control: 0, lounge: 0 };
  appState.agents.forEach((a) => {
    const reg = a.status === "idle" ? "lounge" : (ROOMS[a.region] ? a.region : "lounge");
    const room = ROOMS[reg];
    const deskIdx = counts[reg] % room.desks.length;
    counts[reg]++;
    const dest = room.desks[deskIdx];
    const existing = appState.sprites.get(a.id);
    if (!existing) {
      appState.sprites.set(a.id, {
        x: dest.x, y: dest.y, destX: dest.x, destY: dest.y,
        waypoints: [], region: reg, phaseOffset: Math.random() * Math.PI * 2
      });
    } else if (existing.region !== reg) {
      const wps = [];
      if (ROOMS[existing.region]?.door) wps.push(ROOMS[existing.region].door);
      wps.push({ x: ROOMS.lounge.cx, y: ROOMS.lounge.cy });
      if (room.door) wps.push(room.door);
      wps.push({ x: dest.x, y: dest.y });
      existing.waypoints = wps;
      existing.destX = dest.x;
      existing.destY = dest.y;
      existing.region = reg;
    } else {
      existing.destX = dest.x;
      existing.destY = dest.y;
    }
  });
}

function spawnHiredWalk(agent) {
  const sp = appState.sprites.get(agent.id);
  if (!sp) return;
  const targetRoom = ROOMS[agent.region] || ROOMS.maker_lab;
  sp.x = ROOMS.lounge.hrDoor.x;
  sp.y = ROOMS.lounge.hrDoor.y + 26;
  sp.waypoints = [
    { x: ROOMS.lounge.hrDoor.x, y: ROOMS.lounge.hrDoor.y - 45 },
    { x: ROOMS.lounge.cx, y: ROOMS.lounge.cy },
    ...(targetRoom.door ? [targetRoom.door] : []),
    { x: sp.destX, y: sp.destY }
  ];
}

function findAgentByRef(ref) {
  const key = String(ref || "").trim().toLowerCase();
  if (!key) return null;
  return appState.agents.find(a =>
    String(a.id || "").toLowerCase() === key || String(a.name || "").toLowerCase() === key
  ) || null;
}

function packetColorForKind(kind) {
  switch (String(kind || "").toLowerCase()) {
    case "brief": return "#0284c7";
    case "handoff": return "#4f46e5";
    case "escalation": return "#d97706";
    case "veto": return "#dc2626";
    case "signoff": return "#059669";
    default: return "#3b82f6";
  }
}

function spawnArtifactPacket(fromName, toName, label, kind = "") {
  const fromA = findAgentByRef(fromName);
  const toA = findAgentByRef(toName);
  if (!fromA || !toA) return;
  const s1 = appState.sprites.get(fromA.id);
  const s2 = appState.sprites.get(toA.id);
  if (!s1 || !s2) return;
  appState.packets.push({
    fromX: s1.x, fromY: s1.y - 22, toX: s2.x, toY: s2.y - 22,
    label: label || kind || "msg",
    kind: kind || "dispatch",
    t: 0
  });
  if (appState.autoFollow && s1.region !== s2.region) focusCamera("overview", true);
}

function focusCamera(regionKey, isAuto = false) {
  const preset = REGION_CAMERAS[regionKey] || REGION_CAMERAS.overview;
  appState.activeRegion = regionKey;
  cam.targetCx = preset.cx;
  cam.targetCy = preset.cy;
  cam.targetZoom = regionKey === "overview" ? computeFitZoom() : preset.zoom;
  cam.lerping = true;
  if (!isAuto) setAutoFollow(false);
  document.querySelectorAll(".region-pill").forEach(p => {
    p.classList.toggle("active", p.dataset.region === regionKey);
  });
  updateRoomBanner();
}

function setAutoFollow(on) {
  appState.autoFollow = on;
  $("autoFollowBtn").classList.toggle("on", on);
  $("autoFollowLabel").textContent = `Auto-Follow: ${on ? "ON" : "OFF"}`;
}

function updateRoomBanner() {
  const banner = $("roomBanner");
  const debate = $("debateBar");
  if (appState.activeRegion === "overview") {
    banner.classList.add("hidden");
    return;
  }
  const r = ROOMS[appState.activeRegion];
  if (!r) return;
  banner.classList.remove("hidden");
  $("roomBannerTitle").textContent = `${r.label} — Active Mode ${r.modeNum}`;
  debate.classList.toggle("hidden", r.id !== "war_room");
}

function resizeCanvas() {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const rect = $("arenaStage").getBoundingClientRect();
  canvas.width = Math.max(1, Math.floor(rect.width * dpr));
  canvas.height = Math.max(1, Math.floor(rect.height * dpr));
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  if (appState.activeRegion === "overview" && !cam.dragging) {
    cam.zoom = computeFitZoom();
    cam.targetZoom = cam.zoom;
    $("zoomPct").textContent = `${Math.round(cam.zoom * 100)}%`;
  }
}

// --- LAYER 2: HYBRID CHARACTER (Clean Animated Canvas Body + Supersampled SVG Head) ---
function drawIllustratedSprite(agent, sp, dark, now) {
  const p = {
    gender: "male", skin: "#d59b6a", hair: "#1f1b18", hairStyle: "short",
    outfit: "#3b6ea5", outfitStyle: "sweater",
    glasses: false, headphones: false, beard: false, avatarUrl: "",
    expression: "Neutral",
    ...(agent.profile || {})
  };
  const isWalking = sp.waypoints.length > 0;
  const bob = agent.status === "active"
    ? Math.sin(now * (isWalking ? 0.016 : 0.007) + sp.phaseOffset) * (isWalking ? 3.5 : 1.6)
    : Math.sin(now * 0.002 + sp.phaseOffset) * 0.7;

  const x = sp.x;
  const y = sp.y + bob;
  const ink = "#262a30";

  // 1. Soft contact shadow
  ctx.beginPath();
  ctx.ellipse(x, sp.y + 18, 15, 5.5, 0, 0, Math.PI * 2);
  ctx.fillStyle = dark ? "rgba(0,0,0,0.52)" : "rgba(45,49,56,0.18)";
  ctx.fill();

  // 2. Animated legs (previous version's clean proportions)
  const stride = isWalking ? Math.sin(now * 0.018 + sp.phaseOffset) * 4 : 0;
  ctx.strokeStyle = ink;
  ctx.lineWidth = 4.2;
  ctx.lineCap = "round";
  ctx.beginPath();
  ctx.moveTo(x - 4, y + 10); ctx.lineTo(x - 5 - stride, y + 18);
  ctx.moveTo(x + 4, y + 10); ctx.lineTo(x + 5 + stride, y + 18);
  ctx.stroke();

  // 3. Torso / Outfit (clean rounded sweater/hoodie/blazer/tee)
  ctx.fillStyle = p.outfit || "#3b6ea5";
  ctx.strokeStyle = ink;
  ctx.lineWidth = 1.9;
  ctx.beginPath();
  ctx.roundRect(x - 11.5, y - 6, 23, 19, p.outfitStyle === "blazer" ? 5 : 8);
  ctx.fill(); ctx.stroke();

  // Outfit collar/detail accents
  if (p.outfitStyle === "blazer") {
    ctx.fillStyle = "#f8fafc";
    ctx.beginPath();
    ctx.moveTo(x - 4, y - 6); ctx.lineTo(x, y + 3.5); ctx.lineTo(x + 4, y - 6);
    ctx.closePath(); ctx.fill(); ctx.stroke();
  } else if (p.outfitStyle === "hoodie") {
    ctx.strokeStyle = "rgba(255,255,255,0.82)";
    ctx.lineWidth = 1.3;
    ctx.beginPath();
    ctx.moveTo(x - 3, y - 5); ctx.lineTo(x - 3, y + 4);
    ctx.moveTo(x + 3, y - 5); ctx.lineTo(x + 3, y + 4);
    ctx.stroke();
  } else if (p.outfitStyle === "sweater") {
    ctx.strokeStyle = "rgba(255,255,255,0.4)";
    ctx.lineWidth = 1.4;
    ctx.beginPath();
    ctx.arc(x, y - 5.5, 4.8, 0.15 * Math.PI, 0.85 * Math.PI);
    ctx.stroke();
  }

  // 4. Subtle animated typing arms when active
  const armWave = agent.status === "active" ? Math.sin(now * 0.012 + sp.phaseOffset) * 1.8 : 0;
  ctx.strokeStyle = ink;
  ctx.lineWidth = 2.2;
  ctx.beginPath();
  ctx.moveTo(x - 10, y - 1); ctx.lineTo(x - 14, y + 6 + armWave);
  ctx.moveTo(x + 10, y - 1); ctx.lineTo(x + 14, y + 6 - armWave);
  ctx.stroke();

  // 5. Detailed Supersampled SVG Head (or custom uploaded avatar) anchored cleanly on neck
  const customImg = p.avatarUrl ? getAvatarImage(p.avatarUrl) : null;
  if (customImg) {
    ctx.save();
    ctx.beginPath();
    ctx.arc(x, y - 17, 13, 0, Math.PI * 2);
    ctx.clip();
    ctx.drawImage(customImg, x - 13, y - 30, 26, 26);
    ctx.restore();
    ctx.beginPath();
    ctx.arc(x, y - 17, 13, 0, Math.PI * 2);
    ctx.strokeStyle = ink;
    ctx.lineWidth = 1.8;
    ctx.stroke();
  } else {
    const headImg = getHeadSpriteImage(p);
    if (headImg) {
      // 160x160 SVG head drawn into 30x30 world units -> razor-sharp at 250% zoom
      ctx.drawImage(headImg, x - 15, y - 32.5, 30, 30);
    }
  }

  // 6. Status indicator orb
  if (agent.status !== "idle") {
    ctx.beginPath();
    ctx.arc(x + 13.5, y - 26, 4.3, 0, Math.PI * 2);
    ctx.fillStyle = agent.status === "blocked" ? "#f59e0b" : "#10b981";
    ctx.fill();
    ctx.strokeStyle = "#ffffff";
    ctx.lineWidth = 1.5;
    ctx.stroke();
  }

  // 7. Crisp Name Pill
  ctx.font = "700 12px -apple-system, BlinkMacSystemFont, sans-serif";
  ctx.textAlign = "center";
  const tw = ctx.measureText(agent.name).width + 14;
  ctx.fillStyle = dark ? "rgba(18, 24, 32, 0.90)" : "rgba(255, 255, 255, 0.95)";
  ctx.strokeStyle = agent.id === appState.selectedAgentId ? "#38bdf8" : (dark ? "#475569" : "#2d3138");
  ctx.lineWidth = agent.id === appState.selectedAgentId ? 2 : 1.1;
  ctx.beginPath();
  ctx.roundRect(x - tw / 2, sp.y + 21, tw, 18, 6);
  ctx.fill(); ctx.stroke();
  ctx.fillStyle = dark ? "#f1f5f9" : "#1e293b";
  ctx.fillText(agent.name, x, sp.y + 33.5);

  // 8. Blocked amber action badge
  if (agent.status === "blocked") {
    const bw = 122;
    ctx.fillStyle = "#fef3c7";
    ctx.strokeStyle = "#f59e0b";
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.roundRect(x - bw / 2, y - 52, bw, 20, 6);
    ctx.fill(); ctx.stroke();
    ctx.fillStyle = "#92400e";
    ctx.font = "700 9.5px monospace";
    ctx.fillText("🔌 Connect / Fallback", x, y - 38.5);
  }
}

// --- LAYER 3: LIVE DYNAMIC CANVAS OVERLAYS ---
function drawLiveOverlays(dark, now) {
  // 1. War Room 3-Round Glowing Debate Arcs
  if (appState.activeMode === "roundtable" || appState.activeRegion === "war_room") {
    const { tableCx, tableCy } = ROOMS.war_room;
    ctx.save();
    ctx.setLineDash([6, 6]);
    ctx.lineDashOffset = -(now * 0.035);
    ctx.strokeStyle = "#f59e0b";
    ctx.lineWidth = 2.4;
    ctx.beginPath();
    ctx.ellipse(tableCx, tableCy, 76, 36, 0, 0.15, Math.PI * 1.88);
    ctx.stroke();
    ctx.restore();
  }

  // 2. Maker Lab Floating [MCP] [CLI] [Zod] [API] Badges
  const badges = [
    { txt: "MCP", x: 1475, y: 315, bg: "#fef3c7", fg: "#b45309" },
    { txt: "CLI", x: 1525, y: 340, bg: "#d1fae5", fg: "#047857" },
    { txt: "Zod", x: 1570, y: 365, bg: "#dbeafe", fg: "#1d4ed8" },
    { txt: "API", x: 1612, y: 390, bg: "#ede9fe", fg: "#6d28d9" }
  ];
  badges.forEach((b, idx) => {
    const bob = Math.sin(now * 0.003 + idx) * 3;
    ctx.fillStyle = dark ? "rgba(22, 29, 37, 0.92)" : b.bg;
    ctx.strokeStyle = b.fg;
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.roundRect(b.x - 20, b.y - 11 + bob, 40, 22, 6);
    ctx.fill(); ctx.stroke();
    ctx.fillStyle = dark ? "#f8fafc" : b.fg;
    ctx.font = "700 10.5px monospace";
    ctx.textAlign = "center";
    ctx.fillText(b.txt, b.x, b.y + 3.5 + bob);
  });

  // 3. Shardy's Gate Pulsing Aura Overlay (Emerald PASS / Red VETO)
  const { x: gx, y: gy } = ROOMS.qa_track.gate;
  const isVeto = appState.gateStatus === "veto";
  const pulse = 0.45 + 0.45 * Math.sin(now * (isVeto ? 0.01 : 0.005));
  const color = isVeto ? "rgba(239, 68, 68," : "rgba(16, 185, 129,";
  const grad = ctx.createRadialGradient(gx, gy, 8, gx, gy, 62);
  grad.addColorStop(0, `${color} ${0.42 * pulse})`);
  grad.addColorStop(1, `${color} 0)`);
  ctx.fillStyle = grad;
  ctx.beginPath();
  ctx.arc(gx, gy, 62, 0, Math.PI * 2);
  ctx.fill();
}

// --- MAIN 60FPS RENDER LOOP (Pauses when tab is hidden) ---
function tick(now) {
  if (document.visibilityState === "hidden") {
    rafId = null;
    return;
  }
  const dt = Math.min(0.05, (now - lastFrameTs) / 1000 || 0.016);
  lastFrameTs = now;

  if (cam.lerping) {
    const ease = 1 - Math.pow(0.001, dt);
    cam.cx += (cam.targetCx - cam.cx) * ease;
    cam.cy += (cam.targetCy - cam.cy) * ease;
    cam.zoom += (cam.targetZoom - cam.zoom) * ease;
    if (Math.abs(cam.cx - cam.targetCx) < 0.5 && Math.abs(cam.zoom - cam.targetZoom) < 0.002) {
      cam.cx = cam.targetCx; cam.cy = cam.targetCy; cam.zoom = cam.targetZoom;
      cam.lerping = false;
    }
    $("zoomPct").textContent = `${Math.round(cam.zoom * 100)}%`;
  }

  const walkSpeed = 220;
  appState.sprites.forEach((sp) => {
    if (sp.waypoints.length > 0) {
      const wp = sp.waypoints[0];
      const dx = wp.x - sp.x, dy = wp.y - sp.y;
      const dist = Math.hypot(dx, dy);
      if (dist < 5) {
        sp.x = wp.x; sp.y = wp.y;
        sp.waypoints.shift();
      } else {
        sp.x += (dx / dist) * walkSpeed * dt;
        sp.y += (dy / dist) * walkSpeed * dt;
      }
    }
  });

  appState.packets = appState.packets.filter((pk) => {
    pk.t += dt * 0.55;
    return pk.t < 1;
  });

  if (appState.activeView === "arena") renderStudioFrame(now);
  rafId = requestAnimationFrame(tick);
}

function renderStudioFrame(now) {
  const rect = $("arenaStage").getBoundingClientRect();
  ctx.clearRect(0, 0, rect.width, rect.height);
  const dark = appState.theme === "dark";
  const img = dark ? bgImages.dark : bgImages.light;

  ctx.save();
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = "high";
  ctx.translate(rect.width / 2, rect.height / 2 + 12);
  ctx.scale(cam.zoom, cam.zoom);
  ctx.translate(-cam.cx, -cam.cy);

  // Layer 1: Full-Resolution 2720x1530 Illustrated Architectural Studio Backdrop
  if (img.complete && img.naturalWidth > 0) {
    ctx.drawImage(img, 0, 0, WORLD_W, WORLD_H);
  }

  // Layer 3a: Live architectural overlays (debate arcs, badges, Shardy's Gate aura)
  drawLiveOverlays(dark, now);

  // Layer 2: Depth-sorted illustrated agent sprites
  const visible = appState.agents
    .map(a => ({ a, sp: appState.sprites.get(a.id) }))
    .filter(x => x.sp)
    .sort((u, v) => u.sp.y - v.sp.y);
  visible.forEach(({ a, sp }) => drawIllustratedSprite(a, sp, dark, now));

  // Layer 3b: Gliding artifact packets
  appState.packets.forEach((pk) => {
    const t = pk.t;
    const x = pk.fromX + (pk.toX - pk.fromX) * t;
    const y = pk.fromY + (pk.toY - pk.fromY) * t - Math.sin(t * Math.PI) * 44;
    ctx.fillStyle = packetColorForKind(pk.kind);
    ctx.strokeStyle = "#ffffff";
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.roundRect(x - 32, y - 11, 64, 22, 6);
    ctx.fill(); ctx.stroke();
    ctx.fillStyle = "#ffffff";
    ctx.font = "700 10px monospace";
    ctx.textAlign = "center";
    ctx.fillText(String(pk.label || "").slice(0, 10), x, y + 3.5);
  });

  ctx.restore();
}

// --- MODULAR HAND-INKED SVG CHARACTER ENGINE (Portrait & Supersampled Floorplan Sprite) ---
function buildCharacterSVG(profile = {}, mode = "portrait") {
  if (mode === "portrait" && profile.avatarUrl) {
    return `<img src="${profile.avatarUrl}" alt="Custom Agent Avatar" />`;
  }
  const gender = profile.gender || "male";
  const isFemale = gender === "female";
  const skin = profile.skin || (isFemale ? "#fde8d7" : "#d59b6a");
  const hair = profile.hair || "#1f1b18";
  const hstyle = profile.hairStyle || (isFemale ? "curly" : "short");
  const outfit = profile.outfit || "#3b6ea5";
  const ostyle = profile.outfitStyle || "sweater";
  const expr = profile.expression || "Creative";
  const ink = "#24292f";

  // Facial expressions
  const mouth = expr === "Focused"
    ? `<path d="M45 67 L55 67" fill="none" stroke="${profile.beard ? "#f8fafc" : ink}" stroke-width="2" stroke-linecap="round"/>`
    : expr === "Collaborative"
    ? `<path d="M42 63 Q50 73 58 63" fill="none" stroke="${profile.beard ? "#f8fafc" : ink}" stroke-width="2.1" stroke-linecap="round"/>`
    : expr === "Creative"
    ? `<path d="M43 64 Q50 70 57 64" fill="none" stroke="${profile.beard ? "#f8fafc" : ink}" stroke-width="2" stroke-linecap="round"/>`
    : `<path d="M45 65 Q50 67.5 55 65" fill="none" stroke="${profile.beard ? "#f8fafc" : ink}" stroke-width="1.9" stroke-linecap="round"/>`;

  const brows = expr === "Focused"
    ? `<path d="M35 45 L44 47.5 M56 47.5 L65 45" stroke="${ink}" stroke-width="1.9" stroke-linecap="round"/>`
    : `<path d="M35 45.5 Q40 43 44 45.5 M56 45.5 Q60 43 65 45.5" fill="none" stroke="${ink}" stroke-width="${isFemale ? 1.5 : 1.9}" stroke-linecap="round"/>`;

  const lashes = isFemale
    ? `<path d="M36 51 L34 49.5 M64 51 L66 49.5" stroke="${ink}" stroke-width="1.3" stroke-linecap="round"/>
       <ellipse cx="35" cy="59" rx="3.4" ry="1.8" fill="#f43f5e" opacity="0.22"/>
       <ellipse cx="65" cy="59" rx="3.4" ry="1.8" fill="#f43f5e" opacity="0.22"/>`
    : "";

  // Back hair layers (rich curls, coils, bob, bun)
  let backHair = "";
  if (hstyle === "curly") {
    backHair = isFemale
      ? `<g fill="${hair}" stroke="${ink}" stroke-width="1.8">
          <circle cx="26" cy="44" r="9.5"/><circle cx="74" cy="44" r="9.5"/>
          <circle cx="24" cy="58" r="9"/><circle cx="76" cy="58" r="9"/>
          <circle cx="28" cy="70" r="8"/><circle cx="72" cy="70" r="8"/>
          <circle cx="34" cy="31" r="10"/><circle cx="50" cy="27" r="11"/><circle cx="66" cy="31" r="10"/>
         </g>`
      : `<g fill="${hair}" stroke="${ink}" stroke-width="1.6">
          <circle cx="30" cy="36" r="8.5"/><circle cx="70" cy="36" r="8.5"/>
         </g>`;
  } else if (hstyle === "coils") {
    // Tight authentic coil clusters (Disha's signature natural coils)
    const pts = isFemale
      ? [[24,38,7.5],[21,49,7.5],[22,60,7],[26,69,6.8],[76,38,7.5],[79,49,7.5],[78,60,7],[74,69,6.8],[32,27,8],[43,23,8],[57,23,8],[68,27,8]]
      : [[29,34,6.5],[38,27,7],[50,25,7.5],[62,27,7],[71,34,6.5]];
    backHair = `<g fill="${hair}" stroke="${ink}" stroke-width="1.6">` +
      pts.map(([cx, cy, r]) => `<circle cx="${cx}" cy="${cy}" r="${r}"/>`).join("") + `</g>`;
  } else if (hstyle === "bob") {
    backHair = `<path d="M24 48 C24 21 76 21 76 48 L78 75 C66 80 34 80 22 75 Z" fill="${hair}" stroke="${ink}" stroke-width="2"/>`;
  } else if (hstyle === "bun") {
    backHair = `<circle cx="50" cy="18" r="10.5" fill="${hair}" stroke="${ink}" stroke-width="2"/>
                <path d="M27 48 C27 23 73 23 73 48 Z" fill="${hair}" stroke="${ink}" stroke-width="2"/>`;
  }

  // Front hair silhouette
  let frontHair = "";
  if (hstyle === "curly") {
    frontHair = `<g fill="${hair}" stroke="${ink}" stroke-width="1.6">
      <circle cx="34" cy="36" r="7.5"/><circle cx="44" cy="31" r="8"/><circle cx="56" cy="31" r="8"/><circle cx="66" cy="36" r="7.5"/>
    </g>`;
  } else if (hstyle === "coils") {
    frontHair = `<g fill="${hair}" stroke="${ink}" stroke-width="1.5">
      <circle cx="33" cy="37" r="6"/><circle cx="41" cy="32" r="6.4"/><circle cx="50" cy="30.5" r="6.6"/><circle cx="59" cy="32" r="6.4"/><circle cx="67" cy="37" r="6"/>
    </g>`;
  } else if (hstyle === "quiff") {
    frontHair = `<path d="M28 48 C26 26 48 18 72 30 C75 36 73 45 71 48 C64 38 42 36 28 48 Z" fill="${hair}" stroke="${ink}" stroke-width="1.8"/>`;
  } else if (hstyle === "cap") {
    frontHair = `<path d="M27 44 C29 23 71 23 73 44 Z" fill="${hair}" stroke="${ink}" stroke-width="2"/>
                 <path d="M24 44 L81 44" stroke="${ink}" stroke-width="3.6" stroke-linecap="round"/>`;
  } else {
    frontHair = `<path d="M28 48 C30 27 70 27 72 48 C64 37 36 37 28 48 Z" fill="${hair}" stroke="${ink}" stroke-width="1.7"/>`;
  }

  // Outfit collar/detail
  const outfitDetail = ostyle === "blazer"
    ? `<path d="M40 78 L50 96 L60 78 Z" fill="#ffffff" stroke="${ink}" stroke-width="1.6"/>`
    : ostyle === "hoodie"
    ? `<path d="M44 79 L44 95 M56 79 L56 95" stroke="rgba(255,255,255,0.85)" stroke-width="2.1" stroke-linecap="round"/>`
    : ostyle === "tee"
    ? `<path d="M41 78 Q50 86 59 78" fill="none" stroke="${ink}" stroke-width="1.7"/>`
    : `<path d="M39 79 Q50 85 61 79" fill="none" stroke="rgba(255,255,255,0.5)" stroke-width="2.2"/>`;

  const headphonesSVG = profile.headphones
    ? `<path d="M24 52 C24 20 76 20 76 52" fill="none" stroke="#334155" stroke-width="4.2" stroke-linecap="round"/>
       <rect x="20" y="45" width="7.5" height="16" rx="3.2" fill="#0ea5e9" stroke="${ink}" stroke-width="1.6"/>
       <rect x="72.5" y="45" width="7.5" height="16" rx="3.2" fill="#0ea5e9" stroke="${ink}" stroke-width="1.6"/>`
    : "";

  const beardSVG = profile.beard
    ? `<path d="M32 58 C34 76 66 76 68 58 C60 66 40 66 32 58 Z" fill="${hair}" opacity="0.9"/>`
    : "";

  const glassesSVG = profile.glasses
    ? `<g stroke="${ink}" stroke-width="2" fill="rgba(255,255,255,0.28)">
         <circle cx="40" cy="53" r="7.2"/><circle cx="60" cy="53" r="7.2"/>
         <line x1="47.2" y1="53" x2="52.8" y2="53"/>
       </g>`
    : "";

  // Face shape: slightly softer oval for female, slightly stronger jaw for male
  const headShape = isFemale
    ? `<ellipse cx="50" cy="53" rx="20.5" ry="21.5" fill="${skin}" stroke="${ink}" stroke-width="2"/>`
    : `<rect x="29" y="31" width="42" height="43" rx="20" fill="${skin}" stroke="${ink}" stroke-width="2"/>`;

  // Ears
  const ears = `<circle cx="29" cy="54" r="3.6" fill="${skin}" stroke="${ink}" stroke-width="1.6"/>
                <circle cx="71" cy="54" r="3.6" fill="${skin}" stroke="${ink}" stroke-width="1.6"/>`;

  if (mode === "head") {
    // Transparent 160x160 detailed SVG head mounted cleanly onto the animated Canvas body
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="10 8 80 76" width="160" height="160">
      ${backHair}
      ${headphonesSVG}
      ${ears}
      ${headShape}
      ${frontHair}
      ${brows}
      <circle cx="40" cy="53" r="2.6" fill="${ink}"/>
      <circle cx="60" cy="53" r="2.6" fill="${ink}"/>
      <circle cx="40.9" cy="52" r="0.8" fill="#ffffff"/>
      <circle cx="60.9" cy="52" r="0.8" fill="#ffffff"/>
      ${lashes}
      ${beardSVG}
      ${glassesSVG}
      ${mouth}
    </svg>`;
  }

  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100%" height="100%">
    <rect width="100" height="100" fill="#f5efe6"/>
    <path d="M18 100 C20 76 80 76 82 100 Z" fill="${outfit}" stroke="${ink}" stroke-width="2"/>
    ${outfitDetail}
    <rect x="44" y="68" width="12" height="14" rx="4" fill="${skin}" stroke="${ink}" stroke-width="1.8"/>
    ${backHair}
    ${headphonesSVG}
    ${ears}
    ${headShape}
    ${frontHair}
    ${brows}
    <circle cx="40" cy="53" r="2.4" fill="${ink}"/>
    <circle cx="60" cy="53" r="2.4" fill="${ink}"/>
    ${lashes}
    ${beardSVG}
    ${glassesSVG}
    ${mouth}
  </svg>`;
}

function buildPortraitSVG(profile = {}) {
  return buildCharacterSVG(profile, "portrait");
}

function applyDraftPreviewLive(persist = true) {
  const drawer = $("inspectorDrawer");
  const id = $("insId").value;
  if (!id || !drawer._draftProfile) return;
  const ag = appState.agents.find(a => a.id === id);
  if (ag) {
    ag.profile = { ...drawer._draftProfile };
    if (persist) saveProfileLocal(ag.id, ag.profile);
  }
}

function closeInspector() {
  $("inspectorDrawer").classList.add("hidden");
}

function openInspector(agent) {
  const isNew = !agent;
  const a = agent || {
    id: "", name: "", role: "", region: "maker_lab", status: "active",
    profile: {
      gender: "male", skin: SKIN_TONES[2], hair: HAIR_COLORS[0], hairStyle: "short",
      outfit: OUTFIT_COLORS[0], outfitStyle: "sweater",
      glasses: false, headphones: false, beard: false, avatarUrl: "",
      expression: "Creative", style: "Pragmatic", tone: 50
    },
    system_prompt: "", tools: []
  };
  appState.selectedAgentId = a.id || null;
  $("insId").value = a.id || "";
  $("insName").value = a.name || "";
  $("insRole").value = a.role || "";
  $("insRegion").value = a.region || "maker_lab";
  $("insStatus").value = a.status || "active";
  $("insPrompt").value = a.system_prompt || "";
  $("insStatusPill").textContent = (a.status || "active").toUpperCase();
  $("insStatusPill").className = `status-badge ${a.status || "active"}`;
  $("hireFireBtn").textContent = isNew ? "Hire Agent" : "Fire Agent";

  const prof = {
    gender: "male", skin: SKIN_TONES[2], hair: HAIR_COLORS[0], hairStyle: "short",
    outfit: OUTFIT_COLORS[0], outfitStyle: "sweater",
    glasses: false, headphones: false, beard: false, avatarUrl: "",
    expression: "Creative", style: "Pragmatic", tone: 50,
    ...(a.profile || {})
  };
  const drawer = $("inspectorDrawer");
  drawer._draftProfile = prof;
  drawer._draftTools = [...(a.tools || [])];

  renderInspectorVisuals(false);
  drawer.classList.remove("hidden");
}

function renderInspectorVisuals(persist = true) {
  const prof = $("inspectorDrawer")._draftProfile;
  applyDraftPreviewLive(persist);

  const svg = buildPortraitSVG(prof);
  $("insPortraitBox").innerHTML = svg;
  $("insMiniAvatar").innerHTML = svg;
  $("clearAvatarBtn").classList.toggle("hidden", !prof.avatarUrl);

  $("genderButtons").querySelectorAll(".opt-pill").forEach(b => b.classList.toggle("active", b.dataset.gender === (prof.gender || "male")));
  $("exprButtons").querySelectorAll(".opt-pill").forEach(b => b.classList.toggle("active", b.dataset.expr === prof.expression));
  $("hairStyleButtons").querySelectorAll(".opt-pill").forEach(b => b.classList.toggle("active", b.dataset.hstyle === prof.hairStyle));
  $("outfitStyleButtons").querySelectorAll(".opt-pill").forEach(b => b.classList.toggle("active", b.dataset.ostyle === prof.outfitStyle));
  $("styleChips").querySelectorAll(".opt-pill").forEach(b => b.classList.toggle("active", b.dataset.style === prof.style));

  $("glassesToggle").classList.toggle("active", !!prof.glasses);
  $("headphonesToggle").classList.toggle("active", !!prof.headphones);
  $("beardToggle").classList.toggle("active", !!prof.beard);
  $("toneSlider").value = prof.tone;
  $("toneValueLbl").textContent = prof.tone < 35 ? "Concise" : prof.tone > 65 ? "Expressive" : "Creative";

  $("skinSwatches").innerHTML = SKIN_TONES.map(c =>
    `<button type="button" class="swatch ${prof.skin === c ? "active" : ""}" style="background:${c}" data-skin="${c}"></button>`
  ).join("");
  $("hairSwatches").innerHTML = HAIR_COLORS.map(c =>
    `<button type="button" class="swatch ${prof.hair === c ? "active" : ""}" style="background:${c}" data-hair="${c}"></button>`
  ).join("");
  $("outfitSwatches").innerHTML = OUTFIT_COLORS.map(c =>
    `<button type="button" class="swatch ${prof.outfit === c ? "active" : ""}" style="background:${c}" data-outfit="${c}"></button>`
  ).join("");
  $("hairColorPicker").value = prof.hair || "#3b2a22";
  $("outfitColorPicker").value = prof.outfit || "#3b6ea5";

  const tools = $("inspectorDrawer")._draftTools;
  $("insToolsChips").innerHTML = tools.map((t, i) =>
    `<span class="tool-chip">✓ ${t.name} <button type="button" data-rm-tool="${i}">×</button></span>`
  ).join("") + `<button type="button" class="opt-pill" id="jumpToolsHubBtn">+ Add / Allocate Tool</button>`;

  $("insToolsChips").querySelectorAll("[data-rm-tool]").forEach(btn => {
    btn.onclick = () => { tools.splice(Number(btn.dataset.rmTool), 1); renderInspectorVisuals(false); };
  });
  const jump = $("jumpToolsHubBtn");
  if (jump) jump.onclick = () => switchView("tools");
}

function renderIdleBench() {
  const idle = appState.agents.filter(a => a.status === "idle");
  $("idleCount").textContent = idle.length;
  $("idleBenchTray").innerHTML = idle.map(a => `
    <button class="bench-chip" data-wake="${a.id}" title="${a.name} — ${a.role}">
      <span class="bench-dot" style="background:${a.profile?.outfit || "#64748b"}"></span>
      <span>${a.name}</span>
    </button>
  `).join("");
  $("idleBenchTray").querySelectorAll("[data-wake]").forEach(b => {
    b.onclick = () => {
      const ag = appState.agents.find(x => x.id === b.dataset.wake);
      if (ag) openInspector(ag);
    };
  });
}

function renderKanban() {
  const cols = ["1. Round-Table", "2. Tinkering", "3. Evaluation", "4. Launch"];
  $("kanbanGrid").innerHTML = cols.map(col => {
    const items = (appState.tasks || []).filter(t => (t.column || cols[0]) === col);
    return `
      <div class="kanban-col">
        <div class="kanban-col-head"><span>${col}</span><span class="mono muted">${items.length}</span></div>
        ${items.map(t => `
          <div class="kanban-card ${t.veto ? "veto" : ""}">
            <div style="font-weight:600;font-size:13px;">${t.title}</div>
            <div class="k-meta">
              <span class="mono muted">@${t.owner || "Rit"}</span>
              ${t.artifact ? `<span class="artifact-tag">${t.artifact}</span>` : ""}
            </div>
          </div>
        `).join("") || `<div class="mono muted">No tasks in this mode</div>`}
      </div>`;
  }).join("");
}

function escHtml(str) {
  return String(str ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function normalizeToolStatus(t) {
  const raw = t?.status || t?.health || (t?.enabled === false ? "LOCKED_BY_MODE" : "OK (Native)");
  switch (raw) {
    case "OK":
    case "OK (Native)":
      return { raw: "OK (Native)", cls: "ok", label: "OK (Native)" };
    case "UNCONFIGURED":
      return { raw: "UNCONFIGURED", cls: "unconfigured", label: "Unconfigured" };
    case "FALLBACK":
    case "MISSING":
      return { raw: "FALLBACK", cls: "missing", label: "Fallback" };
    case "LOCKED_BY_MODE":
      return { raw: "LOCKED_BY_MODE", cls: "locked", label: "Locked" };
    case "ON_DEMAND":
      return { raw: "ON_DEMAND", cls: "ondemand", label: "On-Demand" };
    default:
      return { raw, cls: "locked", label: raw };
  }
}

function formatEventTicker(ev) {
  if (!ev) return "Waiting for varena events...";
  const kind = ev.kind ? `[${String(ev.kind).toUpperCase()}] ` : "";
  const route = ev.from && ev.to ? `${ev.from} -> ${ev.to}` : (ev.agent || "Studio");
  const msg = ev.msg || ev.status || "";
  return `${kind}${route}: ${msg}`;
}

function renderCommsFeed() {
  const summaryEl = $("commsHierarchySummary");
  if (summaryEl) {
    const escPath = appState.routing?.escalation_path;
    summaryEl.textContent = Array.isArray(escPath) && escPath.length
      ? `Escalation: ${escPath.join(" → ")}`
      : "Rit → Dept Leads → Specialists";
  }
  const listEl = $("commsFeedList");
  if (!listEl) return;
  const recent = (appState.events || []).slice(-30).reverse();
  if (!recent.length) {
    listEl.innerHTML = `<div class="mono muted" style="padding:6px;">No hierarchy comms yet.</div>`;
    return;
  }
  listEl.innerHTML = recent.map(ev => {
    const kind = String(ev.kind || "dispatch").toLowerCase();
    const route = ev.from && ev.to
      ? `${escHtml(ev.from)} → ${escHtml(ev.to)}`
      : ev.to
      ? `${escHtml(ev.agent || "Rit")} → ${escHtml(ev.to)}`
      : escHtml(ev.agent || "Studio");
    return `
      <div class="comms-item">
        <div class="comms-row-top">
          <span class="comms-route">${route}</span>
          <span class="kind-badge kind-${escHtml(kind)}">${escHtml(kind)}</span>
        </div>
        <div class="comms-msg">${escHtml(ev.msg || ev.status || "")}</div>
      </div>`;
  }).join("");
}

function renderQAFeed() {
  const s = appState.auditSummary || {};
  const hasServerAudit = s.verdict !== undefined || s.critical !== undefined;
  if (hasServerAudit) {
    $("auditSummaryBar").innerHTML = `
      <div class="audit-card"><div class="mono muted">VERDICT</div><div class="audit-num" style="color:${s.verdict === "PASS" ? "var(--emerald)" : "var(--danger)"}">${escHtml(s.verdict || (s.exists ? "PASS" : "NOT_PRESENT"))}</div></div>
      <div class="audit-card"><div class="mono muted">CRITICAL</div><div class="audit-num" style="color:var(--danger)">${s.critical ?? 0}</div></div>
      <div class="audit-card"><div class="mono muted">HIGH / MED</div><div class="audit-num" style="color:var(--amber)">${s.high ?? 0} / ${s.medium ?? 0}</div></div>
      <div class="audit-card"><div class="mono muted">LOW</div><div class="audit-num" style="color:var(--ink)">${s.low ?? 0}</div></div>
    `;
  } else {
    $("auditSummaryBar").innerHTML = `
      <div class="audit-card"><div class="mono muted">PASSED</div><div class="audit-num" style="color:var(--emerald)">${s.passed ?? 0}</div></div>
      <div class="audit-card"><div class="mono muted">FAILED</div><div class="audit-num" style="color:var(--danger)">${s.failed ?? 0}</div></div>
      <div class="audit-card"><div class="mono muted">CAN'T VERIFY</div><div class="audit-num" style="color:var(--amber)">${s.cant_verify ?? 0}</div></div>
      <div class="audit-card"><div class="mono muted">CRITICAL OPEN</div><div class="audit-num" style="color:var(--danger)">${s.critical_open ?? 0}</div></div>
    `;
  }
  const recs = appState.recordings || [];
  $("recordingsGrid").innerHTML = recs.length ? recs.map(r => `
    <div class="rec-card">
      <div class="mono"><b>${escHtml(r.name)}</b></div>
      ${r.kind === "video"
        ? `<video controls preload="metadata" src="${escHtml(r.url)}"></video>`
        : `<img loading="lazy" src="${escHtml(r.url)}" alt="${escHtml(r.name)}"/>`}
      <button class="btn-outline small" data-route-qa="${escHtml(r.name)}">Route Failure to Agent</button>
    </div>
  `).join("") : `<div class="rec-card mono muted">No screenshots or .webm recordings in <b>.varena/recordings/</b> yet.</div>`;

  $("recordingsGrid").querySelectorAll("[data-route-qa]").forEach(btn => {
    btn.onclick = () => postJSON("/api/emit", {
      agent: "Ayush", role: "Web Frontend Engineer", status: "active", kind: "handoff", from: "Shardy", to: "Ayush",
      tool: "Optics", tool_type: "cli", msg: `Routed QA clip ${btn.dataset.routeQa} for fix`
    }).then(() => toast(`Routed ${btn.dataset.routeQa} to Ayush`));
  });
}

function renderToolsHub() {
  const q = ($("toolSearchInput").value || "").toLowerCase();
  const tf = $("toolTypeFilter").value;
  const list = (appState.toolsRegistry || []).filter(t =>
    (tf === "all" || (t.type || "cli") === tf) && String(t.name || "").toLowerCase().includes(q)
  );
  $("toolsInventoryList").innerHTML = list.map(t => {
    const st = normalizeToolStatus(t);
    const detailSub = t.detail ? ` • ${escHtml(t.detail)}` : "";
    return `
      <div class="tool-row ${t.name === appState.selectedToolName ? "selected" : ""}" data-tool-name="${escHtml(t.name)}">
        <div style="min-width:0;">
          <div style="font-weight:700;font-size:13px;">${escHtml(t.name)}</div>
          <div class="mono muted" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">[${escHtml((t.type || "mcp").toUpperCase())}] • ${(t.agents || []).length} agents${detailSub}</div>
        </div>
        <span class="health-pill ${st.cls}">${escHtml(st.label)}</span>
      </div>`;
  }).join("");

  $("toolsInventoryList").querySelectorAll("[data-tool-name]").forEach(row => {
    row.onclick = () => { appState.selectedToolName = row.dataset.toolName; renderToolsHub(); };
  });

  const sel = appState.toolsRegistry.find(t => t.name === appState.selectedToolName) || appState.toolsRegistry[0];
  if (!sel) return;
  const selSt = normalizeToolStatus(sel);
  $("allocToolTitle").textContent = sel.name;
  const metaParts = [
    sel.detail ? `Detail: ${sel.detail}` : null,
    `Fallback: ${sel.fallback || "None"}`,
    `Min Mode: ${sel.min_mode || "hackathon"}`,
    sel.install_hint ? `Hint: ${sel.install_hint}` : null
  ].filter(Boolean);
  $("allocToolMeta").textContent = metaParts.join(" • ");
  $("allocName").value = sel.name;
  $("allocType").value = sel.type || "mcp";
  $("allocMinMode").value = sel.min_mode || "hackathon";
  $("allocFallback").value = sel.fallback || "";
  $("allocHealthBadge").className = `health-pill ${selSt.cls}`;
  $("allocHealthBadge").textContent = selSt.label;

  const assigned = new Set((sel.agents || []).map(x => String(x).toLowerCase()));
  $("agentAllocMatrix").innerHTML = appState.agents.map(a => {
    const isChecked = assigned.has(String(a.id).toLowerCase()) || assigned.has(String(a.name).toLowerCase());
    return `
      <label class="agent-alloc-card ${isChecked ? "checked" : ""}">
        <input type="checkbox" value="${escHtml(a.id)}" ${isChecked ? "checked" : ""}/>
        <span>${escHtml(a.name)}</span>
        <span class="mono muted" style="margin-left:auto;font-size:10px;">${escHtml((a.region || "maker_lab").split("_")[0])}</span>
      </label>`;
  }).join("");
  $("agentAllocMatrix").querySelectorAll("input").forEach(cb => {
    cb.onchange = () => cb.closest(".agent-alloc-card").classList.toggle("checked", cb.checked);
  });
}

async function postJSON(url, body) {
  try {
    const r = await fetch(url, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body)
    });
    return r.ok ? await r.json() : null;
  } catch { return null; }
}

function guessRegion(phase = "", status = "") {
  if (status === "idle") return "lounge";
  const p = phase.toLowerCase();
  if (p.includes("discov") || p.includes("round") || p === "all") return "war_room";
  if (p.includes("qa") || p.includes("eval") || p.includes("sec")) return "qa_track";
  if (p.includes("deploy") || p.includes("launch") || p.includes("gtm")) return "mission_control";
  return "maker_lab";
}

function hydrateFromServer(payload) {
  if (!payload) return;
  if (payload.projects?.length) appState.projects = payload.projects;
  if (payload.active_root) appState.activeRoot = payload.active_root;
  if (payload.routing) appState.routing = payload.routing;
  if (payload.state?.PROJECT_MODE) appState.projectMode = payload.state.PROJECT_MODE;
  if (payload.state?.est_monthly_usd != null) appState.estSpend = payload.state.est_monthly_usd;
  if (payload.active_mode) appState.activeMode = payload.active_mode;
  if (payload.agents?.length) {
    const saved = loadSavedProfiles();
    const defaultsById = new Map(createDefaultAgents().map(d => [d.id.toLowerCase(), d.profile]));
    appState.agents = payload.agents.map((a, idx) => {
      const key = String(a.id || a.name || idx).toLowerCase();
      const fallback = defaultsById.get(key) || {
        skin: SKIN_TONES[idx % SKIN_TONES.length],
        hair: HAIR_COLORS[idx % HAIR_COLORS.length],
        hairStyle: HAIR_STYLES[idx % HAIR_STYLES.length],
        outfit: OUTFIT_COLORS[idx % OUTFIT_COLORS.length],
        outfitStyle: OUTFIT_STYLES[idx % OUTFIT_STYLES.length],
        glasses: idx % 4 === 1, headphones: idx % 5 === 2, beard: idx % 6 === 0,
        avatarUrl: a.avatar || "", expression: "Focused", style: "Pragmatic", tone: 50
      };
      return {
        ...a,
        region: a.region || guessRegion(a.phase, a.status),
        profile: { ...fallback, ...(a.profile || {}), ...(saved[key] || {}) }
      };
    });
  }
  if (payload.tasks?.length) appState.tasks = payload.tasks;
  if (payload.audit_summary) appState.auditSummary = payload.audit_summary;

  const regTools = Array.isArray(payload.tools_registry)
    ? payload.tools_registry
    : payload.tools_registry?.tools;
  if (Array.isArray(regTools) && regTools.length) {
    const prevByName = new Map((appState.toolsRegistry || []).map(t => [String(t.name).toLowerCase(), t]));
    appState.toolsRegistry = regTools.map(t => {
      const prev = prevByName.get(String(t.name).toLowerCase());
      return {
        ...t,
        status: t.status || t.health || prev?.status || (t.enabled === false ? "LOCKED_BY_MODE" : "OK (Native)"),
        detail: t.detail || prev?.detail || "",
        install_hint: t.install_hint || prev?.install_hint || ""
      };
    });
  }

  if (payload.recordings) appState.recordings = payload.recordings;
  if (payload.events) appState.events = payload.events.slice(-MAX_RING);

  if (Array.isArray(payload.questions)) {
    appState.questions = payload.questions;
    if (appState.activeQuestion) {
      const latest = appState.questions.find(q => q.id === appState.activeQuestion.id);
      if (latest && latest.status !== "pending") closeQuestionModal();
    }
    if (!appState.activeQuestion) {
      const pending = appState.questions.find(q => q.status === "pending" && !appState.dismissedQuestionIds.has(q.id));
      if (pending) openQuestionModal(pending);
    }
  }

  syncSprites();
  renderAllUI();
}

function handleLiveEvent(ev) {
  appState.events.push(ev);
  if (appState.events.length > MAX_RING) appState.events.shift();
  $("eventTicker").textContent = formatEventTicker(ev);

  const ag = findAgentByRef(ev.agent);
  if (ag) {
    if (ev.status) ag.status = ev.status;
    if (ev.region && ROOMS[ev.region]) ag.region = ev.region;
    if (ev.msg) ag.last_msg = ev.msg;
    syncSprites();
    if (ev.kind === "hired") spawnHiredWalk(ag);
  }
  if (ev.from && ev.to) {
    spawnArtifactPacket(ev.from, ev.to, ev.artifact || ev.tool || ev.kind || "msg", ev.kind);
  }
  if (ev.kind === "veto" || String(ev.msg || "").toLowerCase().includes("veto")) appState.gateStatus = "veto";
  if (ev.kind === "signoff" || String(ev.msg || "").toLowerCase().includes("owasp pass")) appState.gateStatus = "pass";
  renderIdleBench();
  renderCommsFeed();
}

function upsertQuestionLocal(q) {
  if (!q || !q.id) return;
  const idx = appState.questions.findIndex(x => x.id === q.id);
  if (idx >= 0) appState.questions[idx] = q;
  else appState.questions.push(q);
}

function openQuestionModal(q) {
  if (!q || q.status !== "pending") return;
  appState.activeQuestion = q;
  appState.selectedQuestionOptionIds = new Set();
  const rec = (q.options || []).find(o => o.recommended);
  if (rec) appState.selectedQuestionOptionIds.add(rec.id);

  $("qModalAgent").textContent = q.agent || "Rit";
  $("qModalTitle").textContent = q.title || "Decision Required";
  $("qModalQuestion").textContent = q.question || "";
  const ctxEl = $("qModalContext");
  if (q.context) {
    ctxEl.textContent = q.context;
    ctxEl.classList.remove("hidden");
  } else {
    ctxEl.classList.add("hidden");
  }
  $("qModalOtherWrap").classList.toggle("hidden", q.allow_other === false);
  $("qModalOtherInput").value = "";
  $("qModalError").classList.add("hidden");
  $("qModalModeHint").textContent = q.multi_select ? "Select one or more options" : "Select one option";
  $("qModalSubmitBtn").disabled = false;
  $("qModalSubmitBtn").textContent = "Submit Answer";
  renderQuestionModalOptions();
  $("questionModal").classList.remove("hidden");
}

function renderQuestionModalOptions() {
  const q = appState.activeQuestion;
  if (!q) return;
  $("qModalOptions").innerHTML = (q.options || []).map(opt => {
    const sel = appState.selectedQuestionOptionIds.has(opt.id);
    return `
      <button type="button" class="q-option-card ${sel ? "selected" : ""}" data-q-opt="${escHtml(opt.id)}">
        <div class="q-opt-top">
          <span class="q-opt-id">${escHtml(opt.id)}</span>
          <span class="q-opt-label">${escHtml(opt.label)}</span>
          ${opt.recommended ? `<span class="q-rec-badge">Recommended</span>` : ""}
        </div>
        ${opt.description ? `<div class="q-opt-desc">${escHtml(opt.description)}</div>` : ""}
      </button>`;
  }).join("");

  $("qModalOptions").querySelectorAll("[data-q-opt]").forEach(btn => {
    btn.onclick = () => {
      const id = btn.dataset.qOpt;
      if (q.multi_select) {
        if (appState.selectedQuestionOptionIds.has(id)) appState.selectedQuestionOptionIds.delete(id);
        else appState.selectedQuestionOptionIds.add(id);
      } else {
        appState.selectedQuestionOptionIds = new Set([id]);
      }
      renderQuestionModalOptions();
    };
  });
}

function closeQuestionModal(dismiss = false) {
  if (dismiss && appState.activeQuestion?.id) {
    appState.dismissedQuestionIds.add(appState.activeQuestion.id);
  }
  appState.activeQuestion = null;
  appState.selectedQuestionOptionIds = new Set();
  $("questionModal").classList.add("hidden");
}

async function submitQuestionAnswer() {
  const q = appState.activeQuestion;
  if (!q) return;
  const selected = [...appState.selectedQuestionOptionIds];
  const customText = ($("qModalOtherInput").value || "").trim();
  if (!selected.length && !customText) {
    $("qModalError").textContent = "Please choose an option or enter a custom answer.";
    $("qModalError").classList.remove("hidden");
    return;
  }
  $("qModalError").classList.add("hidden");
  $("qModalSubmitBtn").disabled = true;
  $("qModalSubmitBtn").textContent = "Submitting...";

  const res = await postJSON("/api/questions/answer", {
    id: q.id,
    selected_ids: selected,
    custom_text: customText,
    answered_by: "dashboard"
  });
  if (!res) {
    $("qModalSubmitBtn").disabled = false;
    $("qModalSubmitBtn").textContent = "Submit Answer";
    $("qModalError").textContent = "Failed to submit answer to server.";
    $("qModalError").classList.remove("hidden");
    return;
  }
  upsertQuestionLocal(res);
  closeQuestionModal(false);
  toast(`Answered ${q.agent || "agent"} (${selected.join(", ") || "custom"})`);
}

function connectWS() {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const port = location.port || "4173";
  try {
    const ws = new WebSocket(`${proto}//${location.host}/ws`);
    ws.onopen = () => {
      appState.wsConnected = true;
      $("wsBadge").className = "ws-badge online";
      $("wsBadgeText").textContent = `Live (Port ${port})`;
    };
    ws.onclose = () => {
      appState.wsConnected = false;
      $("wsBadge").className = "ws-badge offline";
      $("wsBadgeText").textContent = "Standalone";
      setTimeout(connectWS, 3500);
    };
    ws.onmessage = (e) => {
      const msg = JSON.parse(e.data);
      if (msg.type === "state_sync") hydrateFromServer(msg.payload);
      if (msg.type === "event") handleLiveEvent(msg.payload);
      if (msg.type === "question_asked" && msg.payload) {
        upsertQuestionLocal(msg.payload);
        openQuestionModal(msg.payload);
      }
      if (msg.type === "question_answered" && msg.payload) {
        upsertQuestionLocal(msg.payload);
        if (appState.activeQuestion?.id === msg.payload.id) {
          closeQuestionModal(false);
          toast("Question answered");
        }
      }
      if (msg.type === "mode_changed") {
        appState.activeMode = msg.payload?.active_mode || msg.payload;
        if (appState.autoFollow) {
          const map = { roundtable: "war_room", tinkering: "maker_lab", evaluation: "qa_track", launch: "mission_control" };
          focusCamera(map[appState.activeMode] || "overview", true);
        }
      }
    };
  } catch {
    $("wsBadge").className = "ws-badge offline";
    $("wsBadgeText").textContent = "Standalone";
  }
}

function renderAllUI() {
  $("projectSelect").innerHTML = appState.projects.map(p =>
    `<option value="${escHtml(p.path)}" ${p.path === appState.activeRoot ? "selected" : ""}>${escHtml(p.name || p.path)}</option>`
  ).join("");
  $("modeSelect").value = appState.projectMode;
  const caps = { hackathon: "$0.00", mvp: "$20.00", bootstrap: "$200.00", prod: "Enterprise" };
  $("cfoText").textContent = `Raj: $${Number(appState.estSpend || 0).toFixed(2)} / ${caps[appState.projectMode] || "$20.00"}`;
  if (appState.events.length) {
    const last = appState.events[appState.events.length - 1];
    $("eventTicker").textContent = formatEventTicker(last);
  }
  renderIdleBench();
  renderCommsFeed();
  renderKanban();
  renderQAFeed();
  renderToolsHub();
}

function switchView(view) {
  appState.activeView = view;
  document.querySelectorAll(".nav-tab").forEach(t => t.classList.toggle("active", t.dataset.view === view));
  document.querySelectorAll(".view").forEach(v => v.classList.toggle("active", v.id === `view-${view}`));
  $("regionPills").classList.toggle("hidden", view !== "arena");
  if (view === "arena") resizeCanvas();
  if (view === "tools") renderToolsHub();
}

function applyTheme(theme) {
  appState.theme = theme;
  localStorage.setItem("varena_theme", theme);
  document.documentElement.dataset.theme = theme;
  $("themeIconSun").classList.toggle("hidden", theme === "dark");
  $("themeIconMoon").classList.toggle("hidden", theme === "light");
}

function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(el._t);
  el._t = setTimeout(() => el.classList.add("hidden"), 2600);
}

function bindEvents() {
  window.addEventListener("resize", resizeCanvas);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && !rafId) {
      lastFrameTs = performance.now();
      rafId = requestAnimationFrame(tick);
    }
  });

  document.querySelectorAll(".nav-tab").forEach(b => b.onclick = () => switchView(b.dataset.view));
  document.querySelectorAll(".region-pill").forEach(p => p.onclick = () => focusCamera(p.dataset.region, false));
  $("autoFollowBtn").onclick = () => setAutoFollow(!appState.autoFollow);
  $("themeToggleBtn").onclick = () => applyTheme(appState.theme === "dark" ? "light" : "dark");
  $("hireAgentBtn").onclick = () => openInspector(null);
  $("closeDrawerBtn").onclick = () => closeInspector();
  $("commsToggleBtn").onclick = () => {
    appState.commsOpen = !appState.commsOpen;
    $("commsFeedPanel").classList.toggle("hidden", !appState.commsOpen);
  };
  $("commsCloseBtn").onclick = () => {
    appState.commsOpen = false;
    $("commsFeedPanel").classList.add("hidden");
  };
  $("qModalCloseBtn").onclick = () => closeQuestionModal(true);
  $("qModalSubmitBtn").onclick = () => submitQuestionAnswer();
  $("qModalOtherInput").addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      submitQuestionAnswer();
    }
  });

  const stage = $("arenaStage");
  stage.addEventListener("pointerdown", (e) => {
    cam.dragging = true; cam.lastX = e.clientX; cam.lastY = e.clientY; cam.moved = false;
  });
  window.addEventListener("pointermove", (e) => {
    if (!cam.dragging) return;
    const dx = e.clientX - cam.lastX, dy = e.clientY - cam.lastY;
    if (Math.hypot(dx, dy) > 3) cam.moved = true;
    cam.lastX = e.clientX; cam.lastY = e.clientY;
    cam.cx -= dx / cam.zoom; cam.cy -= dy / cam.zoom;
    cam.lerping = false;
    setAutoFollow(false);
  });
  window.addEventListener("pointerup", (e) => {
    if (!cam.dragging) return;
    cam.dragging = false;
    if (!cam.moved && appState.activeView === "arena") {
      const rect = stage.getBoundingClientRect();
      const wx = (e.clientX - rect.left - rect.width / 2) / cam.zoom + cam.cx;
      const wy = (e.clientY - rect.top - rect.height / 2 - 12) / cam.zoom + cam.cy;
      const hit = appState.agents.find(a => {
        const sp = appState.sprites.get(a.id);
        return sp && Math.hypot(sp.x - wx, sp.y - wy) < 30;
      });
      if (hit) openInspector(hit);
    }
  });
  stage.addEventListener("wheel", (e) => {
    e.preventDefault();
    cam.zoom = Math.min(2.6, Math.max(0.45, cam.zoom - e.deltaY * 0.001));
    cam.lerping = false;
    setAutoFollow(false);
    $("zoomPct").textContent = `${Math.round(cam.zoom * 100)}%`;
  }, { passive: false });

  $("zoomInBtn").onclick = () => { cam.zoom = Math.min(2.6, cam.zoom + 0.15); $("zoomPct").textContent = `${Math.round(cam.zoom * 100)}%`; };
  $("zoomOutBtn").onclick = () => { cam.zoom = Math.max(0.45, cam.zoom - 0.15); $("zoomPct").textContent = `${Math.round(cam.zoom * 100)}%`; };
  $("zoomResetBtn").onclick = () => focusCamera("overview", false);
  $("zoomFitBtn").onclick = () => focusCamera("overview", false);

  $("projectSelect").onchange = (e) => postJSON("/api/projects/switch", { path: e.target.value }).then(hydrateFromServer);
  $("modeSelect").onchange = (e) => {
    appState.projectMode = e.target.value;
    postJSON("/api/mode", { project_mode: e.target.value });
    renderAllUI();
    toast(`Switched PROJECT_MODE -> ${e.target.value}`);
  };
  document.querySelectorAll("[data-set-mode]").forEach(btn => {
    btn.onclick = () => {
      const m = btn.dataset.setMode;
      appState.activeMode = m;
      postJSON("/api/mode", { active_mode: m, force: true });
      toast(`Active Mode -> ${m}`);
    };
  });

  $("genderButtons").onclick = (e) => { const b = e.target.closest("[data-gender]"); if (b) { $("inspectorDrawer")._draftProfile.gender = b.dataset.gender; renderInspectorVisuals(); } };
  $("exprButtons").onclick = (e) => { const b = e.target.closest("[data-expr]"); if (b) { $("inspectorDrawer")._draftProfile.expression = b.dataset.expr; renderInspectorVisuals(); } };
  $("hairStyleButtons").onclick = (e) => { const b = e.target.closest("[data-hstyle]"); if (b) { $("inspectorDrawer")._draftProfile.hairStyle = b.dataset.hstyle; $("inspectorDrawer")._draftProfile.avatarUrl = ""; renderInspectorVisuals(); } };
  $("outfitStyleButtons").onclick = (e) => { const b = e.target.closest("[data-ostyle]"); if (b) { $("inspectorDrawer")._draftProfile.outfitStyle = b.dataset.ostyle; renderInspectorVisuals(); } };
  $("styleChips").onclick = (e) => { const b = e.target.closest("[data-style]"); if (b) { $("inspectorDrawer")._draftProfile.style = b.dataset.style; renderInspectorVisuals(); } };
  $("glassesToggle").onclick = () => { const p = $("inspectorDrawer")._draftProfile; p.glasses = !p.glasses; renderInspectorVisuals(); };
  $("headphonesToggle").onclick = () => { const p = $("inspectorDrawer")._draftProfile; p.headphones = !p.headphones; renderInspectorVisuals(); };
  $("beardToggle").onclick = () => { const p = $("inspectorDrawer")._draftProfile; p.beard = !p.beard; renderInspectorVisuals(); };
  $("skinSwatches").onclick = (e) => { const s = e.target.closest("[data-skin]"); if (s) { $("inspectorDrawer")._draftProfile.skin = s.dataset.skin; renderInspectorVisuals(); } };
  $("hairSwatches").onclick = (e) => { const s = e.target.closest("[data-hair]"); if (s) { $("inspectorDrawer")._draftProfile.hair = s.dataset.hair; renderInspectorVisuals(); } };
  $("outfitSwatches").onclick = (e) => { const s = e.target.closest("[data-outfit]"); if (s) { $("inspectorDrawer")._draftProfile.outfit = s.dataset.outfit; renderInspectorVisuals(); } };
  $("hairColorPicker").oninput = (e) => { $("inspectorDrawer")._draftProfile.hair = e.target.value; renderInspectorVisuals(); };
  $("outfitColorPicker").oninput = (e) => { $("inspectorDrawer")._draftProfile.outfit = e.target.value; renderInspectorVisuals(); };
  $("toneSlider").oninput = (e) => { $("inspectorDrawer")._draftProfile.tone = Number(e.target.value); renderInspectorVisuals(); };

  $("randomizeCharBtn").onclick = () => {
    const pick = arr => arr[Math.floor(Math.random() * arr.length)];
    const p = $("inspectorDrawer")._draftProfile;
    p.skin = pick(SKIN_TONES);
    p.hair = pick(HAIR_COLORS);
    p.hairStyle = pick(HAIR_STYLES);
    p.outfit = pick(OUTFIT_COLORS);
    p.outfitStyle = pick(OUTFIT_STYLES);
    p.glasses = Math.random() < 0.35;
    p.headphones = Math.random() < 0.3;
    p.beard = Math.random() < 0.3;
    p.avatarUrl = "";
    renderInspectorVisuals();
  };

  $("clearAvatarBtn").onclick = () => {
    $("inspectorDrawer")._draftProfile.avatarUrl = "";
    renderInspectorVisuals();
  };

  $("avatarUploadInput").onchange = async (e) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const p = $("inspectorDrawer")._draftProfile;
    // Try Go backend /api/avatars multipart upload first, fallback to local data URL
    try {
      const fd = new FormData();
      fd.append("avatar", file);
      fd.append("agent", $("insId").value || $("insName").value || "custom");
      const res = await fetch("/api/avatars", { method: "POST", body: fd });
      if (res.ok) {
        const data = await res.json();
        if (data?.url || data?.path) {
          p.avatarUrl = data.url || data.path;
          renderInspectorVisuals();
          toast("Uploaded custom avatar");
          return;
        }
      }
    } catch {}
    const reader = new FileReader();
    reader.onload = () => {
      p.avatarUrl = reader.result;
      renderInspectorVisuals();
      toast("Applied custom avatar image");
    };
    reader.readAsDataURL(file);
  };

  $("inspectorForm").onsubmit = async (e) => {
    e.preventDefault();
    const id = $("insId").value || $("insName").value.trim().toLowerCase().replace(/\s+/g, "-");
    const updated = {
      id, name: $("insName").value.trim(), role: $("insRole").value.trim(),
      region: $("insRegion").value, status: $("insStatus").value,
      system_prompt: $("insPrompt").value,
      profile: { ...$("inspectorDrawer")._draftProfile },
      tools: [...$("inspectorDrawer")._draftTools]
    };
    const idx = appState.agents.findIndex(a => a.id === id);
    if (idx >= 0) appState.agents[idx] = { ...appState.agents[idx], ...updated };
    else { appState.agents.push(updated); syncSprites(); spawnHiredWalk(updated); }
    saveProfileLocal(updated.id, updated.profile);
    syncSprites(); renderAllUI();
    await postJSON("/api/agents", updated);
    closeInspector();
    toast(`Saved ${updated.name}`);
  };

  $("hireFireBtn").onclick = async () => {
    const id = $("insId").value, name = $("insName").value.trim();
    if (!id) { await postJSON("/api/hr/hire", { name }); toast(`Hired ${name} via Disha`); }
    else {
      await postJSON("/api/hr/fire", { id, name });
      appState.agents = appState.agents.filter(a => a.id !== id);
      syncSprites(); renderAllUI(); toast(`Offboarded ${name}`);
    }
    $("inspectorDrawer").classList.add("hidden");
  };

  $("reassignPhaseBtn").onclick = () => {
    const reg = $("insRegion").value, id = $("insId").value;
    const ag = appState.agents.find(a => a.id === id);
    if (ag) {
      ag.region = reg; ag.status = reg === "lounge" ? "idle" : "active";
      syncSprites(); renderIdleBench(); toast(`Reassigned ${ag.name} -> ${reg.replace("_", " ")}`);
    }
  };

  $("toolSearchInput").oninput = renderToolsHub;
  $("toolTypeFilter").onchange = renderToolsHub;
  $("doctorRefreshBtn").onclick = async () => {
    try {
      const res = await fetch("/api/tools/doctor");
      if (res.ok) {
        const d = await res.json();
        const entries = Array.isArray(d) ? d : d?.tools;
        if (Array.isArray(entries)) {
          const next = [...(appState.toolsRegistry || [])];
          entries.forEach(e => {
            const normStatus = e.status || e.health || "OK (Native)";
            const eName = String(e.name || "").toLowerCase();
            const eCmd = String(e.command || "").toLowerCase();
            let matched = false;
            for (let i = 0; i < next.length; i++) {
              const tName = String(next[i].name || "").toLowerCase();
              const tCmd = String(next[i].command || "").toLowerCase();
              if (tName === eName || (eCmd && tCmd && tCmd === eCmd) || (eName && tName.startsWith(eName + " "))) {
                next[i] = {
                  ...next[i],
                  status: normStatus,
                  health: normStatus,
                  detail: e.detail || next[i].detail || "",
                  install_hint: e.install_hint || next[i].install_hint || "",
                  fallback: e.fallback || next[i].fallback || ""
                };
                matched = true;
              }
            }
            if (!matched) {
              next.push({
                name: e.name,
                type: "cli",
                command: e.command || e.name,
                min_mode: "hackathon",
                status: normStatus,
                health: normStatus,
                detail: e.detail || "",
                install_hint: e.install_hint || "",
                fallback: e.fallback || "",
                agents: []
              });
            }
          });
          appState.toolsRegistry = next;
        }
      }
    } catch {}
    renderToolsHub();
    toast("Tools Doctor health check complete");
  };
  $("syncHarnessBtn").onclick = () => postJSON("/api/tools/sync", {}).then(() => toast("Synced MCPs to Antigravity & Claude Code"));
  $("addCustomToolBtn").onclick = () => {
    const n = prompt("Custom Tool / MCP / Skill name:");
    if (!n) return;
    appState.toolsRegistry.unshift({ name: n, type: "mcp", min_mode: "mvp", fallback: "CLI fallback", health: "OK", agents: [] });
    appState.selectedToolName = n; renderToolsHub();
  };
  document.querySelectorAll("[data-preset]").forEach(btn => {
    btn.onclick = () => {
      const p = btn.dataset.preset;
      $("agentAllocMatrix").querySelectorAll("input").forEach(cb => {
        const ag = appState.agents.find(a => a.name === cb.value);
        cb.checked = p === "all" ? true : p === "clear" ? false : (ag && ag.region === p);
        cb.closest(".agent-alloc-card").classList.toggle("checked", cb.checked);
      });
    };
  });
  $("saveAllocBtn").onclick = async () => {
    const agents = [...$("agentAllocMatrix").querySelectorAll("input:checked")].map(i => i.value);
    const payload = {
      name: $("allocName").value.trim(), type: $("allocType").value,
      min_mode: $("allocMinMode").value, fallback: $("allocFallback").value.trim(), agents
    };
    const idx = appState.toolsRegistry.findIndex(t => t.name === payload.name);
    if (idx >= 0) appState.toolsRegistry[idx] = { ...appState.toolsRegistry[idx], ...payload };
    else appState.toolsRegistry.push({ ...payload, health: "OK" });
    await postJSON("/api/tools/allocate", payload);
    renderToolsHub(); toast(`Allocated ${payload.name} to ${agents.length} agent(s)`);
  };
  $("disableToolBtn").onclick = async () => {
    const name = $("allocName").value.trim();
    await postJSON("/api/tools/disable", { name });
    toast(`Disabled ${name}`);
  };

  $("pipToggleBtn").onclick = () => {
    $("pipWindow").classList.toggle("hidden");
    if (!$("pipWindow").classList.contains("hidden") && $("pipFrame").src === "about:blank") $("pipFrame").src = $("pipUrl").value;
  };
  $("pipReload").onclick = () => { $("pipFrame").src = $("pipUrl").value; };
  $("pipClose").onclick = () => $("pipWindow").classList.add("hidden");
}

// --- BOOTSTRAP ---
applyTheme(appState.theme);
syncSprites();
bindEvents();
resizeCanvas();
renderAllUI();
fetch("/api/state").then(r => r.ok ? r.json() : null).then(hydrateFromServer).catch(() => {});
connectWS();
lastFrameTs = performance.now();
rafId = requestAnimationFrame(tick);
