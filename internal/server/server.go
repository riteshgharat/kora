package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gorilla/websocket"

	"kora/internal/cli"
	"kora/internal/hr"
	"kora/internal/models"
	"kora/internal/state"
	"kora/internal/store"
	"kora/internal/telemetry"
	"kora/internal/tools"
)

const maxRingEvents = 200

type WSMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

type Server struct {
	mu         sync.RWMutex
	clientsMu  sync.RWMutex
	activeRoot string
	state      models.ProjectState
	agents     []models.AgentConfig
	ringEvents []models.Event
	questions  []models.QuestionRequest
	clients    map[*websocket.Conn]bool
	watcher    *fsnotify.Watcher
	webFS      fs.FS
	upgrader   websocket.Upgrader
}

func isLocalhostOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func New(initialRoot string, webFS fs.FS) (*Server, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	s := &Server{
		clients:  make(map[*websocket.Conn]bool),
		watcher:  w,
		webFS:    webFS,
		upgrader: websocket.Upgrader{CheckOrigin: isLocalhostOrigin},
	}
	if err := s.loadWorkspace(initialRoot); err != nil {
		return nil, err
	}
	go s.watchLoop()
	return s, nil
}

// Close releases server watcher and active WebSocket client connections.
func (s *Server) Close() error {
	s.clientsMu.Lock()
	for c := range s.clients {
		_ = c.Close()
		delete(s.clients, c)
	}
	s.clientsMu.Unlock()
	if s.watcher != nil {
		return s.watcher.Close()
	}
	return nil
}

// loadWorkspace swaps ONLY the active workspace into RAM (0 MB for dormant projects).
func (s *Server) loadWorkspace(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	_ = cli.RegisterProject(abs)

	// Remove previous watches
	for _, wp := range s.watcher.WatchList() {
		_ = s.watcher.Remove(wp)
	}

	s.mu.Lock()
	s.activeRoot = abs
	s.agents, _ = cli.LoadAgents(abs)
	s.state = loadProjectState(abs)
	s.ringEvents = loadRecentEvents(abs, maxRingEvents)
	s.questions = loadQuestions(abs)
	s.applyEventsToAgents()
	s.mu.Unlock()

	stateDir := models.ResolveReadStateDir(abs)
	for _, dir := range []string{stateDir, filepath.Join(stateDir, "recordings"), filepath.Join(stateDir, "vdocs")} {
		if _, err := os.Stat(dir); err == nil {
			_ = s.watcher.Add(dir)
		}
	}

	reg, _ := cli.LoadRegistry()
	reg.ActivePath = abs
	_ = cli.SaveRegistry(reg)
	return nil
}

func (s *Server) applyEventsToAgents() {
	byName := map[string]int{}
	for i := range s.agents {
		byName[strings.ToLower(s.agents[i].Name)] = i
	}
	for _, ev := range s.ringEvents {
		if idx, ok := byName[strings.ToLower(ev.Agent)]; ok {
			if ev.Status != "" {
				s.agents[idx].Status = ev.Status
			}
			if ev.Tool != "" {
				s.agents[idx].LastTool = ev.Tool
				s.agents[idx].LastToolType = ev.ToolType
			}
			if ev.Msg != "" {
				s.agents[idx].LastMsg = ev.Msg
			}
		}
	}
}

