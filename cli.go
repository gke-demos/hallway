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
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gke-demos/hallway/core"
)

// runCLI executes a single one-shot subcommand and writes JSON to out.
func runCLI(ctx context.Context, svc *core.Service, args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("missing subcommand (expected: find, speaker, search, events, refresh)")
	}
	sub, rest := args[0], args[1:]

	writeJSON := func(v any) error {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}

	switch sub {
	case "find":
		fs := flag.NewFlagSet("find", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var (
			company = fs.String("company", "", "company substring filter")
			speaker = fs.String("speaker", "", "speaker name (fuzzy)")
			day     = fs.String("day", "", "date prefix, e.g. 2027-03-16")
			room    = fs.String("room", "", "room substring")
			track   = fs.String("track", "", "track/category substring")
			incSvc  = fs.Bool("include-service", false, "include breaks/registration")
			limit   = fs.Int("limit", 0, "max sessions to return (0 = all)")
			ev      = fs.String("event", "", "event slug (defaults to -event)")
		)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		res, err := svc.FindSessions(ctx, core.FindSessionsInput{
			SessionFilter: core.SessionFilter{
				Company:        *company,
				Speaker:        *speaker,
				Day:            *day,
				Room:           *room,
				Track:          *track,
				IncludeService: *incSvc,
				Limit:          *limit,
			},
			Event: *ev,
		})
		if err != nil {
			return err
		}
		return writeJSON(res)

	case "speaker":
		fs := flag.NewFlagSet("speaker", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var (
			name      = fs.String("name", "", "speaker name (fuzzy)")
			threshold = fs.Float64("threshold", 0, "minimum similarity 0..1")
			ev        = fs.String("event", "", "event slug (defaults to -event)")
		)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		target := strings.TrimSpace(*name)
		if target == "" && fs.NArg() > 0 {
			target = strings.Join(fs.Args(), " ")
		}
		if target == "" {
			return fmt.Errorf("speaker requires -name or a positional speaker name")
		}
		res, err := svc.GetSpeaker(ctx, core.GetSpeakerInput{
			Name:      target,
			Threshold: *threshold,
			Event:     *ev,
		})
		if err != nil {
			return err
		}
		return writeJSON(res)

	case "search":
		fs := flag.NewFlagSet("search", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var (
			query = fs.String("query", "", "free-text topic query")
			k     = fs.Int("k", 10, "number of results")
			ev    = fs.String("event", "", "event slug (defaults to -event)")
		)
		if err := fs.Parse(rest); err != nil {
			return err
		}
		q := strings.TrimSpace(*query)
		if q == "" && fs.NArg() > 0 {
			q = strings.Join(fs.Args(), " ")
		}
		if q == "" {
			return fmt.Errorf("search requires -query or a positional query")
		}
		res, err := svc.SearchSessions(ctx, core.SearchSessionsInput{
			Query: q,
			K:     *k,
			Event: *ev,
		})
		if err != nil {
			return err
		}
		return writeJSON(res)

	case "events":
		return writeJSON(svc.ListEvents(ctx))

	case "refresh":
		fs := flag.NewFlagSet("refresh", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		ev := fs.String("event", "", "event slug (defaults to -event)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		res, err := svc.RefreshData(ctx, core.RefreshDataInput{Event: *ev})
		if err != nil {
			return err
		}
		return writeJSON(res)

	default:
		return fmt.Errorf("unknown subcommand %q (expected: find, speaker, search, events, refresh)", sub)
	}
}
