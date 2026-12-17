package services

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/vijayvenkatj/envcrypt/database"
	"github.com/vijayvenkatj/envcrypt/internal/config"
	"github.com/vijayvenkatj/envcrypt/internal/errors"
	"github.com/vijayvenkatj/envcrypt/internal/helpers"
	dberrors "github.com/vijayvenkatj/envcrypt/internal/helpers/db"
)

type EnvServices struct {
	q     *database.Queries
	db    *sql.DB
	audit *AuditService
}

func NewEnvService(q *database.Queries) *EnvServices {
	return &EnvServices{
		q: q,
	}
}

func (s *EnvServices) GetEnv(ctx context.Context, requestBody config.GetEnvRequest) (*config.GetEnvResponse, error) {

	user, err := s.q.GetUserByID(ctx, requestBody.UserId)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("User", "")
		}
		return nil, errors.Internal(err)
	}

	_, err = s.q.GetUserProjectRole(ctx, database.GetUserProjectRoleParams{
		UserID:    user.ID,
		ProjectID: requestBody.ProjectId,
		IsRevoked: false,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeUser, ActorID: user.ID.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("permission denied")})
		if dberrors.IsNoRows(err) {
			return nil, errors.Forbidden("You don't have permission to access this environment", "")
		}
		return nil, errors.Internal(err)
	}

	var env database.EnvVersion
	if requestBody.Version != nil {
		env, err = s.q.GetEnv(ctx, database.GetEnvParams{
			ProjectID: requestBody.ProjectId,
			EnvName:   requestBody.EnvName,
			Version:   *requestBody.Version,
		})
		if err != nil {
			if dberrors.IsNoRows(err) {
				return nil, errors.NotFound("Environment", "Check the environment name and version")
			}
			return nil, errors.Internal(err)
		}
	} else {
		env, err = s.q.GetLatestEnv(ctx, database.GetLatestEnvParams{
			ProjectID: requestBody.ProjectId,
			EnvName:   requestBody.EnvName,
		})
		if err != nil {
			s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeUser, ActorID: user.ID.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("env not found")})
			if dberrors.IsNoRows(err) {
				return nil, errors.NotFound("Environment", "Check the environment name")
			}
			return nil, errors.Internal(err)
		}
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeUser, ActorID: user.ID.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusSuccess})

	return &config.GetEnvResponse{
		CipherText:        env.Ciphertext,
		Nonce:             env.Nonce,
		WrappedDEK:        env.WrappedDek,
		DekNonce:          env.DekNonce,
		EncryptionVersion: env.EncryptionVersion,
		Version:           env.Version,
	}, nil
}

func (s *EnvServices) GetEnvVersions(ctx context.Context, requestBody config.GetEnvVersionsRequest) (*config.GetEnvVersionsResponse, error) {
	user, err := s.q.GetUserByID(ctx, requestBody.UserId)
	if err != nil {
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("User", "")
		}
		return nil, errors.Internal(err)
	}

	_, err = s.q.GetUserProjectRole(ctx, database.GetUserProjectRoleParams{
		UserID:    user.ID,
		ProjectID: requestBody.ProjectId,
		IsRevoked: false,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeUser, ActorID: user.ID.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("permission denied")})
		if dberrors.IsNoRows(err) {
			return nil, errors.Forbidden("You don't have permission to access this environment", "")
		}
		return nil, errors.Internal(err)
	}

	envVersions, err := s.q.GetEnvVersions(ctx, database.GetEnvVersionsParams{
		ProjectID: requestBody.ProjectId,
		EnvName:   requestBody.EnvName,
	})
	if err != nil {
		return nil, errors.Internal(err)
	}

	var envResponses []config.EnvResponse

	for _, envVersion := range envVersions {
		var metadata config.Metadata
		err = json.Unmarshal(envVersion.Metadata, &metadata)
		if err != nil {
			continue
		}

		envResponses = append(envResponses, config.EnvResponse{
			CipherText:        envVersion.Ciphertext,
			Nonce:             envVersion.Nonce,
			WrappedDEK:        envVersion.WrappedDek,
			DekNonce:          envVersion.DekNonce,
			EncryptionVersion: envVersion.EncryptionVersion,
			Version:           envVersion.Version,
			Metadata:          metadata,
		})
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeUser, ActorID: user.ID.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusSuccess})

	return &config.GetEnvVersionsResponse{EnvVersions: envResponses}, nil
}

