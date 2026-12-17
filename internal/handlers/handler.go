package handlers

import (
	"context"

	"github.com/vijayvenkatj/envcrypt/internal/services"
)

type Handler struct {
	Services *services.Services
	OIDC     OIDCVerifier
}

func NewHandler(services *services.Services) *Handler {
	return &Handler{
		Services: services,
		OIDC:     NewGithubOIDCVerifier(context.Background(), "envcrypts/envcrypt"),
	}
}
