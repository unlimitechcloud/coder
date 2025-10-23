package coderd

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/database/db2sdk"
	"github.com/coder/coder/v2/coderd/database/dbtime"
	"github.com/coder/coder/v2/coderd/httpapi"
	"github.com/coder/coder/v2/coderd/httpmw"
	"github.com/coder/coder/v2/coderd/rbac"
	"github.com/coder/coder/v2/coderd/rbac/policy"
	"github.com/coder/coder/v2/coderd/util/slice"
	"github.com/coder/coder/v2/codersdk"
)

var errAbort = errors.New("client access abort")

func parseUUIDParam(rw http.ResponseWriter, r *http.Request, key string) (uuid.UUID, bool) {
	value := chi.URLParam(r, key)
	id, err := uuid.Parse(value)
	if err != nil {
		httpapi.Write(r.Context(), rw, http.StatusBadRequest, codersdk.Response{
			Message: fmt.Sprintf("Invalid %s identifier.", key),
			Detail:  err.Error(),
		})
		return uuid.UUID{}, false
	}
	return id, true
}

func (api *API) postClientAccount(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !api.Authorize(r, policy.ActionCreate, rbac.ResourceGroup.All()) {
		httpapi.Forbidden(rw)
		return
	}
	apiKey := httpmw.APIKey(r)

	var req codersdk.CreateClientAccountRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}

	var created codersdk.ClientAccount
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		for _, existing := range state.Clients {
			if existing.Name == req.Name {
				httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Client %q already exists.", req.Name)})
				return errAbort
			}
		}
		created = codersdk.ClientAccount{
			ID:          uuid.New(),
			Name:        req.Name,
			DisplayName: req.DisplayName,
			OwnerID:     apiKey.UserID,
			Projects:    []codersdk.ClientProject{},
		}
		state.Clients = append(state.Clients, created)
		return saveClientAccessState(ctx, tx, state)
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusCreated, created)
}

func (api *API) listClientAccounts(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	state, err := loadClientAccessState(ctx, api.Database)
	if err != nil {
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, state.Clients)
}

func (api *API) patchClientAccount(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !api.Authorize(r, policy.ActionUpdate, rbac.ResourceGroup.All()) {
		httpapi.Forbidden(rw)
		return
	}
	clientID, ok := parseUUIDParam(rw, r, "client")
	if !ok {
		return
	}

	var req codersdk.UpdateClientAccountRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}

	var updated codersdk.ClientAccount
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		client, idx := state.findClient(clientID)
		if client == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		if req.Name != nil {
			for i, existing := range state.Clients {
				if i != idx && existing.Name == *req.Name {
					httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Client %q already exists.", *req.Name)})
					return errAbort
				}
			}
			client.Name = *req.Name
		}
		if req.DisplayName != nil {
			client.DisplayName = *req.DisplayName
		}
		updated = *client
		return saveClientAccessState(ctx, tx, state)
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, updated)
}

func (api *API) postClientProject(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !api.Authorize(r, policy.ActionCreate, rbac.ResourceGroup.All()) {
		httpapi.Forbidden(rw)
		return
	}
	clientID, ok := parseUUIDParam(rw, r, "client")
	if !ok {
		return
	}

	var req codersdk.CreateClientProjectRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}

	var created codersdk.ClientProject
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		client, _ := state.findClient(clientID)
		if client == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		if _, err = tx.GetUserByID(ctx, req.LeaderID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				httpapi.Write(ctx, rw, http.StatusBadRequest, codersdk.Response{Message: "Leader user does not exist."})
				return errAbort
			}
			return err
		}
		for _, existing := range client.Projects {
			if existing.Name == req.Name {
				httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Project %q already exists.", req.Name)})
				return errAbort
			}
		}
		created = codersdk.ClientProject{
			ID:          uuid.New(),
			ClientID:    client.ID,
			Name:        req.Name,
			DisplayName: req.DisplayName,
			LeaderID:    req.LeaderID,
			Teams:       []codersdk.ProjectTeam{},
		}
		client.Projects = append(client.Projects, created)
		return saveClientAccessState(ctx, tx, state)
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusCreated, created)
}

