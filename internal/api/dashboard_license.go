// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/myshra777-ai/garuda/internal/license"
)

// HandleDashboardLicense serves /api/v1/dashboard/license:
//
//	GET    the access key in use: products it unlocks, who it was issued to,
//	       when it expires. The key itself is never returned.
//	POST   {"key": "glk1..."} checks a key and stores it if it is valid now.
//	DELETE removes the stored key.
//
// Keys unlock the Garuda Teams and Garuda Harness pages of the dashboard.
// They are issued by Garuda and checked offline against the public keys
// built into this release.
func (s *Server) HandleDashboardLicense(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := time.Now()
	switch r.Method {
	case http.MethodGet:
		writeLicenseStatus(w, http.StatusOK, license.Current(now))
	case http.MethodPost:
		if cur := license.Current(now); !cur.CanChange {
			writeJSONError(w, http.StatusConflict, "the access key is set by GARUDA_LICENSE on the server; change it there", nil)
			return
		}
		var body struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil || body.Key == "" {
			writeJSONError(w, http.StatusBadRequest, "send the access key as {\"key\": \"glk1...\"}", nil)
			return
		}
		st, err := license.Activate(body.Key, now)
		if err != nil {
			status := http.StatusBadRequest
			if !isKeyError(err) {
				status = http.StatusInternalServerError
				writeJSONError(w, status, "could not save the access key on this machine", nil)
				return
			}
			writeJSONError(w, status, err.Error(), map[string]any{"license": st})
			return
		}
		writeLicenseStatus(w, http.StatusOK, st)
	case http.MethodDelete:
		if cur := license.Current(now); !cur.CanChange {
			writeJSONError(w, http.StatusConflict, "the access key is set by GARUDA_LICENSE on the server; remove it there", nil)
			return
		}
		if err := license.Remove(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "could not remove the access key", nil)
			return
		}
		writeLicenseStatus(w, http.StatusOK, license.Current(now))
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed", nil)
	}
}

func isKeyError(err error) bool {
	for _, e := range []error{license.ErrMalformed, license.ErrUnknownSigner, license.ErrSignature,
		license.ErrExpired, license.ErrNotYetValid, license.ErrNoProducts, license.ErrNoTrustedKeys} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func writeLicenseStatus(w http.ResponseWriter, code int, st license.Status) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(st)
}
