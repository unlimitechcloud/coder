package coderd

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"golang.org/x/xerrors"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/codersdk"
)

const clientAccessConfigKey = "client_access_state"

type clientAccessState struct {
	Clients              []codersdk.ClientAccount `json:"clients"`
	WorkspaceAssignments map[string]string        `json:"workspace_assignments"`
}

func defaultClientAccessState() clientAccessState {
	return clientAccessState{
		Clients:              []codersdk.ClientAccount{},
		WorkspaceAssignments: map[string]string{},
	}
}

func loadClientAccessState(ctx context.Context, store database.Store) (clientAccessState, error) {
	raw, err := store.GetRuntimeConfig(ctx, clientAccessConfigKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return defaultClientAccessState(), nil
		}
		return clientAccessState{}, xerrors.Errorf("load runtime config: %w", err)
	}
	if raw == "" {
		return defaultClientAccessState(), nil
	}
	var state clientAccessState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return clientAccessState{}, xerrors.Errorf("decode client access state: %w", err)
	}
	if state.WorkspaceAssignments == nil {
		state.WorkspaceAssignments = map[string]string{}
	}
	return state, nil
}

func saveClientAccessState(ctx context.Context, store database.Store, state clientAccessState) error {
	if state.WorkspaceAssignments == nil {
		state.WorkspaceAssignments = map[string]string{}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return xerrors.Errorf("encode client access state: %w", err)
	}
	err = store.UpsertRuntimeConfig(ctx, database.UpsertRuntimeConfigParams{
		Key:   clientAccessConfigKey,
		Value: string(data),
	})
	if err != nil {
		return xerrors.Errorf("store client access state: %w", err)
	}
	return nil
}

func (s *clientAccessState) findClient(id uuid.UUID) (*codersdk.ClientAccount, int) {
	for idx := range s.Clients {
		if s.Clients[idx].ID == id {
			return &s.Clients[idx], idx
		}
	}
	return nil, -1
}

func (s *clientAccessState) findClientIndex(id uuid.UUID) int {
	_, idx := s.findClient(id)
	return idx
}

func (s *clientAccessState) findProject(projectID uuid.UUID) (*codersdk.ClientProject, *codersdk.ClientAccount, int, int) {
	for cIdx := range s.Clients {
		client := &s.Clients[cIdx]
		for pIdx := range client.Projects {
			if client.Projects[pIdx].ID == projectID {
				return &client.Projects[pIdx], client, cIdx, pIdx
			}
		}
	}
	return nil, nil, -1, -1
}

func (s *clientAccessState) findTeam(teamID uuid.UUID) (*codersdk.ProjectTeam, *codersdk.ClientProject, *codersdk.ClientAccount, int, int, int) {
	for cIdx := range s.Clients {
		client := &s.Clients[cIdx]
		for pIdx := range client.Projects {
			project := &client.Projects[pIdx]
			for tIdx := range project.Teams {
				if project.Teams[tIdx].ID == teamID {
					return &project.Teams[tIdx], project, client, cIdx, pIdx, tIdx
				}
			}
		}
	}
	return nil, nil, nil, -1, -1, -1
}

func (s *clientAccessState) assignmentForWorkspace(workspaceID uuid.UUID) (uuid.UUID, bool) {
	teamStr, ok := s.WorkspaceAssignments[workspaceID.String()]
	if !ok {
		return uuid.Nil, false
	}
	teamID, err := uuid.Parse(teamStr)
	if err != nil {
		delete(s.WorkspaceAssignments, workspaceID.String())
		return uuid.Nil, false
	}
	return teamID, true
}

func (s *clientAccessState) setAssignment(workspaceID, teamID uuid.UUID) {
	if s.WorkspaceAssignments == nil {
		s.WorkspaceAssignments = map[string]string{}
	}
	s.WorkspaceAssignments[workspaceID.String()] = teamID.String()
}

func (s *clientAccessState) clearAssignment(workspaceID uuid.UUID) {
	if s.WorkspaceAssignments == nil {
		return
	}
	delete(s.WorkspaceAssignments, workspaceID.String())
}
