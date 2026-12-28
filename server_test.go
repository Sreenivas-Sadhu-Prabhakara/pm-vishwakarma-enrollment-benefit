package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/pm-vishwakarma-enrollment-benefit/internal/pmv"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(store, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}})
	srv.now = func() time.Time { return time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local) }
	return srv
}

func call(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, &buf))
	return rec
}

func TestEndToEndThroughTheAPI(t *testing.T) {
	srv := newTestServer(t)
	if rec := call(t, srv, "GET", "/", nil); rec.Code != 200 {
		t.Fatalf("GET / = %d", rec.Code)
	}
	rec := call(t, srv, "PUT", "/api/artisan", map[string]any{"name": "Test Carpenter", "trade": "carpenter", "dob": "1985-03-02",
		"handsAndTools": "yes", "selfEmployed": "yes", "engagedNow": "yes", "govtService": "no", "familyRegistered": "no",
		"incomeTaxPayer": "no", "priorLoan": "no", "docAadhaar": "yes", "docMobileLinked": "yes", "docBank": "yes", "docRationCard": "yes"})
	if rec.Code != 200 {
		t.Fatalf("PUT artisan = %d %s", rec.Code, rec.Body)
	}
	var p pmv.Profile
	_ = json.Unmarshal(rec.Body.Bytes(), &p)

	if rec := call(t, srv, "POST", "/api/event", map[string]any{"artisan": p.ID, "kind": "registered", "on": "2026-12-01"}); rec.Code != 200 {
		t.Fatalf("POST event = %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, srv, "POST", "/api/event", map[string]any{"artisan": p.ID, "kind": "registered", "on": "2026-12-02"}); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "already recorded") {
		t.Fatalf("duplicate registration = %d %s", rec.Code, rec.Body)
	}
	rec = call(t, srv, "GET", "/api/artisan?id="+p.ID, nil)
	var f pmv.File
	_ = json.Unmarshal(rec.Body.Bytes(), &f)
	if f.Pipeline.NextKind != "wait" || f.Eligibility.Verdict != pmv.VerdictNoneFound {
		t.Fatalf("%+v / %s", f.Pipeline.Next, f.Eligibility.Verdict)
	}

	rec = call(t, srv, "GET", "/api/state", nil)
	var st stateResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if len(st.Board) != 1 || len(st.Trades) != 18 || st.Params.DigitalMonthlyCap != 100 {
		t.Fatalf("state: %d rows, %d trades, cap %d", len(st.Board), len(st.Trades), st.Params.DigitalMonthlyCap)
	}
	if rec := call(t, srv, "DELETE", "/api/artisan?id="+p.ID, nil); rec.Code != 400 {
		t.Fatalf("deleted an artisan with a log: %d", rec.Code)
	}
}

func TestUnknownFieldsAndBadParamsAreRefused(t *testing.T) {
	srv := newTestServer(t)
	if rec := call(t, srv, "PUT", "/api/artisan", map[string]any{"name": "x", "aadhaar": "1234"}); rec.Code != 400 {
		t.Fatalf("an unknown field (an Aadhaar number) was accepted: %d", rec.Code)
	}
	bad := pmv.DefaultParams()
	bad.DigitalMonthlyCap = 0
	if rec := call(t, srv, "PUT", "/api/params", bad); rec.Code != 400 {
		t.Fatalf("a zero monthly cap was accepted: %d", rec.Code)
	}
	good := pmv.DefaultParams()
	good.StipendPerDayPaise = 600_00
	if rec := call(t, srv, "PUT", "/api/params", good); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"stipendPerDayPaise":60000`) {
		t.Fatalf("params = %d %s", rec.Code, rec.Body)
	}
}

// Review: the Scheme figures form filled its inputs as "15,000.00" and its own
// reader refuses commas, so no figure could be saved without retyping every
// money field. The inputs must be filled without grouping.
func TestFiguresFormIsFilledWithoutCommas(t *testing.T) {
	js, err := webFiles.ReadFile("web/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `inp.value = figureValue(fig, state.params).replace(/,/g, "")`) {
		t.Fatal("the figures inputs are filled with grouped rupees that readFigure refuses")
	}
}
