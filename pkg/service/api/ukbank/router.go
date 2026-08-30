package ukbank

import (
	"net/http"
)

// Router sets up the UK bank transfer API routes
type Router struct {
	handler *Handler
}

// NewRouter creates a new UK bank transfer router
func NewRouter(handler *Handler) *Router {
	return &Router{
		handler: handler,
	}
}

// SetupRoutes registers all UK bank transfer API routes
func (r *Router) SetupRoutes() {
	http.HandleFunc("/api/v1/uk-transfers/initiate", r.handler.InitiateTransfer)
	http.HandleFunc("/api/v1/uk-transfers/status", r.handler.GetTransferStatus)
	http.HandleFunc("/api/v1/uk-transfers/validate-details", r.handler.ValidateBankDetails)
	http.HandleFunc("/api/v1/uk-transfers/health", r.healthCheck)
}

func (r *Router) healthCheck(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"healthy","service":"uk-bank-transfers"}`))
}
