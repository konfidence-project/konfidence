package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/repository"
)

const (
	maxSources = 21 // one chart source and up to 20 values sources
	maxPaths   = 20
	maxPathLen = 1024
	maxRefLen  = 255
)

// validPath applies application §6: relative, without "..", not starting with "/".
func validPath(p string) bool {
	return p != "" && len(p) <= maxPathLen && !strings.HasPrefix(p, "/") && !strings.Contains(p, "..")
}

// sourcesFromProto checks the rules of application §6 that need no database
// and returns the sources ranked: the chart source 0, the values sources 1 and up in the order given.
// A detail names the rule, never a path, a ref, or an ID.
func sourcesFromProto(field string, in []*applicationv1alpha1.Source) ([]Source, error) {
	if len(in) == 0 || len(in) > maxSources {
		return nil, errInvalid(field, "an application holds one chart source and up to 20 values sources")
	}
	var chart *Source
	var values []Source
	for _, s := range in {
		var out Source
		switch s.GetRole() {
		case applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART:
			out.Role = ApplicationSourceRoleCHART
		case applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES:
			out.Role = ApplicationSourceRoleVALUES
		default:
			return nil, errInvalid(field, "a source needs the role chart or values")
		}
		// OCI and HTTP stay refused until a spec enables them (D-823).
		if s.GetKind() != applicationv1alpha1.SourceKind_SOURCE_KIND_GIT {
			return nil, errInvalid(field, "the source kind git is the only enabled kind")
		}
		out.Kind = ApplicationSourceKindGIT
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
		if out.Ref == "" || len(out.Ref) > maxRefLen {
			return nil, errInvalid(field, "a source follows one branch or one tag pattern of 1 to 255 characters")
		}
		if len(s.GetPaths()) == 0 || len(s.GetPaths()) > maxPaths {
			return nil, errInvalid(field, "a source holds 1 to 20 paths")
		}
		for _, p := range s.GetPaths() {
			if !validPath(p) {
				return nil, errInvalid(field, "a path must be relative and must not hold ..")
			}
			if out.Role == ApplicationSourceRoleVALUES && !strings.HasSuffix(p, ".yaml") && !strings.HasSuffix(p, ".yml") {
				return nil, errInvalid(field, "a path of a values source must end in .yaml or .yml")
			}
		}
		out.Paths = append([]string(nil), s.GetPaths()...)

		if out.Role == ApplicationSourceRoleCHART {
			if chart != nil {
				return nil, errInvalid(field, "an application holds exactly one chart source")
			}
			if len(out.Paths) != 1 {
				return nil, errInvalid(field, "the chart source holds exactly one path")
			}
			out.Rank = 0
			chart = &out
			continue
		}
		out.Rank = int32(len(values) + 1) //nolint:gosec // at most 20 values sources
		values = append(values, out)
	}
	if chart == nil {
		return nil, errInvalid(field, "an application holds exactly one chart source")
	}
	return append([]Source{*chart}, values...), nil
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
