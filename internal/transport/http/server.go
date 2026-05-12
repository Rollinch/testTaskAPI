package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api/internal/config"
	"api/internal/domain"
	"api/internal/service"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type DepartmentService interface {
	CreateDepartment(ctx context.Context, name string, parentID *int64) (domain.Department, error)
	CreateEmployee(ctx context.Context, departmentID int64, fullName, position string, hiredAt *time.Time) (domain.Employee, error)
	GetDepartmentTree(ctx context.Context, id int64, depth int, includeEmployees bool) (domain.Department, error)
	UpdateDepartment(ctx context.Context, id int64, name *string, parentID *int64) (domain.Department, error)
	DeleteDepartment(ctx context.Context, id int64, mode string, reassignTo *int64) error
}

type App struct {
	svc DepartmentService
	mux *http.ServeMux
}

func NewApp(cfg config.Config) (*App, error) {
	db, err := gorm.Open(postgres.Open(cfg.DBDSN), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	app := &App{svc: service.New(db), mux: http.NewServeMux()}
	app.routes()
	return app, nil
}

func (a *App) Handler() http.Handler { return a.mux }

func (a *App) routes() {
	a.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	a.mux.HandleFunc("/departments", a.departmentsRoot)
	a.mux.HandleFunc("/departments/", a.departmentsSub)
}

func validateRequiredString(value, field string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < 1 || len(trimmed) > 200 {
		return "", fmt.Errorf("%s must be 1..200 characters and not empty", field)
	}
	return trimmed, nil
}

func (a *App) departmentsRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/departments" && r.URL.Path != "/departments/" {
		notFound(w)
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parent_id"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		badRequest(w, err)
		return
	}
	if req.ParentID != nil && *req.ParentID <= 0 {
		badRequest(w, fmt.Errorf("parent_id must be greater than zero or null"))
		return
	}

	name, err := validateRequiredString(req.Name, "name")
	if err != nil {
		badRequest(w, err)
		return
	}

	dept, err := a.svc.CreateDepartment(r.Context(), name, req.ParentID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, departmentResponse(dept))
}

func (a *App) departmentsSub(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/departments/")
	if path == "" {
		if r.Method == http.MethodPost {
			a.departmentsRoot(w, r)
			return
		}
		methodNotAllowed(w)
		return
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, errors.New("invalid department id"))
		return
	}

	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			a.getDepartment(w, r, id)
		case http.MethodPatch:
			a.patchDepartment(w, r, id)
		case http.MethodDelete:
			a.deleteDepartment(w, r, id)
		default:
			methodNotAllowed(w)
		}
		return
	}

	if len(parts) == 2 && parts[1] == "employees" {
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		a.createEmployee(w, r, id)
		return
	}

	notFound(w)
}

