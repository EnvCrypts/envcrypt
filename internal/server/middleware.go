package server

import (
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/vijayvenkatj/envcrypt/internal/errors"
	"github.com/vijayvenkatj/envcrypt/internal/helpers/reqcontext"
	"github.com/vijayvenkatj/envcrypt/internal/services"
)

type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func WithErrors(debug bool, next HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := next(w, r)
		if err == nil {
			return
		}

		reqID, _, _ := reqcontext.GetRequestDetails(r.Context())
		ip, _ := r.Context().Value(reqcontext.IPAddressKey).(string)
		log.Printf("request error: id=%s method=%s path=%s ip=%s err=%v", reqID, r.Method, r.RequestURI, ip, err)
		errors.Render(w, err, debug)
	}
}

func AuthMiddleware(sessionService *services.SessionService, next HandlerFunc) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sessionID := r.Header.Get("X-Session-ID")
		if sessionID == "" {
			return errors.Unauthorized("SESSION_MISSING", "Session ID is required", "Log in to obtain a session")
		}

		sid, err := uuid.Parse(sessionID)
		if err != nil {
			return errors.Unauthorized("SESSION_INVALID", "Session ID format is invalid", "Provide a valid UUID session ID")
		}

		userID, err := sessionService.GetSessionUser(r.Context(), sid)
		if err != nil {
			return err
		}

		return next(w, r.WithContext(reqcontext.SetUserID(r.Context(), userID)))
	}
}

func RequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.ToValidUTF8(r.Header.Get("X-Request-Id"), "")
		if reqID == "" {
			reqID = uuid.New().String()
		}
		w.Header().Set("X-Request-Id", reqID)

		forwarded := r.Header.Get("X-Forwarded-For")
		ip := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:])
		if ip == "" {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			} else {
				ip = host
			}
		}

		ua := strings.ToValidUTF8(r.UserAgent(), "")

		ctx := reqcontext.SetRequestDetails(r.Context(), reqID, ip, ua)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
