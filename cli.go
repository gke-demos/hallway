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
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/gke-demos/hallway/core"
)

type cliOptions struct {
	refresh      bool
	codeOverride string
}

// runCLI parses and executes a single one-shot subcommand, writing JSON to out
// and flag usage to errOut. Returning nil on flag.ErrHelp lets `-h` exit 0.
func runCLI(ctx context.Context, svc *core.Service, args []string, out, errOut io.Writer, opts cliOptions) error {
	if len(args) == 0 {
		return fmt.Errorf("missing subcommand (expected: find, speaker, search, events, refresh)")
	}
	if errOut == nil {
		errOut = io.Discard
	}
	sub, rest := args[0], args[1:]

	writeJSON := func(v any) error {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}

	applyCodeOverride := func(evFlag string) (string, error) {
		target := evFlag
		if target == "" {
			target = svc.Default
		}
		if opts.codeOverride == "" {
			return target, nil
		}
		if evFlag != "" && evFlag != svc.Default {
			return "", fmt.Errorf("-sessionize-code applies to the default event (%s), not -event %s", svc.Default, evFlag)
		}
		ev, err := core.LookupEvent(target)
		if err != nil {
			return "", err
		}
		ev.SessionizeCode = opts.codeOverride
		if err := core.RegisterEvent(ev); err != nil {
			return "", err
		}
		return target, nil
	}

	newFS := func(name string) *flag.FlagSet {
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		fs.SetOutput(errOut)
		return fs
	}

	switch sub {
	case "find":
		fs := newFS("find")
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
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("find takes no positional arguments (use flags like -company, -speaker, -day, -room, -track)")
		}
		target, err := applyCodeOverride(*ev)
		if err != nil {
			return err
		}
		if opts.refresh {
			if _, err := svc.Store.Refresh(ctx, target); err != nil {
				log.Printf("WARNING: %v", err)
			}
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
		fs := newFS("speaker")
		var (
			name      = fs.String("name", "", "speaker name (fuzzy)")
			threshold = fs.Float64("threshold", 0, "minimum similarity 0..1")
			ev        = fs.String("event", "", "event slug (defaults to -event)")
		)
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		targetName := strings.TrimSpace(*name)
		if targetName != "" && fs.NArg() > 0 {
			return fmt.Errorf("speaker: pass either -name or a positional name, not both")
		}
		if targetName == "" && fs.NArg() > 0 {
			targetName = strings.Join(fs.Args(), " ")
		}
		if targetName == "" {
			return fmt.Errorf("speaker requires -name or a positional speaker name")
		}
		target, err := applyCodeOverride(*ev)
		if err != nil {
			return err
		}
		if opts.refresh {
			if _, err := svc.Store.Refresh(ctx, target); err != nil {
				log.Printf("WARNING: %v", err)
			}
		}
		res, err := svc.GetSpeaker(ctx, core.GetSpeakerInput{
			Name:      targetName,
			Threshold: *threshold,
			Event:     *ev,
		})
		if err != nil {
			return err
		}
		return writeJSON(res)

	case "search":
		fs := newFS("search")
		var (
			query = fs.String("query", "", "free-text topic query")
			k     = fs.Int("k", 10, "number of results")
			ev    = fs.String("event", "", "event slug (defaults to -event)")
		)
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		q := strings.TrimSpace(*query)
		if q != "" && fs.NArg() > 0 {
			return fmt.Errorf("search: pass either -query or a positional query, not both")
		}
		if q == "" && fs.NArg() > 0 {
			q = strings.Join(fs.Args(), " ")
		}
		if q == "" {
			return fmt.Errorf("search requires -query or a positional query")
		}
		target, err := applyCodeOverride(*ev)
		if err != nil {
			return err
		}
		if opts.refresh {
			if _, err := svc.Store.Refresh(ctx, target); err != nil {
				log.Printf("WARNING: %v", err)
			}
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
		fs := newFS("events")
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("events takes no positional arguments")
		}
		if opts.refresh || opts.codeOverride != "" {
			return fmt.Errorf("-refresh/-sessionize-code cannot be used with events; run 'refresh -event <slug>' instead")
		}
		return writeJSON(svc.ListEvents(ctx))

	case "refresh":
		fs := newFS("refresh")
		ev := fs.String("event", "", "event slug (defaults to -event)")
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("refresh takes no positional arguments (use -event <slug>)")
		}
		if _, err := applyCodeOverride(*ev); err != nil {
			return err
		}
		// RefreshData performs the single fetch directly (never pre-refresh).
		res, err := svc.RefreshData(ctx, core.RefreshDataInput{Event: *ev})
		if err != nil {
			return err
		}
		return writeJSON(res)

	default:
		return fmt.Errorf("unknown subcommand %q (expected: find, speaker, search, events, refresh)", sub)
	}
}
