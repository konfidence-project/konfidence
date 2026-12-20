package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v4"
	"google.golang.org/protobuf/types/known/timestamppb"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/landscape"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
)

func levelFromProto(l applicationv1alpha1.ValueLevel) (ApplicationValueLevel, bool) {
	switch l {
	case applicationv1alpha1.ValueLevel_VALUE_LEVEL_PROJECT:
		return ApplicationValueLevelPROJECT, true
	case applicationv1alpha1.ValueLevel_VALUE_LEVEL_APPLICATION:
		return ApplicationValueLevelAPPLICATION, true
	case applicationv1alpha1.ValueLevel_VALUE_LEVEL_RING:
		return ApplicationValueLevelRING, true
	case applicationv1alpha1.ValueLevel_VALUE_LEVEL_LANDSCAPE_GROUP:
		return ApplicationValueLevelLANDSCAPEGROUP, true
	case applicationv1alpha1.ValueLevel_VALUE_LEVEL_LANDSCAPE:
		return ApplicationValueLevelLANDSCAPE, true
	}
	return "", false
}

func levelToProto(l ApplicationValueLevel) applicationv1alpha1.ValueLevel {
	switch l {
	case ApplicationValueLevelPROJECT:
		return applicationv1alpha1.ValueLevel_VALUE_LEVEL_PROJECT
	case ApplicationValueLevelAPPLICATION:
		return applicationv1alpha1.ValueLevel_VALUE_LEVEL_APPLICATION
	case ApplicationValueLevelRING:
		return applicationv1alpha1.ValueLevel_VALUE_LEVEL_RING
	case ApplicationValueLevelLANDSCAPEGROUP:
		return applicationv1alpha1.ValueLevel_VALUE_LEVEL_LANDSCAPE_GROUP
	case ApplicationValueLevelLANDSCAPE:
		return applicationv1alpha1.ValueLevel_VALUE_LEVEL_LANDSCAPE
	}
	return applicationv1alpha1.ValueLevel_VALUE_LEVEL_UNSPECIFIED
}

// checkMapping applies application §8: the document is a YAML mapping.
func checkMapping(doc string) bool {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(doc), &node); err != nil {
		return false
	}
	return node.Kind == yaml.DocumentNode && len(node.Content) == 1 && node.Content[0].Kind == yaml.MappingNode
}

