// Package allure converts go test -json events to Allure test results.
package allure

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/tolmachov/testmeta"
)

type Label struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Details struct {
	Message string `json:"message"`
	Trace   string `json:"trace,omitempty"`
}

type Result struct {
	Description string   `json:"description,omitempty"`
	UUID        string   `json:"uuid"`
	HistoryID   string   `json:"historyId"`
	TestCaseID  string   `json:"testCaseId"`
	Name        string   `json:"name"`
	FullName    string   `json:"fullName"`
	Status      string   `json:"status"`
	Details     *Details `json:"statusDetails,omitempty"`
	Start       int64    `json:"start,omitempty"`
	Stop        int64    `json:"stop,omitempty"`
	Labels      []Label  `json:"labels"`
}

type scenario struct {
	start           time.Time
	parent          *scenario
	group, ownError bool
	paused          bool
	failedChild     *Result
	panicMessage    string
	attrs           map[string]string
	tags            []string
	title           string
	output          strings.Builder
}

func newScenario(start time.Time, parent *scenario, name string) *scenario {
	s := &scenario{start: start, parent: parent, attrs: map[string]string{}, title: name}
	if parent != nil {
		parent.group = true
		maps.Copy(s.attrs, parent.attrs)
		s.tags = slices.Clone(parent.tags)
		category, title := testmeta.SplitName(strings.ReplaceAll(name, "_", " "))
		if category != "" {
			s.attrs["category"] = category
		}
		s.title = title
	}
	return s
}

func (s *scenario) attribute(key, value string) {
	switch key {
	case "title":
		s.title = value
	case "tag":
		if !slices.Contains(s.tags, value) {
			s.tags = append(s.tags, value)
		}
	case "given", "when", "then", "epic", "feature", "story", "severity", "category", "layer", "type", "invariant", "issue":
		s.attrs[key] = value
	}
}

func (s *scenario) result(pkg, test, status string, end event) *Result {
	full := pkg + "." + test
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(full)))
	var uuid [16]byte
	rand.Read(uuid[:])
	uuid[6] = uuid[6]&0x0f | 0x40
	uuid[8] = uuid[8]&0x3f | 0x80
	r := &Result{
		UUID:      fmt.Sprintf("%x-%x-%x-%x-%x", uuid[:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:]),
		HistoryID: id, TestCaseID: id, FullName: full, Name: s.title, Status: status,
	}
	// Preserve intermediate group names, e.g. Charge › pool › insufficient funds.
	for p := s.parent; p != nil && p.parent != nil; p = p.parent {
		r.Name = p.title + " › " + r.Name
	}
	if !end.Time.IsZero() {
		r.Stop = end.Time.UnixMilli()
		r.Start = r.Stop
		if end.Elapsed != nil {
			r.Start = end.Time.Add(-time.Duration(*end.Elapsed * float64(time.Second))).UnixMilli()
		} else if !s.start.IsZero() {
			r.Start = s.start.UnixMilli()
		}
	}
	if status != "passed" {
		trace := strings.TrimSpace(s.output.String())
		msg, _, _ := strings.Cut(trace, "\n")
		if s.panicMessage != "" {
			r.Status = "broken"
			msg = s.panicMessage
		}
		if msg == "" {
			msg = status
		}
		r.Details = &Details{Message: msg, Trace: trace}
	}
	add := func(name, value string) {
		if value != "" {
			r.Labels = append(r.Labels, Label{name, value})
		}
	}
	add("language", "go")
	add("framework", "testing")
	add("package", pkg)
	// These are expectations, not measured execution steps.
	var description []string
	for _, part := range []string{"Given", "When", "Then"} {
		if text := s.attrs[strings.ToLower(part)]; text != "" {
			description = append(description, "**"+part+"** "+text)
		}
	}
	r.Description = strings.Join(description, "\n\n")
	for _, key := range slices.Sorted(maps.Keys(s.attrs)) {
		switch key {
		case "given", "when", "then":
			continue
		}
		add(key, s.attrs[key])
	}
	for _, tag := range s.tags {
		add("tag", tag)
	}
	return r
}