func (a *App) createEmployee(w http.ResponseWriter, r *http.Request, departmentID int64) {
	var req struct {
		FullName string  `json:"full_name"`
		Position string  `json:"position"`
		HiredAt  *string `json:"hired_at"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		badRequest(w, err)
		return
	}

	fullName, err := validateRequiredString(req.FullName, "full_name")
	if err != nil {
		badRequest(w, err)
		return
	}

	position, err := validateRequiredString(req.Position, "position")
	if err != nil {
		badRequest(w, err)
		return
	}

	var hiredAt *time.Time
	if req.HiredAt != nil && strings.TrimSpace(*req.HiredAt) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*req.HiredAt))
		if err != nil {
			badRequest(w, fmt.Errorf("hired_at must be YYYY-MM-DD"))
			return
		}
		hiredAt = &parsed
	}

	emp, err := a.svc.CreateEmployee(r.Context(), departmentID, fullName, position, hiredAt)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, employeeResponse(emp))
}

func (a *App) getDepartment(w http.ResponseWriter, r *http.Request, id int64) {
	depth := 1
	if v := r.URL.Query().Get("depth"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil {
			badRequest(w, fmt.Errorf("invalid depth"))
			return
		}
		depth = parsed
	}
	if depth < 0 || depth > 5 {
		badRequest(w, fmt.Errorf("depth must be between 0 and 5"))
		return
	}

	includeEmployees := true
	if v := r.URL.Query().Get("include_employees"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			badRequest(w, fmt.Errorf("invalid include_employees"))
			return
		}
		includeEmployees = parsed
	}

	dept, err := a.svc.GetDepartmentTree(r.Context(), id, depth, includeEmployees)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := map[string]any{
		"department": departmentResponse(dept),
		"children":   departmentTreeResponses(dept.Children, includeEmployees),
	}
	if includeEmployees {
		resp["employees"] = employeeResponses(dept.Employees)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) patchDepartment(w http.ResponseWriter, r *http.Request, id int64) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r.Body, &raw); err != nil {
		badRequest(w, err)
		return
	}

	var (
		name     *string
		parentID *int64
	)

	if v, ok := raw["name"]; ok {
		if string(v) == "null" {
			badRequest(w, fmt.Errorf("name cannot be null"))
			return
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			badRequest(w, fmt.Errorf("invalid name"))
			return
		}
		trimmed, err := validateRequiredString(s, "name")
		if err != nil {
			badRequest(w, err)
			return
		}
		name = &trimmed
	}

	if v, ok := raw["parent_id"]; ok {
		if string(v) == "null" {
			zero := int64(0)
			parentID = &zero
		} else {
			var p int64
			if err := json.Unmarshal(v, &p); err != nil || p <= 0 {
				badRequest(w, fmt.Errorf("parent_id must be greater than zero or null"))
				return
			}
			parentID = &p
		}
	}

	dept, err := a.svc.UpdateDepartment(r.Context(), id, name, parentID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, departmentResponse(dept))
}

func (a *App) deleteDepartment(w http.ResponseWriter, r *http.Request, id int64) {
	mode := r.URL.Query().Get("mode")
	var reassignTo *int64
	if v := r.URL.Query().Get("reassign_to_department_id"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil || parsed <= 0 {
			badRequest(w, fmt.Errorf("invalid reassign_to_department_id"))
			return
		}
		reassignTo = &parsed
	}
	if err := a.svc.DeleteDepartment(r.Context(), id, mode, reassignTo); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func departmentResponse(d domain.Department) map[string]any {
	return map[string]any{
		"id":         d.ID,
		"name":       d.Name,
		"parent_id":   d.ParentID,
		"created_at": d.CreatedAt,
	}
}

func employeeResponse(e domain.Employee) map[string]any {
	var hiredAt *string
	if e.HiredAt != nil {
		s := e.HiredAt.Format("2006-01-02")
		hiredAt = &s
	}
	return map[string]any{
		"id":            e.ID,
		"department_id":  e.DepartmentID,
		"full_name":     e.FullName,
		"position":      e.Position,
		"hired_at":      hiredAt,
		"created_at":    e.CreatedAt,
	}
}

func employeeResponses(items []domain.Employee) []map[string]any {
	res := make([]map[string]any, 0, len(items))
	for _, item := range items {
		res = append(res, employeeResponse(item))
	}
	return res
}

func departmentTreeResponses(items []domain.Department, includeEmployees bool) []map[string]any {
	res := make([]map[string]any, 0, len(items))
	for _, item := range items {
		node := map[string]any{
			"department": departmentResponse(item),
			"children":   departmentTreeResponses(item.Children, includeEmployees),
		}
		if includeEmployees {
			node["employees"] = employeeResponses(item.Employees)
		}
		res = append(res, node)
	}
	return res
}

func decodeJSON(body io.ReadCloser, dst any) error {
	defer body.Close()
	dec := json.NewDecoder(io.LimitReader(body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		notFound(w)
	case errors.Is(err, service.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, service.ErrBadRequest):
		badRequest(w, err)
	default:
		log.Printf("internal error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}

func badRequest(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}