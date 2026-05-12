package httptransport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api/internal/domain"
)

type mockService struct{}

func (m mockService) CreateDepartment(context.Context, string, *int64) (domain.Department, error) {
	return domain.Department{ID: 1, Name: "Backend"}, nil
}

func (m mockService) CreateEmployee(context.Context, int64, string, string, *time.Time) (domain.Employee, error) {
	return domain.Employee{}, nil
}

func (m mockService) GetDepartmentTree(context.Context, int64, int, bool) (domain.Department, error) {
	return domain.Department{}, nil
}

func (m mockService) UpdateDepartment(context.Context, int64, *string, *int64) (domain.Department, error) {
	return domain.Department{}, nil
}

func (m mockService) DeleteDepartment(context.Context, int64, string, *int64) error {
	return nil
}

func TestCreateDepartmentValidation(t *testing.T) {
	app := &App{svc: mockService{}, mux: http.NewServeMux()}
	app.routes()

	req := httptest.NewRequest(http.MethodPost, "/departments/", bytes.NewBufferString(`{"name":"   "}`))
	rec := httptest.NewRecorder()

	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateDepartmentWithTrailingSlash(t *testing.T) {
	app := &App{svc: mockService{}, mux: http.NewServeMux()}
	app.routes()

	req := httptest.NewRequest(http.MethodPost, "/departments/", bytes.NewBufferString(`{"name":"Backend"}`))
	rec := httptest.NewRecorder()

	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}