func (api *API) listClientProjects(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	clientID, ok := parseUUIDParam(rw, r, "client")
	if !ok {
		return
	}
	state, err := loadClientAccessState(ctx, api.Database)
	if err != nil {
		httpapi.InternalServerError(rw, err)
		return
	}
	client, _ := state.findClient(clientID)
	if client == nil {
		httpapi.ResourceNotFound(rw)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, client.Projects)
}

func (api *API) patchClientProject(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !api.Authorize(r, policy.ActionUpdate, rbac.ResourceGroup.All()) {
		httpapi.Forbidden(rw)
		return
	}
	projectID, ok := parseUUIDParam(rw, r, "project")
	if !ok {
		return
	}
	var req codersdk.UpdateClientProjectRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}
	var updated codersdk.ClientProject
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		project, _, cIdx, pIdx := state.findProject(projectID)
		if project == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		if req.LeaderID != nil {
			if _, err = tx.GetUserByID(ctx, *req.LeaderID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					httpapi.Write(ctx, rw, http.StatusBadRequest, codersdk.Response{Message: "Leader user does not exist."})
					return errAbort
				}
				return err
			}
			project.LeaderID = *req.LeaderID
		}
		if req.Name != nil {
			for idx, existing := range client.Projects {
				if idx != pIdx && existing.Name == *req.Name {
					httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Project %q already exists.", *req.Name)})
					return errAbort
				}
			}
			project.Name = *req.Name
		}
		if req.DisplayName != nil {
			project.DisplayName = *req.DisplayName
		}
		state.Clients[cIdx].Projects[pIdx] = *project
		updated = *project
		return saveClientAccessState(ctx, tx, state)
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, updated)
}

func (api *API) postProjectTeam(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !api.Authorize(r, policy.ActionCreate, rbac.ResourceGroup.All()) {
		httpapi.Forbidden(rw)
		return
	}
	projectID, ok := parseUUIDParam(rw, r, "project")
	if !ok {
		return
	}
	var req codersdk.CreateProjectTeamRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}
	var created codersdk.ProjectTeam
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		project, client, cIdx, pIdx := state.findProject(projectID)
		if project == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		if _, err = tx.GetUserByID(ctx, req.LeaderID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				httpapi.Write(ctx, rw, http.StatusBadRequest, codersdk.Response{Message: "Leader user does not exist."})
				return errAbort
			}
			return err
		}
		for _, existing := range project.Teams {
			if existing.Name == req.Name {
				httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Team %q already exists.", req.Name)})
				return errAbort
			}
		}
		org, err := tx.GetDefaultOrganization(ctx)
		if err != nil {
			return err
		}
		teamID := uuid.New()
		group, err := tx.InsertGroup(ctx, database.InsertGroupParams{
			ID:             uuid.New(),
			Name:           req.Name,
			DisplayName:    req.DisplayName,
			OrganizationID: org.ID,
			AvatarURL:      "",
			QuotaAllowance: 0,
		})
		if err != nil {
			if database.IsUniqueViolation(err, database.UniqueGroupsNameOrganizationIDKey) {
				httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Group name %q already exists.", req.Name)})
				return errAbort
			}
			return err
		}
		created = codersdk.ProjectTeam{
			ID:          teamID,
			ProjectID:   project.ID,
			GroupID:     group.ID,
			Name:        req.Name,
			DisplayName: req.DisplayName,
			LeaderID:    req.LeaderID,
		}
		project.Teams = append(project.Teams, created)
		state.Clients[cIdx].Projects[pIdx] = *project
		err = saveClientAccessState(ctx, tx, state)
		if err != nil {
			return err
		}
		memberErr := tx.InsertGroupMember(ctx, database.InsertGroupMemberParams{
			UserID:    req.LeaderID,
			GroupID:   group.ID,
			CreatedAt: dbtime.Now(),
			UpdatedAt: dbtime.Now(),
		})
		if memberErr != nil && !database.IsUniqueViolation(memberErr, database.UniqueGroupMembersUserIDGroupIDKey) {
			return memberErr
		}
		return nil
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusCreated, created)
}

