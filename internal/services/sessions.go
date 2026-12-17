package services

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"github.com/vijayvenkatj/envcrypt/database"
	"github.com/vijayvenkatj/envcrypt/internal/config"
	"github.com/vijayvenkatj/envcrypt/internal/errors"
	"github.com/vijayvenkatj/envcrypt/internal/helpers"
	dberrors "github.com/vijayvenkatj/envcrypt/internal/helpers/db"
)

type SessionService struct {
	q     *database.Queries
	db    *sql.DB
	audit *AuditService
}

func NewSessionService(q *database.Queries, db *sql.DB) *SessionService {
	return &SessionService{q: q, db: db}
}

func (s *SessionService) Create(ctx context.Context, repoPrincipal string) (*uuid.UUID, *uuid.UUID, error) {

	serviceRole, err := s.q.GetServiceRoleByPrincipal(ctx, repoPrincipal)
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionLogin, ActorType: config.ActorTypeService, ActorID: "unknown", ActorEmail: repoPrincipal, Status: config.StatusFailure, ErrMsg: helpers.Ptr("service role not found")})
		if dberrors.IsNoRows(err) {
			return nil, nil, errors.NotFound("Service role", fmt.Sprintf("No service role found for principal '%s'", repoPrincipal))
		}
		return nil, nil, errors.Internal(err)
	}

	projectDelegation, err := s.q.GetDelegation(ctx, serviceRole.ID)
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionLogin, ActorType: config.ActorTypeService, ActorID: serviceRole.ID.String(), ActorEmail: repoPrincipal, Status: config.StatusFailure, ErrMsg: helpers.Ptr("service delegation not found")})
		if dberrors.IsNoRows(err) {
			return nil, nil, errors.NotFound("Delegation", "Ensure the service role is delegated to a project")
		}
		return nil, nil, errors.Internal(err)
	}

	session, err := s.q.CreateCISession(ctx, database.CreateCISessionParams{
		ID:            uuid.New(),
		ProjectID:     uuid.NullUUID{UUID: projectDelegation.ProjectID, Valid: true},
		Env:           sql.NullString{String: projectDelegation.Env, Valid: true},
		ServiceRoleID: uuid.NullUUID{UUID: serviceRole.ID, Valid: true},
		GithubRepo:    sql.NullString{String: repoPrincipal, Valid: true},
	})

	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionLogin, ActorType: config.ActorTypeService, ActorID: serviceRole.ID.String(), ActorEmail: repoPrincipal, ProjectID: &projectDelegation.ProjectID, Environment: &projectDelegation.Env, Status: config.StatusFailure, ErrMsg: helpers.Ptr(err.Error())})
		return nil, nil, errors.InternalMessage(fmt.Sprintf("Failed to create session for %s/%s", projectDelegation.ProjectName, projectDelegation.Env), err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionLogin, ActorType: config.ActorTypeService, ActorID: serviceRole.ID.String(), ActorEmail: repoPrincipal, ProjectID: &projectDelegation.ProjectID, Environment: &projectDelegation.Env, TargetID: helpers.Ptr(session.ID.String()), Status: config.StatusSuccess})

	return &session.ID, &projectDelegation.ProjectID, nil
}

func (s *SessionService) Login(ctx context.Context, userID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, errors.InternalMessage("Unable to begin login transaction", err)
	}
	defer tx.Rollback()

	txQ := s.q.WithTx(tx)

	if err = txQ.DeleteExpiredSessions(ctx); err != nil {
		return nil, nil, errors.Internal(err)
	}
	if err = txQ.DeleteExpiredRefreshTokens(ctx); err != nil {
		return nil, nil, errors.Internal(err)
	}

	refreshToken, err := txQ.CreateRefreshToken(ctx, database.CreateRefreshTokenParams{
		ID:     uuid.New(),
		UserID: userID,
	})
	if err != nil {
		return nil, nil, errors.Internal(err)
	}

	accessToken, err := txQ.CreateUserSession(ctx, database.CreateUserSessionParams{
		ID:     uuid.New(),
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		return nil, nil, errors.Internal(err)
	}

	if err = tx.Commit(); err != nil {
		return nil, nil, errors.InternalMessage("Unable to commit login transaction", err)
	}

	return &accessToken.ID, &refreshToken.ID, nil
}