func (s *EnvServices) AddEnv(ctx context.Context, requestBody config.AddEnvRequest) (int32, error) {

	user, err := s.q.GetUserByID(ctx, requestBody.UserId)
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPush, ActorType: config.ActorTypeUser, ActorID: requestBody.UserId.String(), ActorEmail: "unknown", ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("user not found")})
		if dberrors.IsNoRows(err) {
			return 0, errors.NotFound("User", "")
		}
		return 0, errors.Internal(err)
	}

	_, err = s.q.GetUserProjectRole(ctx, database.GetUserProjectRoleParams{
		UserID:    requestBody.UserId,
		ProjectID: requestBody.ProjectId,
		IsRevoked: false,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPush, ActorType: config.ActorTypeUser, ActorID: requestBody.UserId.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("user doesn't have permission to store env")})
		if dberrors.IsNoRows(err) {
			return 0, errors.Forbidden("You don't have permission to push to this environment", "")
		}
		return 0, errors.Internal(err)
	}

	metadata, err := json.Marshal(requestBody.Metadata)
	if err != nil {
		return 0, errors.InternalMessage("Failed to serialize env metadata", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errors.InternalMessage("Unable to begin env transaction", err)
	}
	defer tx.Rollback()

	txQ := s.q.WithTx(tx)

	locked, err := txQ.LockPRKVersion(ctx, database.LockPRKVersionParams{
		ID:         requestBody.ProjectId,
		PrkVersion: requestBody.PRKVersion,
	})
	if err != nil {
		return 0, errors.Internal(err)
	}
	if locked == 0 {
		tx.Rollback()
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPush, ActorType: config.ActorTypeUser, ActorID: requestBody.UserId.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("project key was rotated during push")})
		return 0, errors.Conflict("The project key was rotated during this push", "Run the command again")
	}

	env, err := txQ.AddEnv(ctx, database.AddEnvParams{
		ID:                uuid.New(),
		ProjectID:         requestBody.ProjectId,
		EnvName:           requestBody.EnvName,
		Ciphertext:        requestBody.CipherText,
		Nonce:             requestBody.Nonce,
		WrappedDek:        requestBody.WrappedDEK,
		DekNonce:          requestBody.DekNonce,
		EncryptionVersion: requestBody.EncryptionVersion,
		CreatedBy:         requestBody.UserId,
		Metadata:          metadata,
	})
	if err != nil {
		tx.Rollback()
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPush, ActorType: config.ActorTypeUser, ActorID: requestBody.UserId.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr(err.Error())})
		return 0, errors.Internal(err)
	}

	if err = tx.Commit(); err != nil {
		return 0, errors.InternalMessage("Unable to commit env transaction", err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPush, ActorType: config.ActorTypeUser, ActorID: requestBody.UserId.String(), ActorEmail: user.Email, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusSuccess, Metadata: metadata})

	return env.Version, nil
}

func (s *EnvServices) GetEnvForCI(ctx context.Context, requestBody config.GetEnvForCIRequest, session *database.Session) (*config.GetEnvForCIResponse, error) {
	env, err := s.q.GetLatestEnv(ctx, database.GetLatestEnvParams{
		ProjectID: requestBody.ProjectId,
		EnvName:   requestBody.EnvName,
	})
	if err != nil {
		s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeService, ActorID: session.ServiceRoleID.UUID.String(), ActorEmail: session.GithubRepo.String, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusFailure, ErrMsg: helpers.Ptr("env not found")})
		if dberrors.IsNoRows(err) {
			return nil, errors.NotFound("Environment", "Check the environment name")
		}
		return nil, errors.Internal(err)
	}

	s.audit.Log(ctx, AuditEntry{Action: config.ActionEnvPull, ActorType: config.ActorTypeService, ActorID: session.ServiceRoleID.UUID.String(), ActorEmail: session.GithubRepo.String, ProjectID: &requestBody.ProjectId, Environment: &requestBody.EnvName, Status: config.StatusSuccess})

	return &config.GetEnvForCIResponse{
		CipherText:        env.Ciphertext,
		Nonce:             env.Nonce,
		WrappedDEK:        env.WrappedDek,
		DekNonce:          env.DekNonce,
		EncryptionVersion: env.EncryptionVersion,
	}, nil
}