func (api *API) listProjectTeams(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	projectID, ok := parseUUIDParam(rw, r, "project")
	if !ok {
		return
	}
	state, err := loadClientAccessState(ctx, api.Database)
	if err != nil {
		httpapi.InternalServerError(rw, err)
		return
	}
	project, _, _, _ := state.findProject(projectID)
	if project == nil {
		httpapi.ResourceNotFound(rw)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, project.Teams)
}

func (api *API) patchProjectTeam(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamID, ok := parseUUIDParam(rw, r, "team")
	if !ok {
		return
	}
	var req codersdk.UpdateProjectTeamRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}
	var updated codersdk.ProjectTeam
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		team, project, _, cIdx, pIdx, tIdx := state.findTeam(teamID)
		if team == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		groupRecord, err := tx.GetGroupByID(ctx, team.GroupID)
		if err != nil {
			return err
		}
		if !api.Authorize(r, policy.ActionUpdate, rbac.ResourceGroup.WithID(groupRecord.ID).InOrg(groupRecord.OrganizationID)) {
			httpapi.Forbidden(rw)
			return errAbort
		}
		if req.LeaderID != nil {
			if _, err = tx.GetUserByID(ctx, *req.LeaderID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					httpapi.Write(ctx, rw, http.StatusBadRequest, codersdk.Response{Message: "Leader user does not exist."})
					return errAbort
				}
				return err
			}
			team.LeaderID = *req.LeaderID
			memberErr := tx.InsertGroupMember(ctx, database.InsertGroupMemberParams{
				UserID:    *req.LeaderID,
				GroupID:   team.GroupID,
				CreatedAt: dbtime.Now(),
				UpdatedAt: dbtime.Now(),
			})
			if memberErr != nil && !database.IsUniqueViolation(memberErr, database.UniqueGroupMembersUserIDGroupIDKey) {
				return memberErr
			}
		}
		if req.Name != nil {
			for idx, existing := range project.Teams {
				if idx != tIdx && existing.Name == *req.Name {
					httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Team %q already exists.", *req.Name)})
					return errAbort
				}
			}
			team.Name = *req.Name
		}
		if req.DisplayName != nil {
			team.DisplayName = *req.DisplayName
		}
		if req.Name != nil || req.DisplayName != nil {
			_, err = tx.UpdateGroupByID(ctx, database.UpdateGroupByIDParams{
				ID:             team.GroupID,
				Name:           team.Name,
				DisplayName:    team.DisplayName,
				AvatarURL:      groupRecord.AvatarURL,
				QuotaAllowance: groupRecord.QuotaAllowance,
			})
			if err != nil {
				if database.IsUniqueViolation(err, database.UniqueGroupsNameOrganizationIDKey) {
					httpapi.Write(ctx, rw, http.StatusConflict, codersdk.Response{Message: fmt.Sprintf("Group name %q already exists.", team.Name)})
					return errAbort
				}
				return err
			}
		}
		state.Clients[cIdx].Projects[pIdx].Teams[tIdx] = *team
		updated = *team
		return saveClientAccessState(ctx, tx, state)
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, updated)
}

