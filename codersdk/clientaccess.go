package codersdk

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"golang.org/x/xerrors"
	"net/http"
)

type ClientAccount struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	DisplayName string          `json:"display_name"`
	OwnerID     uuid.UUID       `json:"owner_id"`
	Projects    []ClientProject `json:"projects"`
}

type ClientProject struct {
	ID          uuid.UUID     `json:"id"`
	ClientID    uuid.UUID     `json:"client_id"`
	Name        string        `json:"name"`
	DisplayName string        `json:"display_name"`
	LeaderID    uuid.UUID     `json:"leader_id"`
	Teams       []ProjectTeam `json:"teams"`
}

type ProjectTeam struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	GroupID     uuid.UUID `json:"group_id"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	LeaderID    uuid.UUID `json:"leader_id"`
}

type CreateClientAccountRequest struct {
	Name        string `json:"name" validate:"required"`
	DisplayName string `json:"display_name" validate:"required"`
}

type UpdateClientAccountRequest struct {
	Name        *string `json:"name"`
	DisplayName *string `json:"display_name"`
}

type CreateClientProjectRequest struct {
	Name        string    `json:"name" validate:"required"`
	DisplayName string    `json:"display_name" validate:"required"`
	LeaderID    uuid.UUID `json:"leader_id" validate:"required"`
}

type UpdateClientProjectRequest struct {
	Name        *string    `json:"name"`
	DisplayName *string    `json:"display_name"`
	LeaderID    *uuid.UUID `json:"leader_id"`
}

type CreateProjectTeamRequest struct {
	Name        string    `json:"name" validate:"required"`
	DisplayName string    `json:"display_name" validate:"required"`
	LeaderID    uuid.UUID `json:"leader_id" validate:"required"`
}

type UpdateProjectTeamRequest struct {
	Name        *string    `json:"name"`
	DisplayName *string    `json:"display_name"`
	LeaderID    *uuid.UUID `json:"leader_id"`
}

type AddTeamMemberRequest struct {
	UserID uuid.UUID `json:"user_id" validate:"required"`
}

type WorkspaceTeamAssignmentRequest struct {
	TeamID uuid.UUID `json:"team_id" validate:"required"`
}

type WorkspaceTeamBinding struct {
	Client  ClientAccount `json:"client"`
	Project ClientProject `json:"project"`
	Team    ProjectTeam   `json:"team"`
}

func (c *Client) CreateClientAccount(ctx context.Context, req CreateClientAccountRequest) (ClientAccount, error) {
	res, err := c.Request(ctx, http.MethodPost, "/api/v2/clients", req)
	if err != nil {
		return ClientAccount{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		return ClientAccount{}, ReadBodyAsError(res)
	}
	var out ClientAccount
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) ClientAccounts(ctx context.Context) ([]ClientAccount, error) {
	res, err := c.Request(ctx, http.MethodGet, "/api/v2/clients", nil)
	if err != nil {
		return nil, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ReadBodyAsError(res)
	}
	var accounts []ClientAccount
	return accounts, json.NewDecoder(res.Body).Decode(&accounts)
}

func (c *Client) UpdateClientAccount(ctx context.Context, id uuid.UUID, req UpdateClientAccountRequest) (ClientAccount, error) {
	res, err := c.Request(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/clients/%s", id.String()), req)
	if err != nil {
		return ClientAccount{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ClientAccount{}, ReadBodyAsError(res)
	}
	var out ClientAccount
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) CreateClientProject(ctx context.Context, clientID uuid.UUID, req CreateClientProjectRequest) (ClientProject, error) {
	res, err := c.Request(ctx, http.MethodPost, fmt.Sprintf("/api/v2/clients/%s/projects", clientID.String()), req)
	if err != nil {
		return ClientProject{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		return ClientProject{}, ReadBodyAsError(res)
	}
	var out ClientProject
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) ClientProjects(ctx context.Context, clientID uuid.UUID) ([]ClientProject, error) {
	res, err := c.Request(ctx, http.MethodGet, fmt.Sprintf("/api/v2/clients/%s/projects", clientID.String()), nil)
	if err != nil {
		return nil, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ReadBodyAsError(res)
	}
	var projects []ClientProject
	return projects, json.NewDecoder(res.Body).Decode(&projects)
}

func (c *Client) UpdateClientProject(ctx context.Context, projectID uuid.UUID, req UpdateClientProjectRequest) (ClientProject, error) {
	res, err := c.Request(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/projects/%s", projectID.String()), req)
	if err != nil {
		return ClientProject{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ClientProject{}, ReadBodyAsError(res)
	}
	var out ClientProject
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) CreateProjectTeam(ctx context.Context, projectID uuid.UUID, req CreateProjectTeamRequest) (ProjectTeam, error) {
	res, err := c.Request(ctx, http.MethodPost, fmt.Sprintf("/api/v2/projects/%s/teams", projectID.String()), req)
	if err != nil {
		return ProjectTeam{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		return ProjectTeam{}, ReadBodyAsError(res)
	}
	var out ProjectTeam
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) ProjectTeams(ctx context.Context, projectID uuid.UUID) ([]ProjectTeam, error) {
	res, err := c.Request(ctx, http.MethodGet, fmt.Sprintf("/api/v2/projects/%s/teams", projectID.String()), nil)
	if err != nil {
		return nil, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ReadBodyAsError(res)
	}
	var teams []ProjectTeam
	return teams, json.NewDecoder(res.Body).Decode(&teams)
}

func (c *Client) UpdateProjectTeam(ctx context.Context, teamID uuid.UUID, req UpdateProjectTeamRequest) (ProjectTeam, error) {
	res, err := c.Request(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/teams/%s", teamID.String()), req)
	if err != nil {
		return ProjectTeam{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ProjectTeam{}, ReadBodyAsError(res)
	}
	var out ProjectTeam
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) AddTeamMember(ctx context.Context, teamID uuid.UUID, req AddTeamMemberRequest) error {
	res, err := c.Request(ctx, http.MethodPost, fmt.Sprintf("/api/v2/teams/%s/members", teamID.String()), req)
	if err != nil {
		return xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return ReadBodyAsError(res)
	}
	return nil
}

func (c *Client) RemoveTeamMember(ctx context.Context, teamID, userID uuid.UUID) error {
	res, err := c.Request(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/teams/%s/members/%s", teamID.String(), userID.String()), nil)
	if err != nil {
		return xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return ReadBodyAsError(res)
	}
	return nil
}

func (c *Client) AssignWorkspaceTeam(ctx context.Context, workspaceID uuid.UUID, req WorkspaceTeamAssignmentRequest) (WorkspaceTeamBinding, error) {
	res, err := c.Request(ctx, http.MethodPost, fmt.Sprintf("/api/v2/workspaces/%s/team", workspaceID.String()), req)
	if err != nil {
		return WorkspaceTeamBinding{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return WorkspaceTeamBinding{}, ReadBodyAsError(res)
	}
	var out WorkspaceTeamBinding
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) WorkspaceTeamBinding(ctx context.Context, workspaceID uuid.UUID) (WorkspaceTeamBinding, error) {
	res, err := c.Request(ctx, http.MethodGet, fmt.Sprintf("/api/v2/workspaces/%s/team", workspaceID.String()), nil)
	if err != nil {
		return WorkspaceTeamBinding{}, xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return WorkspaceTeamBinding{}, ReadBodyAsError(res)
	}
	if res.StatusCode != http.StatusOK {
		return WorkspaceTeamBinding{}, ReadBodyAsError(res)
	}
	var out WorkspaceTeamBinding
	return out, json.NewDecoder(res.Body).Decode(&out)
}

func (c *Client) RemoveWorkspaceTeam(ctx context.Context, workspaceID uuid.UUID) error {
	res, err := c.Request(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/workspaces/%s/team", workspaceID.String()), nil)
	if err != nil {
		return xerrors.Errorf("make request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return ReadBodyAsError(res)
	}
	return nil
}