func (s *Server) watchLoop() {
	var debounce *time.Timer
	for {
		select {
		case ev, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if debounce != nil {
				debounce.Stop()
			}
			debounce = time.AfterFunc(120*time.Millisecond, func() {
				s.mu.Lock()
				root := s.activeRoot
				s.agents, _ = cli.LoadAgents(root)
				s.state = loadProjectState(root)
				s.ringEvents = loadRecentEvents(root, maxRingEvents)
				s.questions = loadQuestions(root)
				s.applyEventsToAgents()
				s.mu.Unlock()
				s.broadcast(WSMessage{Type: "state_sync", Payload: s.snapshot()})
			})
		case _, ok := <-s.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (s *Server) Start(port int, openBrowser bool) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/projects", s.handleProjects)
	mux.HandleFunc("/api/projects/switch", s.handleSwitchProject)
	mux.HandleFunc("/api/projects/add", s.handleAddProject)
	mux.HandleFunc("/api/mode", s.handleMode)
	mux.HandleFunc("/api/hr/staff", s.handleHRStaff)
	mux.HandleFunc("/api/hr/hire", s.handleHRHire)
	mux.HandleFunc("/api/hr/fire", s.handleHRFire)
	mux.HandleFunc("/api/tools/doctor", s.handleToolsDoctor)
	mux.HandleFunc("/api/tools/sync", s.handleToolsSync)
	mux.HandleFunc("/api/tools/disable", s.handleToolsDisable)
	mux.HandleFunc("/api/tools/allocate", s.handleToolsAllocate)
	mux.HandleFunc("/api/agents", s.handleSaveAgent)
	mux.HandleFunc("/api/avatars", s.handleUploadAvatar)
	mux.HandleFunc("/api/tasks", s.handleTasks)
	mux.HandleFunc("/api/emit", s.handleEmit)
	mux.HandleFunc("/api/agui/events", s.handleAGUIEvents)
	mux.HandleFunc("/api/questions", s.handleQuestions)
	mux.HandleFunc("/api/questions/answer", s.handleQuestionAnswer)
	mux.HandleFunc("/recordings/", s.handleRecordingFile)
	mux.HandleFunc("/avatars/", s.handleAvatarFile)

	sub, err := fs.Sub(s.webFS, "web")
	if err != nil {
		return err
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := fmt.Sprintf("http://%s", addr)
	fmt.Printf("[kora] Virtual Agent Office listening on %s (workspace: %s)\n", url, s.activeRoot)
	if openBrowser {
		go openURL(url)
	}
	return http.ListenAndServe(addr, mux)
}

func (s *Server) snapshot() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	reg, _ := cli.LoadRegistry()
	routing := loadRoutingConfig(s.activeRoot)
	var hiredAgents, vaultAgents []models.AgentConfig
	for _, a := range s.agents {
		if a.Hired {
			hiredAgents = append(hiredAgents, a)
		} else {
			vaultAgents = append(vaultAgents, a)
		}
	}
	activeMode := s.state.ActiveMode
	if activeMode == "" {
		activeMode = "roundtable"
	}
	questionsCopy := make([]models.QuestionRequest, len(s.questions))
	copy(questionsCopy, s.questions)
	s.clientsMu.RLock()
	wsClients := len(s.clients)
	s.clientsMu.RUnlock()
	return map[string]any{
		"active_root":    s.activeRoot,
		"state":          s.state,
		"routing":        routing,
		"active_mode":    activeMode,
		"hired_agents":   hiredAgents,
		"vault_agents":   vaultAgents,
		"agents":         s.agents,
		"audit_summary":  state.SummarizeAudit(s.activeRoot),
		"tools_registry": tools.LoadRegistry(s.activeRoot),
		"events":         s.ringEvents,
		"questions":      questionsCopy,
		"ws_clients":     wsClients,
		"tasks":          parseTasksMarkdown(filepath.Join(models.ResolveReadStateDir(s.activeRoot), "vdocs", "TASKS.md")),
		"recordings":     listRecordings(filepath.Join(models.ResolveReadStateDir(s.activeRoot), "recordings")),
		"projects":       reg.Projects,
	}
}

func (s *Server) broadcast(msg WSMessage) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	s.clientsMu.RLock()
	conns := make([]*websocket.Conn, 0, len(s.clients))
	for c := range s.clients {
		conns = append(conns, c)
	}
	s.clientsMu.RUnlock()

	for _, c := range conns {
		if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
			_ = c.Close()
			s.clientsMu.Lock()
			delete(s.clients, c)
			s.clientsMu.Unlock()
		}
	}
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.clientsMu.Lock()
	s.clients[conn] = true
	s.clientsMu.Unlock()

	initMsg, _ := json.Marshal(WSMessage{Type: "state_sync", Payload: s.snapshot()})
	_ = conn.WriteMessage(websocket.TextMessage, initMsg)

	defer func() {
		s.clientsMu.Lock()
		delete(s.clients, conn)
		s.clientsMu.Unlock()
		_ = conn.Close()
	}()
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) handleAGUIEvents(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	root := s.activeRoot
	s.mu.RUnlock()

	events, err := state.ListEventsSince(root, 0, maxRingEvents)
	if err != nil {
		events = loadRecentEvents(root, maxRingEvents)
	}
	var traces []telemetry.TraceEvent
	if runID := strings.TrimSpace(r.URL.Query().Get("run_id")); runID != "" {
		if dbStore, serr := store.Open(root); serr == nil {
			traces, _ = telemetry.ListTracesByRun(dbStore, runID)
			_ = dbStore.Close()
		}
	}
	writeJSON(w, map[string]any{
		"protocol": "ag-ui",
		"events":   events,
		"traces":   traces,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.snapshot())
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	reg, _ := cli.LoadRegistry()
	writeJSON(w, reg)
}

func (s *Server) handleSwitchProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	if err := s.loadWorkspace(body.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, snap)
}

