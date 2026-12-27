package allure

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

type event struct {
	Time                    time.Time
	Action, Package, Test   string
	Key, Value              string
	Elapsed                 *float64
	Output, OutputType      string
	ImportPath, FailedBuild string
}

type run struct {
	active map[string]*scenario
	pkg    *scenario
	failed bool
}

// Slashes may be part of a subtest name. A sibling paused in t.Parallel
// cannot register subtests until it resumes.
func (r *run) start(e event) error {
	if r.active[e.Test] != nil {
		return fmt.Errorf("duplicate run for %s", e.Test)
	}
	name := e.Test
	var parent *scenario
	for path := name; ; {
		i := strings.LastIndexByte(path, '/')
		if i < 0 {
			break
		}
		path = path[:i]
		if candidate := r.active[path]; candidate != nil && !candidate.paused {
			parent = candidate
			name = name[i+1:]
			break
		}
	}
	r.active[e.Test] = newScenario(e.Time, parent, name)
	return nil
}

// Limit retained diagnostics per active test. Passing test output is discarded.
func (s *scenario) log(e event) {
	if e.OutputType == "frame" {
		return
	}
	if e.OutputType == "error" {
		s.ownError = true
	}
	if strings.HasPrefix(e.Output, "panic: ") || strings.HasPrefix(e.Output, "fatal error: ") {
		s.panicMessage, _, _ = strings.Cut(e.Output, "\n")
	}
	const limit = 64 << 10
	if n := limit - s.output.Len(); n > 0 {
		s.output.WriteString(e.Output[:min(n, len(e.Output))])
		if len(e.Output) > n {
			s.output.WriteString("\n[output truncated]")
		}
	}
}

func (r *run) completeTest(s *scenario, e event) *Result {
	delete(r.active, e.Test)
	if e.Action == "fail" {
		r.failed = true
		// test2json can close the leaf before emitting its panic on the
		// enclosing group. Keep the stack with the original failure.
		if child := s.failedChild; child != nil && !s.ownError {
			if s.panicMessage != "" {
				child.Status = "broken"
				child.Details.Message = s.panicMessage
				child.Details.Trace = strings.TrimSpace(child.Details.Trace + "\n" + s.output.String())
			}
			if s.parent != nil {
				s.parent.failedChild = child
			}
			return nil
		}
	} else if s.group {
		return nil
	}
	status := map[string]string{"pass": "passed", "skip": "skipped", "fail": "failed"}[e.Action]
	result := s.result(e.Package, e.Test, status, e)
	if e.Action == "fail" && s.parent != nil {
		s.parent.failedChild = result
	}
	return result
}

func (r *run) finish(e event) []*Result {
	var results []*Result
	if e.Action == "fail" {
		e.Elapsed = nil
		for name, s := range r.active {
			if !s.group {
				s.log(event{Output: "\nTest interrupted by package failure\n" + r.pkg.output.String()})
				results = append(results, s.result(e.Package, name, "broken", e))
			}
		}
		if !r.failed && len(results) == 0 {
			results = append(results, r.pkg.result(e.Package, "[package]", "broken", e))
		}
	}
	return results
}

// Convert consumes one complete go test -json stream. A failed test is a
// reportable result. Incomplete input is an error, even after some passes.
func Convert(in io.Reader) ([]*Result, error) {
	dec := json.NewDecoder(in)
	packages := map[string]*run{}
	builds := map[string]*scenario{}
	var results []*Result
	for i := 1; ; i++ {
		var e event
		err := dec.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("event %d: %w", i, err)
		}
		switch e.Action {
		case "build-output", "build-fail":
			if e.ImportPath == "" {
				return nil, fmt.Errorf("event %d: missing ImportPath", i)
			}
			if builds[e.ImportPath] == nil {
				builds[e.ImportPath] = newScenario(e.Time, nil, "Build "+e.ImportPath)
			}
			builds[e.ImportPath].log(e)
			if e.Action == "build-fail" {
				builds[e.ImportPath].ownError = true
			}
			continue
		}
		if e.Package == "" || e.Action == "" {
			return nil, fmt.Errorf("event %d: missing Package or Action", i)
		}
		r := packages[e.Package]
		if e.Action == "start" {
			if r != nil {
				return nil, fmt.Errorf("duplicate start for %s", e.Package)
			}
			packages[e.Package] = &run{active: map[string]*scenario{}, pkg: newScenario(e.Time, nil, "Package "+e.Package)}
			continue
		}
		if r == nil {
			return nil, fmt.Errorf("event %d: no package start for %s", i, e.Package)
		}
		if e.Action == "run" {
			if e.Test == "" {
				return nil, fmt.Errorf("event %d: missing Test", i)
			}
			if err := r.start(e); err != nil {
				return nil, err
			}
			continue
		}
		s := r.active[e.Test]
		if e.Test == "" {
			s = r.pkg
		}
		if s == nil {
			return nil, fmt.Errorf("event %d: no run for %s", i, e.Test)
		}
		switch e.Action {
		case "output":
			s.log(e)
		case "attr":
			s.attribute(e.Key, e.Value)
		case "pause", "cont":
			s.paused = e.Action == "pause"
		case "bench":
		case "pass", "skip", "fail":
			if e.Test == "" {
				if len(r.active) > 0 && e.Action != "fail" {
					return nil, fmt.Errorf("unfinished tests in %s", e.Package)
				}
				if build := builds[e.FailedBuild]; build != nil {
					r.pkg = build
					build.ownError = false
				}
				results = append(results, r.finish(e)...)
				delete(packages, e.Package)
				continue
			}
			if result := r.completeTest(s, e); result != nil {
				results = append(results, result)
			}
		default:
			return nil, fmt.Errorf("event %d: unknown action %q", i, e.Action)
		}
	}
	for pkg := range packages {
		return nil, fmt.Errorf("incomplete event stream for %s", pkg)
	}
	for path, b := range builds {
		if b.ownError {
			results = append(results, b.result(path, "[build]", "broken", event{}))
		}
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no test results in input")
	}
	return results, nil
}
