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
	"os"
	"path/filepath"
	"testing"

	"github.com/gke-demos/hallway/core"
)

func TestRunCLI(t *testing.T) {
	dir := t.TempDir()
	all := `{"sessions":[{"id":"101","title":"eBPF Mesh Deep Dive","description":"Networking.","startsAt":"2027-03-16T10:00:00","endsAt":"2027-03-16T10:35:00","speakers":["s1"],"categoryItems":[1],"roomId":1,"status":"Accepted"}],"rooms":[{"id":1,"name":"Hall B"}],"categories":[{"title":"Track","items":[{"id":1,"name":"Networking"}]}]}`
	spk := `[{"id":"s1","fullName":"Tim Hockin","tagLine":"Google","questionAnswers":[{"question":"Company","answer":"Google"}]}]`
	if err := os.WriteFile(filepath.Join(dir, "kubecon-eu-2027-all.json"), []byte(all), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kubecon-eu-2027-speakers.json"), []byte(spk), 0o644); err != nil {
		t.Fatal(err)
	}

	store := core.NewStore(core.StoreConfig{Dir: dir, Primary: "kubecon-eu-2027"})
	svc := &core.Service{Store: store, Default: "kubecon-eu-2027"}
	ctx := context.Background()

	var buf bytes.Buffer
	if err := runCLI(ctx, svc, []string{"events"}, &buf); err != nil {
		t.Fatalf("events: %v", err)
	}
	var evOut core.ListEventsOutput
	if err := json.Unmarshal(buf.Bytes(), &evOut); err != nil || evOut.Count < 3 {
		t.Fatalf("events output invalid: err=%v out=%s", err, buf.String())
	}

	buf.Reset()
	if err := runCLI(ctx, svc, []string{"find", "-company", "Google"}, &buf); err != nil {
		t.Fatalf("find: %v", err)
	}
	var findOut core.FindSessionsOutput
	if err := json.Unmarshal(buf.Bytes(), &findOut); err != nil || findOut.Count != 1 {
		t.Fatalf("find output invalid: err=%v out=%s", err, buf.String())
	}

	buf.Reset()
	if err := runCLI(ctx, svc, []string{"speaker", "Tim Hokin"}, &buf); err != nil {
		t.Fatalf("speaker: %v", err)
	}
	var spOut core.GetSpeakerOutput
	if err := json.Unmarshal(buf.Bytes(), &spOut); err != nil || spOut.Count != 1 {
		t.Fatalf("speaker output invalid: err=%v out=%s", err, buf.String())
	}

	buf.Reset()
	if err := runCLI(ctx, svc, []string{"search", "eBPF"}, &buf); err != nil {
		t.Fatalf("search: %v", err)
	}
	var srOut core.SearchSessionsOutput
	if err := json.Unmarshal(buf.Bytes(), &srOut); err != nil || srOut.Count != 1 {
		t.Fatalf("search output invalid: err=%v out=%s", err, buf.String())
	}

	if err := runCLI(ctx, svc, []string{"bogus"}, &buf); err == nil {
		t.Fatal("expected error for unknown subcommand")
	}
}