func (s *Server) handleAddProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	if err := cli.RegisterProject(body.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, s.snapshot())
}

func (s *Server) handleMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Mode        string `json:"mode"`
		ActiveMode  string `json:"active_mode"`
		ProjectMode string `json:"project_mode"`
		Force       bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	targetActive := body.ActiveMode
	if targetActive == "" && state.IsValidActiveMode(body.Mode) {
		targetActive = body.Mode
	}

	if targetActive != "" {
		res, err := state.TransitionMode(s.activeRoot, targetActive, body.Force)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		_ = s.loadWorkspace(s.activeRoot)
		snap := s.snapshot()
		s.broadcast(WSMessage{Type: "mode_changed", Payload: res})
		s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
		writeJSON(w, snap)
		return
	}

	projMode := body.ProjectMode
	if projMode == "" {
		projMode = body.Mode
	}
	if projMode == "" {
		http.Error(w, "mode or active_mode required", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	s.state.ProjectMode = projMode
	s.state.BudgetCap = models.ModeBudgetCap(projMode)
	s.state.UpdatedAt = time.Now().UTC()
	p := filepath.Join(models.ResolveWriteStateDir(s.activeRoot), "PROJECT_STATE.json")
	b, _ := json.MarshalIndent(s.state, "", "  ")
	_ = os.WriteFile(p, append(b, '\n'), 0o644)
	s.mu.Unlock()

	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, snap)
}

func (s *Server) handleHRStaff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	prop, err := hr.StaffPlan(s.activeRoot)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, prop)
}

func (s *Server) handleHRHire(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Target) == "" {
		http.Error(w, "target required", http.StatusBadRequest)
		return
	}
	vaultDir, err := hr.DefaultVaultDir()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	res, err := hr.Hire(s.activeRoot, vaultDir, body.Target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = s.loadWorkspace(s.activeRoot)
	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, res)
}

func (s *Server) handleHRFire(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Target) == "" {
		http.Error(w, "target required", http.StatusBadRequest)
		return
	}
	res, err := hr.Fire(s.activeRoot, body.Target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = s.loadWorkspace(s.activeRoot)
	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, res)
}

func (s *Server) handleToolsDoctor(w http.ResponseWriter, r *http.Request) {
	entries, err := tools.Doctor(s.activeRoot)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"tools": entries})
}

