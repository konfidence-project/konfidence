package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/repository"
)

// sourcesFromProto converts the sources and ranks them: the chart source 0,
// the values sources 1 and up in the order given. The schema holds every other
// rule of application §6 (D-930), including the single chart source.
func sourcesFromProto(field string, in []*applicationv1alpha1.Source) ([]Source, error) {
	var chart Source
	var values []Source
	for _, s := range in {
		out := Source{Kind: ApplicationSourceKindGIT, Paths: append([]string(nil), s.GetPaths()...)}
		id, err := publicid.Parse(publicid.Repository, s.GetRepositoryId())
		if err != nil {
			return nil, errInvalid(field, "a git source needs a repository_id")
		}
		out.RepositoryID = uuid.NullUUID{UUID: id, Valid: true}
		switch ref := s.GetRef().(type) {
		case *applicationv1alpha1.Source_Branch:
			out.RefKind, out.Ref = ApplicationRefKindBRANCH, ref.Branch
		case *applicationv1alpha1.Source_TagPattern:
			out.RefKind, out.Ref = ApplicationRefKindTAGPATTERN, ref.TagPattern
		}
		if s.GetRole() == applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART {
			out.Role = ApplicationSourceRoleCHART
			chart = out
			continue
		}
		out.Role = ApplicationSourceRoleVALUES
		out.Rank = int32(len(values) + 1) //nolint:gosec // the schema allows 20 values sources
		values = append(values, out)
	}
	return append([]Source{chart}, values...), nil
}

// checkRepositories returns repository.ErrNotFound unless every source names a repository of the project.
func checkRepositories(ctx context.Context, r db.Reader, projectID uuid.UUID, sources []Source) error {
	seen := map[uuid.UUID]bool{}
	for _, s := range sources {
		if !s.RepositoryID.Valid || seen[s.RepositoryID.UUID] {
			continue
		}
		seen[s.RepositoryID.UUID] = true
		if _, err := repository.FindInProject(ctx, r, projectID, s.RepositoryID.UUID); err != nil {
			return err
		}
	}
	return nil
}

func writeSources(ctx context.Context, q *Queries, applicationID uuid.UUID, sources []Source) error {
	for _, s := range sources {
		err := q.InsertSource(ctx, InsertSourceParams{
			ApplicationID: applicationID, Role: s.Role, Rank: s.Rank, Kind: s.Kind,
			RepositoryID: s.RepositoryID, RefKind: s.RefKind, Ref: s.Ref, Paths: s.Paths,
		})
		if err != nil {
			return fmt.Errorf("application: insert source: %w", err)
		}
	}
	return nil
}

func sourceToProto(s Source) *applicationv1alpha1.Source {
	out := &applicationv1alpha1.Source{Paths: s.Paths}
	switch s.Role {
	case ApplicationSourceRoleCHART:
		out.Role = applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART
	case ApplicationSourceRoleVALUES:
		out.Role = applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES
	}
	switch s.Kind {
	case ApplicationSourceKindGIT:
		out.Kind = applicationv1alpha1.SourceKind_SOURCE_KIND_GIT
	case ApplicationSourceKindOCI:
		out.Kind = applicationv1alpha1.SourceKind_SOURCE_KIND_OCI
	case ApplicationSourceKindHTTP:
		out.Kind = applicationv1alpha1.SourceKind_SOURCE_KIND_HTTP
	}
	if s.RepositoryID.Valid {
		out.RepositoryId = publicid.Format(publicid.Repository, s.RepositoryID.UUID)
	}
	if s.RefKind == ApplicationRefKindTAGPATTERN {
		out.Ref = &applicationv1alpha1.Source_TagPattern{TagPattern: s.Ref}
	} else {
		out.Ref = &applicationv1alpha1.Source_Branch{Branch: s.Ref}
	}
	return out
}

// ReplaceSources replaces every source of the application at the version of the etag.
// It starts no build: the next scan compares the path states (D-502).
func (s *Service) ReplaceSources(ctx context.Context, req *applicationv1alpha1.ReplaceSourcesRequest) (*applicationv1alpha1.ReplaceSourcesResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := publicid.Parse(publicid.Application, req.GetApplicationId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("etag", req.GetEtag())
	if err != nil {
		return nil, err
	}
	sources, err := sourcesFromProto("sources", req.GetSources())
	if err != nil {
		return nil, err
	}

	resp := &applicationv1alpha1.ReplaceSourcesResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		if _, err := Find(ctx, tx, prj, id); err != nil {
			return err
		}
		q := New(tx)
		row, err := q.BumpApplication(ctx, BumpApplicationParams{ProjectID: prj, ID: id, Version: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("application: bump: %w", err)
		}
		if err := checkRepositories(ctx, tx, prj, sources); err != nil {
			return err
		}
		if err := q.DeleteSources(ctx, id); err != nil {
			return fmt.Errorf("application: delete sources: %w", err)
		}
		if err := writeSources(ctx, q, id, sources); err != nil {
			return err
		}
		resp.Application, err = load(ctx, tx, applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version))
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	s.logChange(ctx, "application sources replaced", prj, id)
	return resp, nil
}
