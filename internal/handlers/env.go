package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/vijayvenkatj/envcrypt/internal/config"
	"github.com/vijayvenkatj/envcrypt/internal/errors"
	"github.com/vijayvenkatj/envcrypt/internal/helpers"
	"github.com/vijayvenkatj/envcrypt/internal/helpers/reqcontext"
)

func (handler *Handler) GetEnv(w http.ResponseWriter, r *http.Request) error {

	var RequestBody config.GetEnvRequest

	if err := json.NewDecoder(r.Body).Decode(&RequestBody); err != nil {
		return errors.BadRequest("Invalid request body", "")
	}
	defer r.Body.Close()
	RequestBody.UserId = reqcontext.GetUserID(r.Context())

	resp, err := handler.Services.Env.GetEnv(r.Context(), RequestBody)
	if err != nil {
		return err
	}

	helpers.WriteResponse(w, http.StatusOK, resp)
	return nil
}

func (handler *Handler) GetEnvVersions(w http.ResponseWriter, r *http.Request) error {

	var RequestBody config.GetEnvVersionsRequest

	if err := json.NewDecoder(r.Body).Decode(&RequestBody); err != nil {
		return errors.BadRequest("Invalid request body", "")
	}
	defer r.Body.Close()
	RequestBody.UserId = reqcontext.GetUserID(r.Context())

	resp, err := handler.Services.Env.GetEnvVersions(r.Context(), RequestBody)
	if err != nil {
		return err
	}

	helpers.WriteResponse(w, http.StatusOK, resp)
	return nil
}

func (handler *Handler) AddEnv(w http.ResponseWriter, r *http.Request) error {
	var RequestBody config.AddEnvRequest

	if err := json.NewDecoder(r.Body).Decode(&RequestBody); err != nil {
		return errors.BadRequest("Invalid request body", "")
	}
	defer r.Body.Close()
	RequestBody.UserId = reqcontext.GetUserID(r.Context())

	if RequestBody.EnvName == "" {
		return errors.Validation(map[string]string{"env_name": "env_name is required"})
	}

	version, err := handler.Services.Env.AddEnv(r.Context(), RequestBody)
	if err != nil {
		return err
	}

	helpers.WriteResponse(w, http.StatusCreated, config.AddEnvResponse{
		Message: "env added successfully",
		Version: version,
	})
	return nil
}

func (handler *Handler) GetCIEnv(w http.ResponseWriter, r *http.Request) error {

	var requestBody config.GetEnvForCIRequest
	if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
		return errors.BadRequest("Invalid request body", "")
	}
	defer r.Body.Close()

	session, err := handler.Services.SessionService.GetCISession(r.Context(), requestBody.SessionId, requestBody.ProjectId, requestBody.EnvName)
	if err != nil {
		return err
	}

	responseBody, err := handler.Services.Env.GetEnvForCI(r.Context(), requestBody, session)
	if err != nil {
		return err
	}

	helpers.WriteResponse(w, http.StatusOK, responseBody)
	return nil
}
