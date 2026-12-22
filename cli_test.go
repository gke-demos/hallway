// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gke-demos/hallway/core"
)

const testAllJSON = `{"sessions":[` +
	`{"id":"101","title":"eBPF Mesh Deep Dive","description":"Networking.","startsAt":"2027-03-16T10:00:00","endsAt":"2027-03-16T10:35:00","speakers":["s1"],"categoryItems":[1],"roomId":1,"status":"Accepted"},` +
	`{"id":"102","title":"eBPF Security Guardrails","description":"Kernel.","startsAt":"2027-03-17T11:00:00","endsAt":"2027-03-17T11:35:00","speakers":["s2"],"categoryItems":[2],"roomId":2,"status":"Accepted"}` +
	`],"rooms":[{"id":1,"name":"Hall B"},{"id":2,"name":"Hall C"}],"categories":[{"title":"Track","items":[{"id":1,"name":"Networking"},{"id":2,"name":"Security"}]}]}`

const testSpkJSON = `[` +
	`{"id":"s1","fullName":"Tim Hockin","tagLine":"Google","questionAnswers":[{"question":"Company","answer":"Google"}]},` +
	`{"id":"s2","fullName":"Ada Lovelace","tagLine":"Other","questionAnswers":[{"question":"Company","answer":"OtherCo"}]}` +
	`]`

func newFakeServer(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/view/All"):
			if hits != nil {
				hits.Add(1)
			}
			_, _ = w.Write([]byte(testAllJSON))
		case strings.HasSuffix(r.URL.Path, "/view/Speakers"):
			_, _ = w.Write([]byte(testSpkJSON))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResolvePrimaryPaths(t *testing.T) {
	cases := []struct {
		name              string
		dataDir, all, spk string
		set               map[string]bool
		wantAll, wantSpk  string
	}{
		{
			name: "no flags set keeps CWD defaults",
			dataDir: ".", all: "all.json", spk: "speakers.json",
			set:     map[string]bool{},
			wantAll: "all.json", wantSpk: "speakers.json",
		},
		{
			name: "data-dir only uses slug-prefixed files",
			dataDir: "/tmp/d", all: "all.json", spk: "speakers.json",
			set:     map[string]bool{"data-dir": true},
			wantAll: "/tmp/d/kubecon-eu-2027-all.json", wantSpk: "/tmp/d/kubecon-eu-2027-speakers.json",
		},
		{
			name: "data-dir plus only -all keeps speakers inside data-dir",
			dataDir: "/tmp/d", all: "/tmp/custom-all.json", spk: "speakers.json",
			set:     map[string]bool{"data-dir": true, "all": true},
			wantAll: "/tmp/custom-all.json", wantSpk: "/tmp/d/kubecon-eu-2027-speakers.json",
		},
		{
			name: "data-dir plus only -speakers keeps all inside data-dir",
			dataDir: "/tmp/d", all: "all.json", spk: "/tmp/custom-spk.json",
			set:     map[string]bool{"data-dir": true, "speakers": true},
			wantAll: "/tmp/d/kubecon-eu-2027-all.json", wantSpk: "/tmp/custom-spk.json",
		},
		{
			name: "both explicit override data-dir",
			dataDir: "/tmp/d", all: "/a.json", spk: "/s.json",
			set:     map[string]bool{"data-dir": true, "all": true, "speakers": true},
			wantAll: "/a.json", wantSpk: "/s.json",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotAll, gotSpk := resolvePrimaryPaths(tc.dataDir, "kubecon-eu-2027", tc.all, tc.spk, tc.set)
			if gotAll != tc.wantAll || gotSpk != tc.wantSpk {
				t.Errorf("got (%q, %q), want (%q, %q)", gotAll, gotSpk, tc.wantAll, tc.wantSpk)
			}
		})
	}
}

func TestRunCLIQueriesAndValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubecon-eu-2027-all.json"), []byte(testAllJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kubecon-eu-2027-speakers.json"), []byte(testSpkJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	store := core.NewStore(core.StoreConfig{Dir: dir, Primary: "kubecon-eu-2027"})
	svc := &core.Service{Store: store, Default: "kubecon-eu-2027"}
	ctx := context.Background()

	var out, errOut bytes.Buffer

	// events
	if err := runCLI(ctx, svc, []string{"events"}, &out, &errOut, cliOptions{}); err != nil {
		t.Fatalf("events: %v", err)
	}
	var evOut core.ListEventsOutput
	if err := json.Unmarshal(out.Bytes(), &evOut); err != nil || evOut.Count < 3 {
		t.Fatalf("events output invalid: err=%v out=%s", err, out.String())
	}

	// find with multiple filters
	out.Reset()
	if err := runCLI(ctx, svc, []string{"find", "-company", "Google", "-day", "2027-03-16", "-track", "Networking", "-room", "Hall B"}, &out, &errOut, cliOptions{}); err != nil {
		t.Fatalf("find: %v", err)
	}
	var findOut core.FindSessionsOutput
	if err := json.Unmarshal(out.Bytes(), &findOut); err != nil || findOut.Count != 1 {
		t.Fatalf("find output invalid: err=%v out=%s", err, out.String())
	}

	// speaker positional and -name
	for _, args := range [][]string{{"speaker", "Tim", "Hokin"}, {"speaker", "-name", "Tim Hokin", "-threshold", "0.5"}} {
		out.Reset()
		if err := runCLI(ctx, svc, args, &out, &errOut, cliOptions{}); err != nil {
			t.Fatalf("speaker %v: %v", args, err)
		}
		var spOut core.GetSpeakerOutput
		if err := json.Unmarshal(out.Bytes(), &spOut); err != nil || spOut.Count != 1 || spOut.Matches[0].Name != "Tim Hockin" {
			t.Fatalf("speaker %v output invalid: err=%v out=%s", args, err, out.String())
		}
	}

	// search with -k
	out.Reset()
	if err := runCLI(ctx, svc, []string{"search", "-k", "1", "eBPF"}, &out, &errOut, cliOptions{}); err != nil {
		t.Fatalf("search: %v", err)
	}
	var srOut core.SearchSessionsOutput
	if err := json.Unmarshal(out.Bytes(), &srOut); err != nil || srOut.Count != 1 {
		t.Fatalf("search output invalid: err=%v out=%s", err, out.String())
	}

	// -h prints usage to errOut and returns nil
	for _, sub := range []string{"find", "speaker", "search", "events", "refresh"} {
		out.Reset()
		errOut.Reset()
		if err := runCLI(ctx, svc, []string{sub, "-h"}, &out, &errOut, cliOptions{}); err != nil {
			t.Errorf("%s -h returned error: %v", sub, err)
		}
		if errOut.Len() == 0 {
			t.Errorf("%s -h wrote no usage output to errOut", sub)
		}
	}

	// negative cases
	bad := []struct {
		name string
		args []string
		opts cliOptions
	}{
		{"empty args", nil, cliOptions{}},
		{"unknown subcommand", []string{"bogus"}, cliOptions{}},
		{"events extra arg", []string{"events", "extra"}, cliOptions{}},
		{"events bad flag", []string{"events", "-bogus"}, cliOptions{}},
		{"events with -refresh", []string{"events"}, cliOptions{refresh: true}},
		{"find positional arg", []string{"find", "Google"}, cliOptions{}},
		{"find bad flag", []string{"find", "-bogus"}, cliOptions{}},
		{"speaker missing name", []string{"speaker"}, cliOptions{}},
		{"speaker flag and positional", []string{"speaker", "-name", "Tim", "Hockin"}, cliOptions{}},
		{"search missing query", []string{"search"}, cliOptions{}},
		{"search flag and positional", []string{"search", "-query", "eBPF", "mesh"}, cliOptions{}},
		{"refresh positional arg", []string{"refresh", "kubecon-eu-2027"}, cliOptions{}},
		{"code override with other event", []string{"find", "-event", "kubecon-eu-2027-colo"}, cliOptions{refresh: true, codeOverride: "abc"}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			out.Reset()
			errOut.Reset()
			if err := runCLI(ctx, svc, tc.args, &out, &errOut, tc.opts); err == nil {
				t.Errorf("expected error for %s (args=%v opts=%+v)", tc.name, tc.args, tc.opts)
			}
		})
	}
}

func TestRunCLIRefreshBehavior(t *testing.T) {
	var hits atomic.Int32
	srv := newFakeServer(t, &hits)
	ctx := context.Background()

	// Refresh into a non-existent nested directory creates it, writes files, and fetches only once even with -refresh.
	dir := filepath.Join(t.TempDir(), "nested", "data")
	store := core.NewStore(core.StoreConfig{
		Dir:           dir,
		SessionizeURL: srv.URL,
		Primary:       "kubecon-eu-2027",
		RequireWrite:  true,
	})
	svc := &core.Service{Store: store, Default: "kubecon-eu-2027"}

	var out, errOut bytes.Buffer
	if err := runCLI(ctx, svc, []string{"refresh"}, &out, &errOut, cliOptions{refresh: true}); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("All fetch count = %d, want 1 (no double fetch)", got)
	}
	var refOut core.RefreshDataOutput
	if err := json.Unmarshal(out.Bytes(), &refOut); err != nil || !refOut.Changed || refOut.Sessions != 2 {
		t.Fatalf("refresh output invalid: err=%v out=%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "kubecon-eu-2027-all.json")); err != nil {
		t.Errorf("expected persisted all.json: %v", err)
	}

	// Invalid command with -refresh must NOT hit the network.
	hits.Store(0)
	if err := runCLI(ctx, svc, []string{"find", "bad-positional"}, &out, &errOut, cliOptions{refresh: true}); err == nil {
		t.Fatal("expected error for bad positional arg")
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("All fetch count on invalid command = %d, want 0", got)
	}

	// -refresh + find -event kubecon-eu-2027-colo refreshes the subcommand event, not the default.
	hits.Store(0)
	out.Reset()
	if err := runCLI(ctx, svc, []string{"find", "-event", "kubecon-eu-2027-colo", "-company", "Google"}, &out, &errOut, cliOptions{refresh: true}); err != nil {
		t.Fatalf("find -event colo: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("All fetch count for colo refresh = %d, want 1", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "kubecon-eu-2027-colo-all.json")); err != nil {
		t.Errorf("expected colo all.json to be written: %v", err)
	}

	// One-shot refresh with RequireWrite returns an error when the destination cannot be written.
	roParent := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(roParent, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	badStore := core.NewStore(core.StoreConfig{
		Dir:           filepath.Join(roParent, "sub"),
		SessionizeURL: srv.URL,
		Primary:       "kubecon-eu-2027",
		RequireWrite:  true,
	})
	badSvc := &core.Service{Store: badStore, Default: "kubecon-eu-2027"}
	if err := runCLI(ctx, badSvc, []string{"refresh"}, &out, &errOut, cliOptions{}); err == nil {
		t.Fatal("expected refresh error when RequireWrite directory cannot be created")
	}
}
