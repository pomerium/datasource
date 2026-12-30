package directory

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/pomerium/datasource/internal/httputil"
)

// NewHandler returns an http.Handler that serves directory users and groups.
func NewHandler(provider Provider) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		groups, users, err := provider.GetDirectory(r.Context())
		if err != nil {
			http.Error(w, fmt.Sprintf("failed to get directory data: %v", err), http.StatusInternalServerError)
			return
		}

		// don't serve null, but an empty array instead
		if groups == nil {
			groups = make([]Group, 0)
		}
		if users == nil {
			users = make([]User, 0)
		}

		err = httputil.ServeBundle(w, r, map[string]any{
			GroupRecordType: groups,
			UserRecordType:  users,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	return mux
}

func decodeBundle(r io.Reader) (groups []Group, users []User, err error) {
	bs, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read zip file: %w", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(bs), int64(len(bs)))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open zip file for reading: %w", err)
	}

	for _, file := range []struct {
		name string
		ptr  any
	}{
		{GroupRecordType + ".json", &groups},
		{UserRecordType + ".json", &users},
	} {
		fr, err := zr.Open(file.name)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open file %s: %w", file.name, err)
		}

		err = json.NewDecoder(fr).Decode(file.ptr)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to decode file %s: %w", file.name, err)
		}

		err = fr.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to close file %s: %w", file.name, err)
		}
	}
	return groups, users, nil
}
