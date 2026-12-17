package services

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/vijayvenkatj/envcrypt/database"
	"github.com/vijayvenkatj/envcrypt/internal/config"
	"github.com/vijayvenkatj/envcrypt/internal/errors"
	"github.com/vijayvenkatj/envcrypt/internal/helpers"
	dberrors "github.com/vijayvenkatj/envcrypt/internal/helpers/db"
)

type ServiceRoleServices struct {
	q     *database.Queries
	audit *AuditService
}

func NewServiceRoleService(q *database.Queries) *ServiceRoleServices {
	return &ServiceRoleServices{
		q: q,
	}
}

func (s *ServiceRoleServices) List(ctx context.Context, requestBody config.ServiceRoleListRequest) (*config.ServiceRoleListResponse, error) {

	serviceRolesDB, err := s.q.GetServiceRolesByAdmin(ctx, requestBody.CreatedBy)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Service role", "")
		}
		return nil, errors.Internal(err)
	}

	serviceRoles := make([]config.ServiceRole, len(serviceRolesDB))
	for i := range serviceRolesDB {
		serviceRoles[i] = config.ServiceRole{
			ID:                   serviceRolesDB[i].ID,
			Name:                 serviceRolesDB[i].Name,
			ServiceRolePublicKey: serviceRolesDB[i].ServiceRolePublicKey,
			RepoPrincipal:        serviceRolesDB[i].RepoPrincipal,
			CreatedAt:            serviceRolesDB[i].CreatedAt,
			CreatedBy:            serviceRolesDB[i].CreatedBy,
		}
	}

	return &config.ServiceRoleListResponse{ServiceRoles: serviceRoles}, nil
}

func (s *ServiceRoleServices) Create(ctx context.Context, requestBody config.ServiceRoleCreateRequest) (*config.ServiceRoleCreateResponse, error) {

	creator, err := s.q.GetUserByID(ctx, requestBody.CreatedBy)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("User", "")
		}
		return nil, errors.Internal(err)
	}

	serviceRole, err := s.q.CreateServiceRole(ctx, database.CreateServiceRoleParams{
		ID:                   uuid.New(),
		Name:                 requestBody.ServiceRoleName,
		ServiceRolePublicKey: requestBody.ServiceRolePublicKey,
		RepoPrincipal:        requestBody.RepoPrincipal,
		CreatedBy:            requestBody.CreatedBy,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleCreate, ActorType: config.ActorTypeUser, ActorID: requestBody.CreatedBy.String(), ActorEmail: creator.Email, Status: config.StatusFailure, ErrMsg: helpers.Ptr(err.Error())})
		if dberrors.IsUniqueViolation(err) {
			return nil, errors.Conflict("Service role already exists", "Choose a different name or principal")
		}
		return nil, errors.Internal(err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleCreate, ActorType: config.ActorTypeUser, ActorID: requestBody.CreatedBy.String(), ActorEmail: creator.Email, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusSuccess})

	return &config.ServiceRoleCreateResponse{
		Message: fmt.Sprintf("service role '%s' created", serviceRole.Name),
		ServiceRole: config.ServiceRole{
			ID:                   serviceRole.ID,
			Name:                 serviceRole.Name,
			ServiceRolePublicKey: requestBody.ServiceRolePublicKey,
			RepoPrincipal:        requestBody.RepoPrincipal,
			CreatedBy:            requestBody.CreatedBy,
			CreatedAt:            serviceRole.CreatedAt,
		},
	}, nil
}

func (s *ServiceRoleServices) Get(ctx context.Context, requestBody config.ServiceRoleGetRequest) (*config.ServiceRoleGetResponse, error) {

	serviceRole, err := s.q.GetServiceRoleByPrincipal(ctx, requestBody.RepoPrincipal)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Service role", "")
		}
		return nil, errors.Internal(err)
	}

	return &config.ServiceRoleGetResponse{
		ServiceRole: config.ServiceRole{
			ID:                   serviceRole.ID,
			Name:                 serviceRole.Name,
			ServiceRolePublicKey: serviceRole.ServiceRolePublicKey,
			RepoPrincipal:        serviceRole.RepoPrincipal,
			CreatedBy:            serviceRole.CreatedBy,
			CreatedAt:            serviceRole.CreatedAt,
		},
		Message: fmt.Sprintf("service role '%s retrieved'", serviceRole.Name),
	}, nil
}