func (s *SessionService) Refresh(ctx context.Context, userID, refreshToken uuid.UUID) (*uuid.UUID, error) {

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errors.InternalMessage("Unable to begin refresh transaction", err)
	}
	defer tx.Rollback()

	txQ := s.q.WithTx(tx)

	locked, err := txQ.LockRefreshToken(ctx, database.LockRefreshTokenParams{
		ID:     refreshToken,
		UserID: userID,
	})
	if err != nil {
		return nil, errors.Internal(err)
	}
	if locked == 0 {
		return nil, errors.Unauthorized("REFRESH_TOKEN_INVALID", "Your login has expired", "Log in again, and update the envcrypt CLI if this keeps happening")
	}

	accessToken, err := txQ.CreateUserSession(ctx, database.CreateUserSessionParams{
		ID:     uuid.New(),
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		return nil, errors.Internal(err)
	}

	if err = tx.Commit(); err != nil {
		return nil, errors.InternalMessage("Unable to commit refresh transaction", err)
	}

	return &accessToken.ID, nil
}

func (s *SessionService) GetCISession(ctx context.Context, sessionID, projectID uuid.UUID, env string) (*database.Session, error) {

	session, err := s.q.GetSession(ctx, sessionID)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.Unauthorized("SESSION_EXPIRED", "CI session is invalid or expired", "Run 'envcrypt ci login' again with an up-to-date CLI")
		}
		return nil, errors.Internal(err)
	}

	if !session.ProjectID.Valid || !session.ServiceRoleID.Valid || !session.Env.Valid {
		return nil, errors.Unauthorized("SESSION_INVALID", "This is not a CI session", "")
	}

	if (session.ProjectID.UUID != projectID) || (session.Env.String != env) {
		return nil, errors.Forbidden("Project ID and environment do not match session", "Use the environment this service role was granted")
	}

	return &session, nil
}

func (s *SessionService) GetProjectKeys(ctx context.Context, requestBody config.ServiceRollProjectKeyRequest) (*config.ServiceRollProjectKeyResponse, error) {

	session, err := s.GetCISession(ctx, requestBody.SessionID, requestBody.ProjectID, requestBody.Env)
	if err != nil {
		return nil, err
	}

	projectKeys, err := s.q.GetDelegatedKeys(ctx, database.GetDelegatedKeysParams{
		ProjectID:     session.ProjectID.UUID,
		Env:           session.Env.String,
		ServiceRoleID: session.ServiceRoleID.UUID,
	})
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Project keys", "Ensure delegation is configured for this service role")
		}
		return nil, errors.Internal(err)
	}

	return &config.ServiceRollProjectKeyResponse{
		ProjectId:          session.ProjectID.UUID,
		WrappedPRK:         projectKeys.WrappedPrk,
		WrapNonce:          projectKeys.WrapNonce,
		EphemeralPublicKey: projectKeys.WrapEphemeralPub,
	}, nil
}

func (s *SessionService) GetSessionUser(ctx context.Context, sessionID uuid.UUID) (uuid.UUID, error) {
	session, err := s.q.GetSession(ctx, sessionID)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return uuid.Nil, errors.Unauthorized("SESSION_EXPIRED", "Session is invalid or expired", "Please log in again")
		}
		return uuid.Nil, errors.Internal(err)
	}

	if !session.UserID.Valid {
		return uuid.Nil, errors.Forbidden("CI sessions can't access this resource", "")
	}

	return session.UserID.UUID, nil
}
