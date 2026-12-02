package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ProjectStatus defines allowed project statuses.
const (
	ProjectStatusDraft     = "draft"
	ProjectStatusActive    = "active"
	ProjectStatusCompleted = "completed"
	ProjectStatusCancelled = "cancelled"
)

// IsValidProjectStatus checks if a status string is one of the allowed constants.
func IsValidProjectStatus(s string) bool {
	switch s {
	case ProjectStatusDraft, ProjectStatusActive, ProjectStatusCompleted, ProjectStatusCancelled:
		return true
	default:
		return false
	}
}

// Project represents a project record.
type Project struct {
	ProjectID      uuid.UUID  `json:"project_id"`
	ClientID       *uuid.UUID `json:"client_id"`
	ClientName     string     `json:"client_name,omitempty"`
	Code           *string    `json:"code"`
	Name           string     `json:"name"`
	Description    *string    `json:"description"`
	Status         *string    `json:"status"`
	ContractAmount *int64     `json:"contract_amount"`
	ApprovedAt     *string    `json:"approved_at"`
	StartDate      *string    `json:"start_date"`
	EndDate        *string    `json:"end_date"`
	CreatedAt      *time.Time `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
}

// ProjectFilter holds query filters for listing projects.
type ProjectFilter struct {
	ClientID *uuid.UUID
	Status   *string
	Query    string
	Limit    int
	Offset   int
}

// CreateProjectInput holds input for creating a project.
type CreateProjectInput struct {
	ClientID       *uuid.UUID
	Code           *string
	Name           string
	Description    *string
	Status         *string
	ContractAmount *int64
	ApprovedAt     *string
	StartDate      *string
	EndDate        *string
}

// UpdateProjectInput holds partial update fields for a project.
type UpdateProjectInput struct {
	ClientID       *uuid.UUID
	Code           *string
	Name           *string
	Description    *string
	Status         *string
	ContractAmount *int64
	ApprovedAt     *string
	StartDate      *string
	EndDate        *string
}

// ProjectDependencies holds counts of dependent rows that block deletion.
type ProjectDependencies struct {
	Transactions int64
	Termins      int64
	Budgets      int64
}

// ProjectRepository defines persistence operations for projects.
type ProjectRepository interface {
	List(ctx context.Context, filter ProjectFilter) ([]Project, int, error)
	GetByID(ctx context.Context, id uuid.UUID) (Project, error)
	Create(ctx context.Context, input CreateProjectInput) (Project, error)
	Update(ctx context.Context, id uuid.UUID, input CreateProjectInput) (Project, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// ProjectService defines business operations for projects.
type ProjectService interface {
	ListProjects(ctx context.Context, filter ProjectFilter) ([]Project, int, error)
	GetProject(ctx context.Context, id uuid.UUID) (Project, error)
	CreateProject(ctx context.Context, input CreateProjectInput) (Project, error)
	UpdateProject(ctx context.Context, id uuid.UUID, input UpdateProjectInput) (Project, error)
	DeleteProject(ctx context.Context, id uuid.UUID) error
}
