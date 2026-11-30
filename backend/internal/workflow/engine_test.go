package workflow

import (
	"errors"
	"testing"

	"github.com/kestrel-platform/kestrel/backend/internal/domain"
)

func TestValidateDAG(t *testing.T) {
	valid := []domain.WorkflowStep{
		{StepKey: "extract", Name: "Extract", JobType: "etl.transform"},
		{StepKey: "transform", Name: "Transform", JobType: "etl.transform", DependsOn: []string{"extract"}},
		{StepKey: "load", Name: "Load", JobType: "http.webhook", DependsOn: []string{"transform"}},
	}
	if err := ValidateDAG(valid); err != nil {
		t.Fatalf("expected valid DAG, got error: %v", err)
	}

	cyclic := []domain.WorkflowStep{
		{StepKey: "a", DependsOn: []string{"b"}},
		{StepKey: "b", DependsOn: []string{"a"}},
	}
	if err := ValidateDAG(cyclic); !errors.Is(err, domain.ErrCyclicWorkflow) {
		t.Fatalf("expected ErrCyclicWorkflow, got: %v", err)
	}

	missingDep := []domain.WorkflowStep{
		{StepKey: "a", DependsOn: []string{"nonexistent"}},
	}
	if err := ValidateDAG(missingDep); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing dependency, got: %v", err)
	}

	dupKey := []domain.WorkflowStep{
		{StepKey: "a"},
		{StepKey: "a"},
	}
	if err := ValidateDAG(dupKey); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for duplicate step_key, got: %v", err)
	}
}

func TestReadyStepsAndEvaluateStatus(t *testing.T) {
	steps := []domain.WorkflowStep{
		{StepKey: "a", Status: domain.StepStatusCompleted},
		{StepKey: "b", Status: domain.StepStatusPending, DependsOn: []string{"a"}},
		{StepKey: "c", Status: domain.StepStatusPending, DependsOn: []string{"b"}},
	}

	ready := ReadySteps(steps)
	if len(ready) != 1 || ready[0].StepKey != "b" {
		t.Fatalf("expected only step 'b' ready, got: %+v", ready)
	}
	if st := EvaluateWorkflowStatus(steps); st != domain.WorkflowStatusRunning {
		t.Fatalf("expected running workflow status, got %s", st)
	}

	steps[1].Status = domain.StepStatusCompleted
	steps[2].Status = domain.StepStatusCompleted
	if st := EvaluateWorkflowStatus(steps); st != domain.WorkflowStatusCompleted {
		t.Fatalf("expected completed workflow status, got %s", st)
	}
}