func (api *API) postTeamMember(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamID, ok := parseUUIDParam(rw, r, "team")
	if !ok {
		return
	}
	var req codersdk.AddTeamMemberRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		team, _, _, _, _, _ := state.findTeam(teamID)
		if team == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		groupRecord, err := tx.GetGroupByID(ctx, team.GroupID)
		if err != nil {
			return err
		}
		if !api.Authorize(r, policy.ActionUpdate, rbac.ResourceGroup.WithID(groupRecord.ID).InOrg(groupRecord.OrganizationID)) {
			httpapi.Forbidden(rw)
			return errAbort
		}
		if _, err = tx.GetUserByID(ctx, req.UserID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				httpapi.Write(ctx, rw, http.StatusBadRequest, codersdk.Response{Message: "User does not exist."})
				return errAbort
			}
			return err
		}
		insertErr := tx.InsertGroupMember(ctx, database.InsertGroupMemberParams{
			UserID:    req.UserID,
			GroupID:   team.GroupID,
			CreatedAt: dbtime.Now(),
			UpdatedAt: dbtime.Now(),
		})
		if insertErr != nil && !database.IsUniqueViolation(insertErr, database.UniqueGroupMembersUserIDGroupIDKey) {
			return insertErr
		}
		return nil
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (api *API) deleteTeamMember(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	teamID, ok := parseUUIDParam(rw, r, "team")
	if !ok {
		return
	}
	userID, ok := parseUUIDParam(rw, r, "user")
	if !ok {
		return
	}
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		team, _, _, _, _, _ := state.findTeam(teamID)
		if team == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		groupRecord, err := tx.GetGroupByID(ctx, team.GroupID)
		if err != nil {
			return err
		}
		if !api.Authorize(r, policy.ActionUpdate, rbac.ResourceGroup.WithID(groupRecord.ID).InOrg(groupRecord.OrganizationID)) {
			httpapi.Forbidden(rw)
			return errAbort
		}
		delErr := tx.DeleteGroupMemberFromGroup(ctx, database.DeleteGroupMemberFromGroupParams{
			UserID:  userID,
			GroupID: team.GroupID,
		})
		if delErr != nil && !errors.Is(delErr, sql.ErrNoRows) {
			return delErr
		}
		return nil
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func buildWorkspaceBinding(client *codersdk.ClientAccount, project *codersdk.ClientProject, team *codersdk.ProjectTeam) codersdk.WorkspaceTeamBinding {
	clientCopy := *client
	clientCopy.Projects = nil
	projectCopy := *project
	projectCopy.Teams = nil
	teamCopy := *team
	return codersdk.WorkspaceTeamBinding{Client: clientCopy, Project: projectCopy, Team: teamCopy}
}

func (api *API) getWorkspaceTeam(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspace := httpmw.WorkspaceParam(r)
	if !api.Authorize(r, policy.ActionRead, workspace.RBACObject()) {
		httpapi.Forbidden(rw)
		return
	}
	state, err := loadClientAccessState(ctx, api.Database)
	if err != nil {
		httpapi.InternalServerError(rw, err)
		return
	}
	teamID, ok := state.assignmentForWorkspace(workspace.ID)
	if !ok {
		httpapi.ResourceNotFound(rw)
		return
	}
	team, project, client, _, _, _ := state.findTeam(teamID)
	if team == nil {
		httpapi.ResourceNotFound(rw)
		return
	}
	binding := buildWorkspaceBinding(client, project, team)
	httpapi.Write(ctx, rw, http.StatusOK, binding)
}

func (api *API) postWorkspaceTeam(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspace := httpmw.WorkspaceParam(r)
	if !api.Authorize(r, policy.ActionShare, workspace.RBACObject()) {
		httpapi.Forbidden(rw)
		return
	}
	var req codersdk.WorkspaceTeamAssignmentRequest
	if !httpapi.Read(ctx, rw, r, &req) {
		return
	}
	var binding codersdk.WorkspaceTeamBinding
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		team, project, client, cIdx, pIdx, tIdx := state.findTeam(req.TeamID)
		if team == nil {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		workspaceRecord, err := tx.GetWorkspaceByID(ctx, workspace.ID)
		if err != nil {
			return err
		}
		if existingTeamID, ok := state.assignmentForWorkspace(workspace.ID); ok && existingTeamID != team.ID {
			if oldTeam, oldProject, _, _, _, _ := state.findTeam(existingTeamID); oldTeam != nil {
				clearWorkspaceTeamAccess(&workspaceRecord, oldTeam, oldProject)
			}
		}
		state.Clients[cIdx].Projects[pIdx].Teams[tIdx] = *team
		applyWorkspaceTeamAccess(&workspaceRecord, team, project)
		state.setAssignment(workspace.ID, team.ID)
		if err := saveClientAccessState(ctx, tx, state); err != nil {
			return err
		}
		err = tx.UpdateWorkspaceACLByID(ctx, database.UpdateWorkspaceACLByIDParams{
			ID:       workspaceRecord.ID,
			UserACL:  workspaceRecord.UserACL,
			GroupACL: workspaceRecord.GroupACL,
		})
		if err != nil {
			return err
		}
		binding = buildWorkspaceBinding(client, project, team)
		return nil
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	httpapi.Write(ctx, rw, http.StatusOK, binding)
}

func (api *API) deleteWorkspaceTeam(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspace := httpmw.WorkspaceParam(r)
	if !api.Authorize(r, policy.ActionShare, workspace.RBACObject()) {
		httpapi.Forbidden(rw)
		return
	}
	err := api.Database.InTx(func(tx database.Store) error {
		state, err := loadClientAccessState(ctx, tx)
		if err != nil {
			return err
		}
		teamID, ok := state.assignmentForWorkspace(workspace.ID)
		if !ok {
			httpapi.ResourceNotFound(rw)
			return errAbort
		}
		team, project, _, _, _, _ := state.findTeam(teamID)
		if team == nil {
			state.clearAssignment(workspace.ID)
			return saveClientAccessState(ctx, tx, state)
		}
		workspaceRecord, err := tx.GetWorkspaceByID(ctx, workspace.ID)
		if err != nil {
			return err
		}
		clearWorkspaceTeamAccess(&workspaceRecord, team, project)
		state.clearAssignment(workspace.ID)
		if err := saveClientAccessState(ctx, tx, state); err != nil {
			return err
		}
		return tx.UpdateWorkspaceACLByID(ctx, database.UpdateWorkspaceACLByIDParams{
			ID:       workspaceRecord.ID,
			UserACL:  workspaceRecord.UserACL,
			GroupACL: workspaceRecord.GroupACL,
		})
	}, nil)
	if err != nil {
		if errors.Is(err, errAbort) {
			return
		}
		httpapi.InternalServerError(rw, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func applyWorkspaceTeamAccess(workspace *database.Workspace, team *codersdk.ProjectTeam, project *codersdk.ClientProject) {
	if workspace.GroupACL == nil {
		workspace.GroupACL = database.WorkspaceACL{}
	}
	if workspace.UserACL == nil {
		workspace.UserACL = database.WorkspaceACL{}
	}
	workspace.GroupACL[team.GroupID.String()] = database.WorkspaceACLEntry{Permissions: db2sdk.WorkspaceRoleActions(codersdk.WorkspaceRoleUse)}
	adminActions := db2sdk.WorkspaceRoleActions(codersdk.WorkspaceRoleAdmin)
	workspace.UserACL[team.LeaderID.String()] = database.WorkspaceACLEntry{Permissions: adminActions}
	workspace.UserACL[project.LeaderID.String()] = database.WorkspaceACLEntry{Permissions: adminActions}
}

func clearWorkspaceTeamAccess(workspace *database.Workspace, team *codersdk.ProjectTeam, project *codersdk.ClientProject) {
	if workspace.GroupACL != nil {
		if entry, ok := workspace.GroupACL[team.GroupID.String()]; ok {
			expected := db2sdk.WorkspaceRoleActions(codersdk.WorkspaceRoleUse)
			if slice.SameElements(entry.Permissions, expected) {
				delete(workspace.GroupACL, team.GroupID.String())
			}
		}
	}
	adminActions := db2sdk.WorkspaceRoleActions(codersdk.WorkspaceRoleAdmin)
	if workspace.UserACL != nil {
		if entry, ok := workspace.UserACL[team.LeaderID.String()]; ok && slice.SameElements(entry.Permissions, adminActions) {
			delete(workspace.UserACL, team.LeaderID.String())
		}
		if entry, ok := workspace.UserACL[project.LeaderID.String()]; ok && slice.SameElements(entry.Permissions, adminActions) {
			delete(workspace.UserACL, project.LeaderID.String())
		}
	}
}
