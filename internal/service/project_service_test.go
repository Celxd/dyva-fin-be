package service

import (
	"context"
	"errors"
	"testing"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type mockProjectRepo struct {
	listFn              func(ctx context.Context, filter domain.ProjectFilter) ([]domain.Project, int, error)
	getByIDFn           func(ctx context.Context, id uuid.UUID) (domain.Project, error)
	createFn            func(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error)
	updateFn            func(ctx context.Context, id uuid.UUID, input domain.CreateProjectInput) (domain.Project, error)
	deleteFn            func(ctx context.Context, id uuid.UUID) error
	countDependenciesFn func(ctx context.Context, id uuid.UUID) (domain.ProjectDependencies, error)
}

func (m *mockProjectRepo) List(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, int, error) {
	return m.listFn(ctx, f)
}
func (m *mockProjectRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	return m.getByIDFn(ctx, id)
}
func (m *mockProjectRepo) Create(ctx context.Context, in domain.CreateProjectInput) (domain.Project, error) {
	return m.createFn(ctx, in)
}
func (m *mockProjectRepo) Update(ctx context.Context, id uuid.UUID, in domain.CreateProjectInput) (domain.Project, error) {
	return m.updateFn(ctx, id, in)
}
func (m *mockProjectRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}
func (m *mockProjectRepo) CountDependencies(ctx context.Context, id uuid.UUID) (domain.ProjectDependencies, error) {
	return m.countDependenciesFn(ctx, id)
}

func TestProjectService_CreateValidationAndDefaults(t *testing.T) {
	clientID := uuid.New()
	missingClientID := uuid.New()

	masterRepo := &mockMasterDataRepo{
		getClientByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Client, error) {
			if id == clientID {
				return domain.Client{ClientID: clientID, Name: "PT Klien"}, nil
			}
			return domain.Client{}, domain.ErrNotFound
		},
	}

	var createdInput domain.CreateProjectInput
	projRepo := &mockProjectRepo{
		createFn: func(ctx context.Context, input domain.CreateProjectInput) (domain.Project, error) {
			createdInput = input
			return domain.Project{
				ProjectID:      uuid.New(),
				ClientID:       input.ClientID,
				Name:           input.Name,
				Status:         input.Status,
				ContractAmount: input.ContractAmount,
			}, nil
		},
	}

	svc := NewProjectService(projRepo, masterRepo)

	// Missing client -> ErrUnprocessable
	if _, err := svc.CreateProject(context.Background(), domain.CreateProjectInput{
		ClientID:       missingClientID,
		Name:           "Event",
		ContractAmount: 1000,
	}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for missing client, got %v", err)
	}

	// end_date < start_date -> ErrUnprocessable
	sDate := "2026-12-10"
	eDate := "2026-12-01"
	if _, err := svc.CreateProject(context.Background(), domain.CreateProjectInput{
		ClientID:       clientID,
		Name:           "Event",
		ContractAmount: 1000,
		StartDate:      &sDate,
		EndDate:        &eDate,
	}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for end_date < start_date, got %v", err)
	}

	// Invalid status -> ErrUnprocessable
	badStatus := "unknown"
	if _, err := svc.CreateProject(context.Background(), domain.CreateProjectInput{
		ClientID:       clientID,
		Name:           "Event",
		Status:         &badStatus,
		ContractAmount: 1000,
	}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for invalid status, got %v", err)
	}

	// Valid create defaults status to draft and trims name
	proj, err := svc.CreateProject(context.Background(), domain.CreateProjectInput{
		ClientID:       clientID,
		Name:           "  Annual Event  ",
		ContractAmount: 5000000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createdInput.Name != "Annual Event" || proj.Status == nil || *proj.Status != domain.ProjectStatusDraft {
		t.Fatalf("unexpected created project: %+v", proj)
	}
}

func TestProjectService_UpdateAndDeleteBlocking(t *testing.T) {
	projID := uuid.New()
	clientID := uuid.New()
	newClientID := uuid.New()

	masterRepo := &mockMasterDataRepo{
		getClientByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Client, error) {
			if id == clientID {
				return domain.Client{ClientID: clientID, Name: "PT A"}, nil
			}
			return domain.Client{}, domain.ErrNotFound
		},
	}

	projRepo := &mockProjectRepo{
		getByIDFn: func(ctx context.Context, id uuid.UUID) (domain.Project, error) {
			return domain.Project{
				ProjectID:      projID,
				ClientID:       clientID,
				Name:           "Old Name",
				ContractAmount: 1000,
			}, nil
		},
		countDependenciesFn: func(ctx context.Context, id uuid.UUID) (domain.ProjectDependencies, error) {
			return domain.ProjectDependencies{Transactions: 2, Termins: 1, Budgets: 0}, nil
		},
	}

	svc := NewProjectService(projRepo, masterRepo)

	// Changing client_id to nonexistent client -> ErrUnprocessable
	if _, err := svc.UpdateProject(context.Background(), projID, domain.UpdateProjectInput{
		ClientID: &newClientID,
	}); !errors.Is(err, domain.ErrUnprocessable) {
		t.Fatalf("expected ErrUnprocessable for missing new client, got %v", err)
	}

	// Delete blocked -> ErrConflict
	err := svc.DeleteProject(context.Background(), projID)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on delete with dependencies, got %v", err)
	}
}