func (s *Server) handleToolsSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Harness string `json:"harness"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := tools.Sync(s.activeRoot, body.Harness)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, res)
}

func (s *Server) handleToolsDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		http.Error(w, "name required", http.StatusBadRequest)
		return
	}
	if err := tools.Disable(s.activeRoot, body.Name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"disabled": body.Name})
}

func (s *Server) handleToolsAllocate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var entry models.ToolRegistryEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil || strings.TrimSpace(entry.Name) == "" {
		http.Error(w, "valid tool entry required", http.StatusBadRequest)
		return
	}
	reg, err := tools.Allocate(s.activeRoot, entry)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, reg)
}

func (s *Server) handleSaveAgent(w http.ResponseWriter, r *http.Request) {
	var incoming models.AgentConfig
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil || incoming.Name == "" {
		http.Error(w, "invalid agent payload", http.StatusBadRequest)
		return
	}
	if incoming.ID == "" {
		incoming.ID = strings.ToLower(strings.ReplaceAll(incoming.Name, " ", "-"))
	}
	if incoming.Status == "" {
		incoming.Status = "idle"
	}

	s.mu.Lock()
	updated := false
	for i := range s.agents {
		if s.agents[i].ID == incoming.ID {
			s.agents[i] = incoming
			updated = true
			break
		}
	}
	if !updated {
		s.agents = append(s.agents, incoming)
	}
	p := filepath.Join(models.ResolveWriteStateDir(s.activeRoot), "agents.config.json")
	b, _ := json.MarshalIndent(s.agents, "", "  ")
	_ = os.WriteFile(p, append(b, '\n'), 0o644)
	s.mu.Unlock()

	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, snap)
}

func (s *Server) handleUploadAvatar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		http.Error(w, "file too large (max 4MB)", http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		http.Error(w, "missing avatar field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".png" && ext != ".svg" && ext != ".webp" && ext != ".jpg" {
		http.Error(w, "only png/svg/webp/jpg allowed", http.StatusBadRequest)
		return
	}
	safeName := fmt.Sprintf("avatar-%d%s", time.Now().UnixNano(), ext)
	s.mu.RLock()
	dstPath := filepath.Join(models.ResolveWriteStateDir(s.activeRoot), "avatars", safeName)
	s.mu.RUnlock()
	_ = os.MkdirAll(filepath.Dir(dstPath), 0o755)

	dst, err := os.Create(dstPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer dst.Close()
	_, _ = io.Copy(dst, file)

	writeJSON(w, map[string]string{"avatar": "custom:" + safeName, "url": "/avatars/" + safeName})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	var tasks []models.TaskItem
	if err := json.NewDecoder(r.Body).Decode(&tasks); err != nil {
		http.Error(w, "invalid tasks payload", http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	p := filepath.Join(models.ResolveWriteStateDir(s.activeRoot), "vdocs", "TASKS.md")
	s.mu.RUnlock()
	if err := writeTasksMarkdown(p, tasks); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	snap := s.snapshot()
	s.broadcast(WSMessage{Type: "state_sync", Payload: snap})
	writeJSON(w, snap)
}

func (s *Server) handleEmit(w http.ResponseWriter, r *http.Request) {
	var ev models.Event
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("evt-%d", time.Now().UnixNano())
	}
	if ev.TS.IsZero() {
		ev.TS = time.Now().UTC()
	}

	s.mu.Lock()
	if r.URL.Query().Get("skip_write") != "1" {
		_ = cli.AppendEvent(s.activeRoot, ev)
	}
	s.ringEvents = append(s.ringEvents, ev)
	if len(s.ringEvents) > maxRingEvents {
		s.ringEvents = s.ringEvents[len(s.ringEvents)-maxRingEvents:]
	}
	s.applyEventsToAgents()
	s.mu.Unlock()

	s.broadcast(WSMessage{Type: "event", Payload: ev})
	s.broadcast(WSMessage{Type: "state_sync", Payload: s.snapshot()})
	writeJSON(w, ev)
}

func (s *Server) handleQuestions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		s.mu.RLock()
		wsClients := len(s.clients)
		questions := make([]models.QuestionRequest, len(s.questions))
		copy(questions, s.questions)
		s.mu.RUnlock()

		if id != "" {
			for _, q := range questions {
				if q.ID == id {
					writeJSON(w, q)
					return
				}
			}
			http.Error(w, "question not found", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{
			"ws_clients": wsClients,
			"questions":  questions,
		})
	case http.MethodPost:
		var q models.QuestionRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			http.Error(w, "invalid question payload", http.StatusBadRequest)
			return
		}
		q.Question = strings.TrimSpace(q.Question)
		if q.Question == "" {
			http.Error(w, "question is required", http.StatusBadRequest)
			return
		}
		if q.ID == "" {
			q.ID = fmt.Sprintf("q-%d", time.Now().UTC().UnixNano())
		}
		if q.TS.IsZero() {
			q.TS = time.Now().UTC()
		}
		if q.Status == "" {
			q.Status = "pending"
		}
		for i := range q.Options {
			if strings.TrimSpace(q.Options[i].ID) == "" {
				if i < 26 {
					q.Options[i].ID = string(rune('A' + i))
				} else {
					q.Options[i].ID = fmt.Sprintf("O%d", i+1)
				}
			}
		}

		s.mu.Lock()
		if r.URL.Query().Get("skip_write") != "1" {
			if err := appendQuestionRecord(s.activeRoot, q); err != nil {
				s.mu.Unlock()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		upsertQuestion(&s.questions, q)
		s.mu.Unlock()

		s.broadcast(WSMessage{Type: "question_asked", Payload: q})
		writeJSON(w, q)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleQuestionAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID          string   `json:"id"`
		SelectedIDs []string `json:"selected_ids"`
		CustomText  string   `json:"custom_text"`
		AnsweredBy  string   `json:"answered_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid answer payload", http.StatusBadRequest)
		return
	}
	body.ID = strings.TrimSpace(body.ID)
	if body.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if body.AnsweredBy == "" {
		body.AnsweredBy = "dashboard"
	}

	s.mu.Lock()
	foundIdx := -1
	for i := range s.questions {
		if s.questions[i].ID == body.ID {
			foundIdx = i
			break
		}
	}
	if foundIdx == -1 {
		s.mu.Unlock()
		http.Error(w, "question not found", http.StatusNotFound)
		return
	}
	updated := s.questions[foundIdx]
	updated.Status = "answered"
	updated.Answer = &models.QuestionAnswer{
		SelectedIDs: body.SelectedIDs,
		CustomText:  strings.TrimSpace(body.CustomText),
		AnsweredBy:  body.AnsweredBy,
		AnsweredAt:  time.Now().UTC(),
	}
	if err := appendQuestionRecord(s.activeRoot, updated); err != nil {
		s.mu.Unlock()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.questions[foundIdx] = updated
	s.mu.Unlock()

	s.broadcast(WSMessage{Type: "question_answered", Payload: updated})
	s.broadcast(WSMessage{Type: "state_sync", Payload: s.snapshot()})
	writeJSON(w, updated)
}