// ringNames maps the ring IDs of an application to their names, which clients use as scope of the level RING.
func ringNames(ctx context.Context, r db.Reader, applicationID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := New(r).ListRings(ctx, applicationID)
	if err != nil {
		return nil, fmt.Errorf("application: list rings: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}

func valuesToProto(level ApplicationValueLevel, applicationID, scopeID uuid.NullUUID, number int64, yamlText string, createdBy uuid.UUID, created *timestamppb.Timestamp, rings map[uuid.UUID]string) *applicationv1alpha1.Values {
	out := &applicationv1alpha1.Values{
		Level:      levelToProto(level),
		Number:     number,
		Yaml:       yamlText,
		CreateTime: created,
		CreatedBy:  publicid.Format(publicid.Account, createdBy),
	}
	if applicationID.Valid {
		out.ApplicationId = publicid.Format(publicid.Application, applicationID.UUID)
	}
	if scopeID.Valid {
		switch level {
		case ApplicationValueLevelRING:
			// A ring replaced with the graph leaves its values behind: show its ID then.
			if name, ok := rings[scopeID.UUID]; ok {
				out.ScopeId = name
			} else {
				out.ScopeId = scopeID.UUID.String()
			}
		case ApplicationValueLevelLANDSCAPEGROUP:
			out.ScopeId = publicid.Format(publicid.LandscapeGroup, scopeID.UUID)
		case ApplicationValueLevelLANDSCAPE:
			out.ScopeId = publicid.Format(publicid.Landscape, scopeID.UUID)
		}
	}
	return out
}

// ListValues lists the newest version of each level and scope, or every version with include_history.
func (s *Service) ListValues(ctx context.Context, req *applicationv1alpha1.ListValuesRequest) (*applicationv1alpha1.ListValuesResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	var appID uuid.NullUUID
	if raw := req.GetApplicationId(); raw != "" {
		id, err := publicid.Parse(publicid.Application, raw)
		if err != nil {
			return nil, errNotFound()
		}
		appID = uuid.NullUUID{UUID: id, Valid: true}
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	history := "current"
	if req.GetIncludeHistory() {
		history = "history"
	}
	bind := bindOf("values", prj.String(), req.GetApplicationId(), history)
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}

	resp := &applicationv1alpha1.ListValuesResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		if appID.Valid {
			if _, err := Find(ctx, r, prj, appID.UUID); err != nil {
				return err
			}
		}
		q := New(r)
		rows, err := q.ListValues(ctx, ListValuesParams{
			ProjectID: prj, ApplicationID: appID, IncludeHistory: req.GetIncludeHistory(), AfterID: after.ID,
			N: int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("application: list values: %w", err)
		}
		total, err := q.CountValues(ctx, CountValuesParams{ProjectID: prj, ApplicationID: appID, IncludeHistory: req.GetIncludeHistory()})
		if err != nil {
			return fmt.Errorf("application: count values: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // far fewer than 2^31 versions
		if len(rows) > size {
			rows = rows[:size]
			if resp.NextPageToken, err = encodeToken("", rows[size-1].ID, bind); err != nil {
				return err
			}
		}
		rings := map[uuid.UUID]map[uuid.UUID]string{}
		for _, row := range rows {
			var names map[uuid.UUID]string
			if row.Level == ApplicationValueLevelRING && row.ApplicationID.Valid {
				var ok bool
				if names, ok = rings[row.ApplicationID.UUID]; !ok {
					if names, err = ringNames(ctx, r, row.ApplicationID.UUID); err != nil {
						return err
					}
					rings[row.ApplicationID.UUID] = names
				}
			}
			resp.Values = append(resp.Values, valuesToProto(row.Level, row.ApplicationID, row.ScopeID, row.Number, row.Yaml, row.CreatedBy, timestamppb.New(row.CreatedAt.Time), names))
		}
		return nil
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	return resp, nil
}

// SaveValues inserts the next version of its level and scope once per request ID (D-840).
// The rule of the method is Member, so the handler checks values.edit on the
// application, or on the project for the level PROJECT (D-916).
func (s *Service) SaveValues(ctx context.Context, req *applicationv1alpha1.SaveValuesRequest) (*applicationv1alpha1.SaveValuesResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	requestID, err := requestIDOf(req.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := req.GetValues()
	level, ok := levelFromProto(in.GetLevel())
	if !ok {
		return nil, errInvalid("values.level", "level is required")
	}
	var appID uuid.UUID
	if raw := in.GetApplicationId(); raw != "" {
		if appID, err = publicid.Parse(publicid.Application, raw); err != nil {
			return nil, errInvalid("values.application_id", "application_id is invalid")
		}
	}
	if (level == ApplicationValueLevelPROJECT) != (appID == uuid.Nil) {
		return nil, errInvalid("values.application_id", "application_id is empty on the level project and set on every other level")
	}
	scopeText := in.GetScopeId()
	if (level == ApplicationValueLevelPROJECT || level == ApplicationValueLevelAPPLICATION) != (scopeText == "") {
		return nil, errInvalid("values.scope_id", "scope_id is empty on the levels project and application and set on every other level")
	}

	if err := access.Allowed(ctx, "values.edit", access.Scope{OrganisationID: org, ProjectID: prj, ApplicationID: appID}); err != nil {
		return nil, err
	}

	if !checkMapping(in.GetYaml()) {
		return nil, errInvalid("values.yaml", "yaml must be a YAML mapping")
	}
	var groupID, landscapeID uuid.UUID
	switch level {
	case ApplicationValueLevelLANDSCAPEGROUP:
		if groupID, err = publicid.Parse(publicid.LandscapeGroup, scopeText); err != nil {
			return nil, errInvalid("values.scope_id", "scope_id must be a landscape group ID")
		}
	case ApplicationValueLevelLANDSCAPE:
		if landscapeID, err = publicid.Parse(publicid.Landscape, scopeText); err != nil {
			return nil, errInvalid("values.scope_id", "scope_id must be a landscape ID")
		}
	}

	caller := access.CallerFrom(ctx)
	resp := &applicationv1alpha1.SaveValuesResponse{}
	var saved bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		key := request.Key{CallerID: caller.AccountID, Method: applicationv1alpha1connect.ApplicationServiceSaveValuesProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			if err := requireProject(ctx, tx, org, prj); err != nil {
				return err
			}
			params := SaveValuesParams{ProjectID: prj, Level: level, Yaml: in.GetYaml(), CreatedBy: caller.AccountID}
			var rings map[uuid.UUID]string
			if appID != uuid.Nil {
				if _, err := Find(ctx, tx, prj, appID); err != nil {
					return err
				}
				params.ApplicationID = uuid.NullUUID{UUID: appID, Valid: true}
			}
			switch level {
			case ApplicationValueLevelRING:
				var err error
				if rings, err = ringNames(ctx, tx, appID); err != nil {
					return err
				}
				for id, name := range rings {
					if name == scopeText {
						params.ScopeID = uuid.NullUUID{UUID: id, Valid: true}
					}
				}
				if !params.ScopeID.Valid {
					return errInvalid("values.scope_id", "the ring is not in the application")
				}
			case ApplicationValueLevelLANDSCAPEGROUP:
				if err := landscape.CheckTargets(ctx, tx, org, []uuid.UUID{groupID}, nil); err != nil {
					return err
				}
				params.ScopeID = uuid.NullUUID{UUID: groupID, Valid: true}
			case ApplicationValueLevelLANDSCAPE:
				if err := landscape.CheckTargets(ctx, tx, org, nil, []uuid.UUID{landscapeID}); err != nil {
					return err
				}
				params.ScopeID = uuid.NullUUID{UUID: landscapeID, Valid: true}
			}

			q := New(tx)
			// Two saves of one level and scope must not take the same number.
			if err := q.LockValues(ctx, LockValuesParams{ProjectID: prj, ApplicationID: params.ApplicationID, Level: level, ScopeID: params.ScopeID}); err != nil {
				return fmt.Errorf("application: lock values: %w", err)
			}
			row, err := q.SaveValues(ctx, params)
			if err != nil {
				return fmt.Errorf("application: save values: %w", err)
			}
			resp.Values = valuesToProto(row.Level, row.ApplicationID, row.ScopeID, row.Number, row.Yaml, row.CreatedBy, timestamppb.New(row.CreatedAt.Time), rings)
			saved = true
			return nil
		})
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	if saved {
		s.logChange(ctx, "values saved", prj, appID)
	}
	return resp, nil
}
