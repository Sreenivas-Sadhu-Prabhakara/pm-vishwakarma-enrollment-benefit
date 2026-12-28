package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/pm-vishwakarma-enrollment-benefit/internal/pmv"
)

// maxBodyBytes caps every request body. The interface never sends anything
// larger than one profile or one log entry.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing is fetched from anywhere else.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The register holds artisans' personal details: a stray page in another
	// tab must not be able to read it.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/artisan", s.handleFile)
	s.mux.HandleFunc("PUT /api/artisan", s.handlePutArtisan)
	s.mux.HandleFunc("DELETE /api/artisan", s.handleDeleteArtisan)
	s.mux.HandleFunc("POST /api/event", s.handleEvent)
	s.mux.HandleFunc("PUT /api/params", s.handleParams)
}

func (s *Server) today() pmv.Date {
	n := s.now()
	return pmv.NewDate(n.Year(), n.Month(), n.Day())
}

type stateResponse struct {
	Today    pmv.Date       `json:"today"`
	DataFile string         `json:"dataFile"`
	Params   pmv.Params     `json:"params"`
	Defaults pmv.Params     `json:"defaults"`
	Figures  []pmv.Figure   `json:"figures"`
	Trades   []pmv.Trade    `json:"trades"`
	Kinds    []pmv.KindInfo `json:"kinds"`
	Board    []pmv.BoardRow `json:"board"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.today(), DataFile: s.store.Path(), Defaults: pmv.DefaultParams(), Figures: pmv.Figures(),
		Trades: pmv.Trades(), Kinds: pmv.Kinds()}
	s.store.Read(func(reg *pmv.Register) {
		out.Params = reg.Params
		out.Board = reg.Board(out.Today)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	var out pmv.File
	var err error
	s.store.Read(func(reg *pmv.Register) { out, err = reg.File(r.URL.Query().Get("id"), s.today()) })
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutArtisan(w http.ResponseWriter, r *http.Request) {
	var in pmv.Profile
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pmv.Profile
	if err := s.store.Write(func(reg *pmv.Register) error {
		var err error
		saved, err = reg.PutArtisan(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteArtisan(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *pmv.Register) error { return reg.RemoveArtisan(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	var in pmv.EventInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pmv.Event
	if err := s.store.Write(func(reg *pmv.Register) error {
		var err error
		saved, err = reg.Append(in, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleParams(w http.ResponseWriter, r *http.Request) {
	var in pmv.Params
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *pmv.Register) error { reg.Params = in; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
