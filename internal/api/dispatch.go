package api

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"alcovia-tools/internal/helper"
	"alcovia-tools/internal/store"
	"alcovia-tools/internal/tools"
)

const maxRequestBody = 1 << 20 // 1 MiB

// Request is the body of POST /tools/<tool_name>.
type Request struct {
	CallerID string         `json:"caller_id"`
	Role     string         `json:"role"`
	Args     map[string]any `json:"args"`
}

// Actor is a validated caller together with the students it may act for. The
// dispatcher builds it once so handlers never have to re-derive permissions.
type Actor struct {
	ID         string
	Role       string
	StudentIDs []string
}

// CanActFor reports whether the actor may act for the given student.
func (a Actor) CanActFor(studentID string) bool {
	return slices.Contains(a.StudentIDs, studentID)
}

// Handler runs one tool for an already-authenticated actor.
type Handler func(a Actor, args map[string]any) (any, *ToolError)

// Dispatcher routes POST /tools/<tool_name> to the matching handler and writes
// the standard success or error envelope.
type Dispatcher struct {
	store    *store.Store
	handlers map[string]Handler
}

// NewDispatcher builds a dispatcher with every implemented tool registered.
func NewDispatcher(st *store.Store) *Dispatcher {
	d := &Dispatcher{store: st, handlers: make(map[string]Handler)}
	d.Register(tools.NameListStudents, hListStudents(st))
	d.Register(tools.NameGetRoadmap, hGetRoadMap(st))
	d.Register(tools.NameListSessions, hListSessions(st))
	d.Register(tools.NameGetProgress, hGetProgress(st))
	d.Register(tools.NameSearchFAQs, hSearchFAQs(st))
	d.Register(tools.NameReschedule, hRescheduleSession(st))
	d.Register(tools.NameEscalateToCoach, hEscalateToCoach(st))
	d.Register(tools.NameLogFeedback, hLogFeedback(st))
	return d
}

// Register adds one tool handler under its exact tool name.
func (d *Dispatcher) Register(name string, h Handler) {
	d.handlers[name] = h
}

func (d *Dispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		helper.RespondWithError(w, http.StatusMethodNotAllowed, CodeInvalidRequest,
			"POST is required for /tools/<tool_name>")
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/tools/")
	if name == "" || strings.Contains(name, "/") {
		helper.RespondWithError(w, http.StatusNotFound, CodeNotFound, "unknown tool")
		return
	}
	h, ok := d.handlers[name]
	if !ok {
		helper.RespondWithError(w, http.StatusNotFound, CodeNotFound, "unknown tool: "+name)
		return
	}

	var req Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := dec.Decode(&req); err != nil {
		helper.RespondWithError(w, http.StatusBadRequest, CodeInvalidRequest,
			"request body must be a JSON object with caller_id, role and args")
		return
	}
	if req.Args == nil {
		req.Args = map[string]any{}
	}

	actor, terr := d.authenticate(req)
	if terr != nil {
		helper.RespondWithError(w, httpStatusFor(terr.Code), terr.Code, terr.Message)
		return
	}

	data, terr := h(actor, req.Args)
	if terr != nil {
		helper.RespondWithError(w, httpStatusFor(terr.Code), terr.Code, terr.Message)
		return
	}

	// Action tools are recorded only after they succeed; reads are not logged.
	if isActionTool(name) {
		entry := store.ActionLogEntry{
			Timestamp: d.store.Now().Format(time.RFC3339),
			CallerID:  actor.ID,
			Role:      actor.Role,
			Tool:      name,
			Args:      req.Args,
			Result:    data,
		}
		if err := d.store.AppendAction(entry); err != nil {
			log.Printf("append action log for %s: %v", name, err)
		}
	}

	helper.RespondWithData(w, http.StatusOK, data)
}

// authenticate validates the caller identity and resolves the students it may
// act for. An unknown caller or role is forbidden, never not_found: the caller
// must not learn which ids exist.
func (d *Dispatcher) authenticate(req Request) (Actor, *ToolError) {
	id := store.CanonicalID(req.CallerID)
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if id == "" {
		return Actor{}, forbidden("caller_id is required")
	}

	switch role {
	case RoleTeen:
		if _, ok := d.store.Student(id); !ok {
			return Actor{}, forbidden("caller is not a known student")
		}
		return Actor{ID: id, Role: role, StudentIDs: []string{id}}, nil
	case RoleParent:
		p, ok := d.store.Parent(id)
		if !ok {
			return Actor{}, forbidden("caller is not a known parent")
		}
		return Actor{ID: id, Role: role, StudentIDs: p.StudentIDs}, nil
	case RoleCoach:
		c, ok := d.store.Coach(id)
		if !ok {
			return Actor{}, forbidden("caller is not a known coach")
		}
		return Actor{ID: id, Role: role, StudentIDs: c.StudentIDs}, nil
	default:
		return Actor{}, forbidden(`role must be one of "teen", "parent" or "coach"`)
	}
}

func isActionTool(name string) bool {
	switch name {
	case tools.NameReschedule, tools.NameEscalateToCoach, tools.NameLogFeedback:
		return true
	}
	return false
}
