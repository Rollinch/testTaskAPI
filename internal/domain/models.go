package domain

import "time"

type Department struct {
	ID        int64        `json:"id" gorm:"primaryKey"`
	Name      string       `json:"name" gorm:"size:200;not null"`
	ParentID  *int64       `json:"parent_id,omitempty" gorm:"index"`
	CreatedAt time.Time    `json:"created_at"`
	Children  []Department `json:"children,omitempty" gorm:"foreignKey:ParentID"`
	Employees []Employee   `json:"employees,omitempty" gorm:"foreignKey:DepartmentID"`
}

type Employee struct {
	ID           int64      `json:"id" gorm:"primaryKey"`
	DepartmentID int64      `json:"department_id" gorm:"not null;index"`
	FullName     string     `json:"full_name" gorm:"size:200;not null"`
	Position     string     `json:"position" gorm:"size:200;not null"`
	HiredAt      *time.Time `json:"hired_at,omitempty" gorm:"type:date"`
	CreatedAt    time.Time  `json:"created_at"`
}
