package directory

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/pomerium/datasource/internal/httputil"
)

// NewHandler returns an http.Handler that serves directory users and groups.
func NewHandler(provider Provider) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		err := serve(r.Context(), provider, w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	return mux
}

func serve(ctx context.Context, provider Provider, w http.ResponseWriter, r *http.Request) error {
	groups, users, err := provider.GetDirectory(ctx)
	if err != nil {
		return fmt.Errorf("failed to get directory data: %w", err)
	}

	// don't serve null, but an empty array instead
	if groups == nil {
		groups = make([]Group, 0)
	}
	if users == nil {
		users = make([]User, 0)
	}

	return httputil.ServeBundle(w, r, map[string]any{
		GroupRecordType: groups,
		UserRecordType:  users,
	})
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