func (s *Server) handleRecordingFile(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/recordings/"))
	s.mu.RLock()
	p := filepath.Join(models.ResolveReadStateDir(s.activeRoot), "recordings", name)
	s.mu.RUnlock()
	// http.ServeFile natively supports HTTP Range requests for .webm video streaming!
	http.ServeFile(w, r, p)
}

func (s *Server) handleAvatarFile(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/avatars/"))
	s.mu.RLock()
	p := filepath.Join(models.ResolveReadStateDir(s.activeRoot), "avatars", name)
	s.mu.RUnlock()
	http.ServeFile(w, r, p)
}

// --- Local File Parsers ---

func loadRoutingConfig(root string) models.RoutingConfig {
	p := filepath.Join(models.ResolveReadStateDir(root), "routing.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return models.DefaultRoutingConfig()
	}
	var rc models.RoutingConfig
	if json.Unmarshal(raw, &rc) != nil || len(rc.ModeOrder) == 0 {
		return models.DefaultRoutingConfig()
	}
	return rc
}

func loadProjectState(root string) models.ProjectState {
	if st, ver, err := state.GetProjectState(root); err == nil && ver > 0 {
		if st.BudgetCap == "" {
			st.BudgetCap = models.ModeBudgetCap(st.ProjectMode)
		}
		return st
	}
	p := filepath.Join(models.ResolveReadStateDir(root), "PROJECT_STATE.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return models.ProjectState{
			Studio: "kora", ProjectName: filepath.Base(root),
			ProjectMode: "mvp", BudgetCap: models.ModeBudgetCap("mvp"),
		}
	}
	var st models.ProjectState
	_ = json.Unmarshal(raw, &st)
	if st.BudgetCap == "" {
		st.BudgetCap = models.ModeBudgetCap(st.ProjectMode)
	}
	return st
}