func (s *ServiceRoleServices) Delete(ctx context.Context, requestBody config.ServiceRoleDeleteRequest) error {

	actor, err := s.q.GetUserByID(ctx, requestBody.CreatedBy)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return errors.NotFound("User", "")
		}
		return errors.Internal(err)
	}

	serviceRole, err := s.q.GetServiceRoleById(ctx, requestBody.ServiceRoleId)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return errors.NotFound("Service role", "")
		}
		return errors.Internal(err)
	}
	if requestBody.CreatedBy != serviceRole.CreatedBy {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleDelete, ActorType: config.ActorTypeUser, ActorID: requestBody.CreatedBy.String(), ActorEmail: actor.Email, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusFailure, ErrMsg: helpers.Ptr("not authorized to delete service role")})
		return errors.Forbidden("Not authorized to delete this service role", "Only the creator can delete it")
	}

	_, err = s.q.DeleteServiceRole(ctx, serviceRole.ID)
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleDelete, ActorType: config.ActorTypeUser, ActorID: requestBody.CreatedBy.String(), ActorEmail: actor.Email, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusFailure, ErrMsg: helpers.Ptr(err.Error())})
		return errors.Internal(err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleDelete, ActorType: config.ActorTypeUser, ActorID: requestBody.CreatedBy.String(), ActorEmail: actor.Email, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusSuccess})
	return nil
}

func (s *ServiceRoleServices) DelegateAccess(ctx context.Context, requestBody config.ServiceRoleDelegateRequest) error {

	actor, err := s.q.GetUserByID(ctx, requestBody.DelegatedBy)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return errors.NotFound("User", "")
		}
		return errors.Internal(err)
	}

	projectRole, err := s.q.GetUserProjectRole(ctx, database.GetUserProjectRoleParams{
		UserID:    requestBody.DelegatedBy,
		ProjectID: requestBody.ProjectId,
	})
	if err != nil {
		if dberrors.IsNoRows(err) {
			return errors.NotFound("Project role", "")
		}
		return errors.Internal(err)
	}

	if projectRole.Role != "admin" {
		return errors.Forbidden("Only project admins can perform this action", "")
	}
	if projectRole.IsRevoked {
		return errors.Forbidden("Your access to this project has been revoked", "Contact the project admin")
	}

	serviceRole, err := s.q.GetServiceRoleByPrincipal(ctx, requestBody.RepoPrincipal)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return errors.NotFound("Service role", "")
		}
		return errors.Internal(err)
	}

	if serviceRole.CreatedBy != requestBody.DelegatedBy {
		return errors.Forbidden("Not authorized to grant access to this service role", "Only the creator can grant it")
	}

	delegation, err := s.q.GetDelegation(ctx, serviceRole.ID)
	if err != nil && !dberrors.IsNoRows(err) {
		return errors.Internal(err)
	}
	if err == nil && (delegation.ProjectID != requestBody.ProjectId || delegation.Env != requestBody.EnvName) {
		return errors.Conflict("Service role is already delegated to another environment", "Create a separate service role for each environment")
	}

	_, err = s.q.DelegateAccess(ctx, database.DelegateAccessParams{
		ServiceRoleID:    serviceRole.ID,
		ProjectID:        requestBody.ProjectId,
		Env:              requestBody.EnvName,
		WrappedPrk:       requestBody.WrappedPRK,
		WrapNonce:        requestBody.WrapNonce,
		WrapEphemeralPub: requestBody.EphemeralPublicKey,
		DelegatedBy:      requestBody.DelegatedBy,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleDelegate, ActorType: config.ActorTypeUser, ActorID: requestBody.DelegatedBy.String(), ActorEmail: actor.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusFailure, ErrMsg: helpers.Ptr(err.Error())})
		return errors.Internal(err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionServiceRoleDelegate, ActorType: config.ActorTypeUser, ActorID: requestBody.DelegatedBy.String(), ActorEmail: actor.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, TargetID: helpers.Ptr(serviceRole.ID.String()), Status: config.StatusSuccess})
	return nil
}

func (s *ServiceRoleServices) GetPerms(ctx context.Context, requestBody config.ServiceRolePermsRequest) (*config.ServiceRolePermsResponse, error) {

	serviceRole, err := s.q.GetServiceRoleByPrincipal(ctx, requestBody.RepoPrincipal)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Service role", "")
		}
		return nil, errors.Internal(err)
	}
	if serviceRole.CreatedBy != requestBody.UserID {
		return nil, errors.Forbidden("Not authorized to view this service role's permissions", "Only the creator can view them")
	}

	projectDelegated, err := s.q.GetDelegation(ctx, serviceRole.ID)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Delegation", "Ensure the service role is delegated to a project")
		}
		return nil, errors.Internal(err)
	}

	return &config.ServiceRolePermsResponse{
		ProjectID:   projectDelegated.ProjectID,
		ProjectName: projectDelegated.ProjectName,
		Env:         projectDelegated.Env,
	}, nil
}
