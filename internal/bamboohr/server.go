package bamboohr

import (
	"encoding/json"
	"net/http"

	"github.com/rs/zerolog"
)

// NewServer returns an http.Handler that serves BambooHR employee data.
func NewServer(emplReq EmployeeRequest, client *http.Client, log zerolog.Logger) http.Handler {
	srv := apiServer{emplReq, client, log}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /employees/all", srv.getAllEmployees)
	mux.HandleFunc("GET /employees/available", srv.getAvailableEmployees)

	return mux
}

type apiServer struct {
	EmployeeRequest
	*http.Client
	zerolog.Logger
}

func (srv *apiServer) getAllEmployees(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	employees, err := GetAllEmployees(ctx, srv.Client, srv.EmployeeRequest)
	if err != nil {
		srv.serveError(w, err, "get employees")
		return
	}

	srv.serveJSON(w, employees)
}

func (srv *apiServer) getAvailableEmployees(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	employees, err := GetAvailableEmployees(ctx, srv.Client, srv.EmployeeRequest)
	if err != nil {
		srv.serveError(w, err, "get employees")
		return
	}

	srv.serveJSON(w, employees)
}

func (srv *apiServer) serveError(w http.ResponseWriter, err error, msg string) {
	srv.Err(err).Msg(msg)
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(msg))
	_, _ = w.Write([]byte("\n"))
	_, _ = w.Write([]byte(err.Error()))
}

func (srv *apiServer) serveJSON(w http.ResponseWriter, src any) {
	w.Header().Add("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(src); err != nil {
		srv.Err(err).Msg("json marshal")
	}
}