func loadRecentEvents(root string, capN int) []models.Event {
	if events, err := state.ListEventsSince(root, 0, capN); err == nil && len(events) > 0 {
		return events
	}
	p := filepath.Join(models.ResolveReadStateDir(root), "events.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return []models.Event{}
	}
	defer f.Close()

	var all []models.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev models.Event
		if json.Unmarshal([]byte(line), &ev) == nil {
			all = append(all, ev)
		}
	}
	if len(all) > capN {
		return all[len(all)-capN:]
	}
	return all
}

func loadQuestions(root string) []models.QuestionRequest {
	p := filepath.Join(models.ResolveReadStateDir(root), "questions.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return []models.QuestionRequest{}
	}
	defer f.Close()

	out := []models.QuestionRequest{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var q models.QuestionRequest
		if json.Unmarshal([]byte(line), &q) == nil && q.ID != "" {
			upsertQuestion(&out, q)
		}
	}
	return out
}

func upsertQuestion(list *[]models.QuestionRequest, q models.QuestionRequest) {
	for i := range *list {
		if (*list)[i].ID == q.ID {
			(*list)[i] = q
			return
		}
	}
	*list = append(*list, q)
}

func appendQuestionRecord(root string, q models.QuestionRequest) error {
	p := filepath.Join(models.ResolveWriteStateDir(root), "questions.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

func parseTasksMarkdown(path string) []models.TaskItem {
	raw, err := os.ReadFile(path)
	if err != nil {
		return []models.TaskItem{}
	}
	var tasks []models.TaskItem
	col := "Discovery"
	idx := 1
	for _, line := range strings.Split(string(raw), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## ") {
			col = strings.TrimSpace(strings.TrimPrefix(trim, "## "))
			continue
		}
		if strings.HasPrefix(trim, "- [ ] ") || strings.HasPrefix(trim, "- [x] ") || strings.HasPrefix(trim, "- [X] ") {
			done := !strings.HasPrefix(trim, "- [ ] ")
			title := strings.TrimSpace(trim[6:])
			owner := "CEO & Orchestrator"
			if i := strings.LastIndex(title, "(@"); i != -1 && strings.HasSuffix(title, ")") {
				owner = strings.TrimSuffix(title[i+2:], ")")
				title = strings.TrimSpace(title[:i])
			}
			tasks = append(tasks, models.TaskItem{
				ID:     fmt.Sprintf("t-%d", idx),
				Title:  title,
				Column: col,
				Owner:  owner,
				Done:   done,
			})
			idx++
		}
	}
	return tasks
}

func writeTasksMarkdown(path string, tasks []models.TaskItem) error {
	cols := []string{"Discovery", "Design, Arch & AI", "Building", "QA & Optics", "Deploy & GTM"}
	grouped := map[string][]models.TaskItem{}
	for _, t := range tasks {
		grouped[t.Column] = append(grouped[t.Column], t)
	}
	var sb strings.Builder
	sb.WriteString("# Sprint Task Board\n\n")
	for _, c := range cols {
		sb.WriteString("## " + c + "\n")
		for _, t := range grouped[c] {
			box := "[ ]"
			if t.Done {
				box = "[x]"
			}
			owner := t.Owner
			if owner == "" {
				owner = "CEO & Orchestrator"
			}
			sb.WriteString(fmt.Sprintf("- %s %s (@%s)\n", box, t.Title, owner))
		}
		sb.WriteString("\n")
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func listRecordings(dir string) []models.RecordingItem {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []models.RecordingItem{}
	}
	var out []models.RecordingItem
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		kind := ""
		if ext == ".webm" || ext == ".mp4" {
			kind = "video"
		} else if ext == ".png" || ext == ".jpg" || ext == ".webp" {
			kind = "image"
		} else {
			continue
		}
		info, _ := e.Info()
		step := "XPath -> Text -> OCR -> Image -> AI Recovery"
		out = append(out, models.RecordingItem{
			Name:       e.Name(),
			URL:        "/recordings/" + e.Name(),
			Kind:       kind,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime(),
			OpticsStep: step,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModifiedAt.After(out[j].ModifiedAt) })
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
