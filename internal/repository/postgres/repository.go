package postgres

import (
	"context"
	"strings"

	"api/internal/domain"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) WithDB(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) AutoMigrate() error {
	return r.db.AutoMigrate(&domain.Department{}, &domain.Employee{})
}

func (r *Repository) CreateDepartment(ctx context.Context, dept *domain.Department) error {
	return r.db.WithContext(ctx).Create(dept).Error
}

func (r *Repository) CreateEmployee(ctx context.Context, emp *domain.Employee) error {
	return r.db.WithContext(ctx).Create(emp).Error
}

func (r *Repository) GetDepartmentByID(ctx context.Context, id int64) (domain.Department, error) {
	var dept domain.Department
	err := r.db.WithContext(ctx).First(&dept, id).Error
	return dept, err
}

func (r *Repository) DepartmentExists(ctx context.Context, id int64) (bool, error) {
	var cnt int64
	err := r.db.WithContext(ctx).Model(&domain.Department{}).Where("id = ?", id).Count(&cnt).Error
	return cnt > 0, err
}

func (r *Repository) SiblingNameExists(ctx context.Context, parentID *int64, name string, excludeID *int64) (bool, error) {
	q := r.db.WithContext(ctx).Model(&domain.Department{}).Where("name = ?", name)
	if parentID == nil {
		q = q.Where("parent_id IS NULL")
	} else {
		q = q.Where("parent_id = ?", *parentID)
	}
	if excludeID != nil {
		q = q.Where("id <> ?", *excludeID)
	}
	var cnt int64
	err := q.Count(&cnt).Error
	return cnt > 0, err
}

func (r *Repository) ListChildren(ctx context.Context, parentID int64) ([]domain.Department, error) {
	var items []domain.Department
	err := r.db.WithContext(ctx).
		Where("parent_id = ?", parentID).
		Order("name ASC, created_at ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (r *Repository) ListEmployees(ctx context.Context, departmentID int64) ([]domain.Employee, error) {
	var items []domain.Employee
	err := r.db.WithContext(ctx).
		Where("department_id = ?", departmentID).
		Order("created_at ASC, full_name ASC, id ASC").
		Find(&items).Error
	return items, err
}

func (r *Repository) UpdateDepartment(ctx context.Context, dept *domain.Department) error {
	return r.db.WithContext(ctx).Save(dept).Error
}

func (r *Repository) DeleteDepartment(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Delete(&domain.Department{}, id).Error
}

func (r *Repository) MoveEmployees(ctx context.Context, fromDeptID, toDeptID int64) error {
	return r.db.WithContext(ctx).Model(&domain.Employee{}).
		Where("department_id = ?", fromDeptID).
		Update("department_id", toDeptID).Error
}

func (r *Repository) ReparentChildren(ctx context.Context, fromDeptID int64, newParentID *int64) error {
	return r.db.WithContext(ctx).Model(&domain.Department{}).
		Where("parent_id = ?", fromDeptID).
		Update("parent_id", newParentID).Error
}

func (r *Repository) HasDescendant(ctx context.Context, ancestorID, candidateID int64) (bool, error) {
	var found bool
	query := `WITH RECURSIVE subtree AS (
		SELECT id FROM departments WHERE id = ?
		UNION ALL
		SELECT d.id FROM departments d JOIN subtree s ON d.parent_id = s.id
	)
	SELECT EXISTS(SELECT 1 FROM subtree WHERE id = ?)`
	err := r.db.WithContext(ctx).Raw(query, ancestorID, candidateID).Scan(&found).Error
	return found, err
}

func trimName(v string) string {
	return strings.TrimSpace(v)
}
