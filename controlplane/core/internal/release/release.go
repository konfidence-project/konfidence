// Package release owns every build and every release of an application.
// The rules are in SPEC.md.
package release

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
)

// Trigger names what started a build.
type Trigger int

const (
	// TriggerScan is a build that a scan started.
	TriggerScan Trigger = iota + 1
	// TriggerPerson is a build that a person started.
	TriggerPerson
)

// Enqueuer stores jobs in the transaction of the caller. The broker satisfies it.
type Enqueuer interface {
	Enqueue(ctx context.Context, tx db.Tx, drafts ...jobs.Draft) ([]uuid.UUID, error)
}

// Releases is the port that other packages of the core call.
type Releases struct {
	jobs Enqueuer
}

// NewReleases returns the port. The enqueuer stores BuildRelease.
func NewReleases(jobs Enqueuer) *Releases {
	return &Releases{jobs: jobs}
}

// Commit is one commit that gave a release.
type Commit struct {
	Repository uuid.UUID
	Ref        string
	SHA        string
}

// StartBuild is the input of Releases.StartBuild.
type StartBuild struct {
	Organisation, Project, Application uuid.UUID
	Commits                            []Commit  // one per source; equal entries collapse
	Trigger                            Trigger   // TriggerScan or TriggerPerson
	StartedBy                          uuid.UUID // the account for TriggerPerson, uuid.Nil for TriggerScan
}

// Build is a release row in the state building.
type Build struct {
	ID     uuid.UUID
	Number int64
}

// StartBuild takes the next number of the application and writes the row in building,
// its commit rows, and the job BuildRelease, all in tx.
func (r *Releases) StartBuild(ctx context.Context, tx db.Tx, in StartBuild) (Build, error) {
	var trigger ReleaseTrigger
	var priority jobs.Priority
	var startedBy uuid.NullUUID
	switch in.Trigger {
	case TriggerScan:
		if in.StartedBy != uuid.Nil {
			return Build{}, errors.New("release: a scan build has no starter")
		}
		trigger, priority = ReleaseTriggerScan, jobs.PriorityNormal
	case TriggerPerson:
		if in.StartedBy == uuid.Nil {
			return Build{}, errors.New("release: a build of a person needs the account of the person")
		}
		trigger, priority = ReleaseTriggerPerson, jobs.PriorityInteractive
		startedBy = uuid.NullUUID{UUID: in.StartedBy, Valid: true}
	default:
		return Build{}, fmt.Errorf("release: unknown trigger %d", in.Trigger)
	}
	if len(in.Commits) == 0 {
		return Build{}, errors.New("release: a build needs at least one commit")
	}

	q := New(tx)
	number, err := q.NextReleaseNumber(ctx, in.Application)
	if err != nil {
		return Build{}, fmt.Errorf("release: take the next number: %w", err)
	}

	// The row stores the ID of its job and the job names the row, so the ID of the row exists first.
	// Both writes share tx, so neither outlives the other.
	id, err := uuid.NewV7()
	if err != nil {
		return Build{}, fmt.Errorf("release: create the row ID: %w", err)
	}
	draft := catalog.BuildRelease.Job(&jobsv1alpha1.BuildRelease{ReleaseId: id.String()}).
		Priority(priority).
		Scope(jobs.Scope{
			Organisation: in.Organisation.String(),
			Project:      in.Project.String(),
			Application:  in.Application.String(),
		})
	ids, err := r.jobs.Enqueue(ctx, tx, draft)
	if err != nil {
		return Build{}, fmt.Errorf("release: enqueue the build: %w", err)
	}
	if len(ids) != 1 {
		return Build{}, fmt.Errorf("release: enqueue returned %d jobs, want 1", len(ids))
	}

	row, err := q.InsertRelease(ctx, InsertReleaseParams{
		ID:             id,
		OrganisationID: in.Organisation,
		ProjectID:      in.Project,
		ApplicationID:  in.Application,
		Number:         number,
		Trigger:        trigger,
		StartedBy:      startedBy,
		BuildJobID:     ids[0],
	})
	if err != nil {
		return Build{}, fmt.Errorf("release: insert the row: %w", err)
	}

	params := InsertCommitsParams{ReleaseID: row.ID}
	for _, c := range in.Commits {
		params.RepositoryIds = append(params.RepositoryIds, c.Repository)
		params.Refs = append(params.Refs, c.Ref)
		params.CommitShas = append(params.CommitShas, c.SHA)
	}
	if err := q.InsertCommits(ctx, params); err != nil {
		return Build{}, fmt.Errorf("release: insert the commits: %w", err)
	}
	return Build{ID: row.ID, Number: row.Number}, nil
}
