package bamboohr

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/rs/zerolog"
)

// NewServer returns an http.Handler that serves BambooHR employee data.
func NewServer(emplReq EmployeeRequest, client *http.Client, log zerolog.Logger) http.Handler {
	srv := apiServer{emplReq, client, log}

	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /employees/all", srv.serveEmployees(GetAllEmployees))
	mux.HandleFunc(http.MethodGet+" /employees/available", srv.serveEmployees(GetAvailableEmployees))

	return mux
}

type apiServer struct {
	EmployeeRequest
	*http.Client
	zerolog.Logger
}

func (srv *apiServer) serveEmployees(
	fetch func(context.Context, *http.Client, EmployeeRequest) ([]Employee, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		employees, err := fetch(r.Context(), srv.Client, srv.EmployeeRequest)
		if err != nil {
			srv.serveError(w, err, "get employees")
			return
		}

		srv.serveJSON(w, employees)
	}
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
