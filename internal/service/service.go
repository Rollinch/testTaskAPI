package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"api/internal/domain"
	"api/internal/repository/postgres"

	"gorm.io/gorm"
)

type Service struct {
	db   *gorm.DB
	repo *postgres.Repository
}

func New(db *gorm.DB) *Service {
	return &Service{db: db, repo: postgres.New(db)}
}

func (s *Service) CreateDepartment(ctx context.Context, name string, parentID *int64) (domain.Department, error) {
	name = strings.TrimSpace(name)
	if err := validateDepartmentName(name); err != nil {
		return domain.Department{}, err
	}

	var created domain.Department
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithDB(tx)
		if parentID != nil {
			exists, err := repo.DepartmentExists(ctx, *parentID)
			if err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf("parent department: %w", ErrNotFound)
			}
		}
		dup, err := repo.SiblingNameExists(ctx, parentID, name, nil)
		if err != nil {
			return err
		}
		if dup {
			return fmt.Errorf("department name already exists among siblings: %w", ErrConflict)
		}

		created = domain.Department{Name: name, ParentID: parentID}
		return repo.CreateDepartment(ctx, &created)
	})
	return created, err
}

func (s *Service) CreateEmployee(ctx context.Context, departmentID int64, fullName, position string, hiredAt *time.Time) (domain.Employee, error) {
	fullName = strings.TrimSpace(fullName)
	position = strings.TrimSpace(position)
	if err := validateText(fullName, "full_name"); err != nil {
		return domain.Employee{}, err
	}
	if err := validateText(position, "position"); err != nil {
		return domain.Employee{}, err
	}

	var created domain.Employee
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithDB(tx)
		exists, err := repo.DepartmentExists(ctx, departmentID)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("department: %w", ErrNotFound)
		}
		created = domain.Employee{DepartmentID: departmentID, FullName: fullName, Position: position, HiredAt: hiredAt}
		return repo.CreateEmployee(ctx, &created)
	})
	return created, err
}

func (s *Service) GetDepartmentTree(ctx context.Context, id int64, depth int, includeEmployees bool) (domain.Department, error) {
	if depth < 0 {
		return domain.Department{}, ErrBadRequest
	}
	if depth > 5 {
		return domain.Department{}, fmt.Errorf("depth limit exceeded: %w", ErrBadRequest)
	}
	return s.loadTree(ctx, id, depth, includeEmployees)
}

func (s *Service) UpdateDepartment(ctx context.Context, id int64, name *string, parentID *int64) (domain.Department, error) {
	var updated domain.Department
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithDB(tx)
		dept, err := repo.GetDepartmentByID(ctx, id)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return fmt.Errorf("department: %w", ErrNotFound)
			}
			return err
		}

		newName := dept.Name
		if name != nil {
			newName = strings.TrimSpace(*name)
			if err := validateDepartmentName(newName); err != nil {
				return err
			}
		}

		newParent := dept.ParentID
		if parentID != nil {
			if *parentID == 0 {
				newParent = nil
			} else {
				newParent = parentID
				if *parentID == id {
					return fmt.Errorf("department cannot be its own parent: %w", ErrConflict)
				}
				exists, err := repo.DepartmentExists(ctx, *parentID)
				if err != nil {
					return err
				}
				if !exists {
					return fmt.Errorf("parent department: %w", ErrNotFound)
				}
				isDesc, err := repo.HasDescendant(ctx, id, *parentID)
				if err != nil {
					return err
				}
				if isDesc {
					return fmt.Errorf("cannot move department into its subtree: %w", ErrConflict)
				}
			}
		}

		dup, err := repo.SiblingNameExists(ctx, newParent, newName, &id)
		if err != nil {
			return err
		}
		if dup {
			return fmt.Errorf("department name already exists among siblings: %w", ErrConflict)
		}

		dept.Name = newName
		dept.ParentID = newParent
		if err := repo.UpdateDepartment(ctx, &dept); err != nil {
			return err
		}
		updated = dept
		return nil
	})
	return updated, err
}

func (s *Service) DeleteDepartment(ctx context.Context, id int64, mode string, reassignTo *int64) error {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode != "cascade" && mode != "reassign" {
		return ErrBadRequest
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithDB(tx)
		dept, err := repo.GetDepartmentByID(ctx, id)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return fmt.Errorf("department: %w", ErrNotFound)
			}
			return err
		}

		if mode == "cascade" {
			return repo.DeleteDepartment(ctx, id)
		}

		if reassignTo == nil {
			return ErrBadRequest
		}
		if *reassignTo == id {
			return fmt.Errorf("reassign target cannot be the same department: %w", ErrConflict)
		}
		exists, err := repo.DepartmentExists(ctx, *reassignTo)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("reassign target: %w", ErrNotFound)
		}

		if err := repo.MoveEmployees(ctx, id, *reassignTo); err != nil {
			return err
		}
		if err := repo.ReparentChildren(ctx, id, dept.ParentID); err != nil {
			return err
		}
		return repo.DeleteDepartment(ctx, id)
	})
	return err
}

func (s *Service) loadTree(ctx context.Context, id int64, depth int, includeEmployees bool) (domain.Department, error) {
	repo := s.repo
	dept, err := repo.GetDepartmentByID(ctx, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return domain.Department{}, fmt.Errorf("department: %w", ErrNotFound)
		}
		return domain.Department{}, err
	}

	if includeEmployees {
		employees, err := repo.ListEmployees(ctx, id)
		if err != nil {
			return domain.Department{}, err
		}
		dept.Employees = employees
	}

	if depth == 0 {
		return dept, nil
	}

	children, err := repo.ListChildren(ctx, id)
	if err != nil {
		return domain.Department{}, err
	}
	for _, child := range children {
		node, err := s.loadTree(ctx, child.ID, depth-1, includeEmployees)
		if err != nil {
			return domain.Department{}, err
		}
		dept.Children = append(dept.Children, node)
	}
	return dept, nil
}

func validateDepartmentName(name string) error {
	return validateText(name, "name")
}

func validateText(value, field string) error {
	if len(value) == 0 || len(value) > 200 {
		return fmt.Errorf("%s: %w", field, ErrBadRequest)
	}
	return nil
}
