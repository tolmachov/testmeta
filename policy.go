// Package testmeta checks Go test metadata without executing tests.
package testmeta

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Policy controls presence checks on leaf tests. Invalid attributes always fail.
type Policy struct {
	Required    []string `yaml:"required"`
	Recommended []string `yaml:"recommended"`
}

func DefaultPolicy() Policy {
	return Policy{
		Required:    []string{"feature", "title", "category"},
		Recommended: []string{"story", "severity", "layer", "type"},
	}
}

func ReadPolicy(r io.Reader) (Policy, error) {
	// Preserve null entries: decoding directly into []string drops them.
	var lists map[any][]*string
	d := yaml.NewDecoder(r)
	if err := d.Decode(&lists); err != nil {
		return Policy{}, fmt.Errorf("read policy: %w", err)
	}
	if lists == nil {
		return Policy{}, errors.New("expected a policy mapping")
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Policy{}, errors.New("expected one YAML document")
	}
	p := DefaultPolicy()
	for field, list := range lists {
		name, ok := field.(string)
		if !ok {
			return Policy{}, errors.New("expected a string policy field name")
		}
		if list == nil {
			return Policy{}, fmt.Errorf("%s must be a list", name)
		}
		attrs := make([]string, len(list))
		for i, key := range list {
			if key == nil {
				return Policy{}, fmt.Errorf("%s[%d] must be an attribute name", name, i)
			}
			attrs[i] = *key
		}
		switch name {
		case "required":
			p.Required = attrs
		case "recommended":
			p.Recommended = attrs
		default:
			return Policy{}, fmt.Errorf("unknown policy field %q", name)
		}
	}
	if err := p.Validate(); err != nil {
		return Policy{}, err
	}
	return p, nil
}

func (p Policy) Validate() error {
	seen := map[string]bool{}
	for _, k := range slices.Concat(p.Required, p.Recommended) {
		if _, ok := attributes[k]; !ok {
			return fmt.Errorf("unknown policy attribute %q", k)
		}
		if seen[k] {
			return fmt.Errorf("repeated policy attribute %q", k)
		}
		seen[k] = true
	}
	return nil
}
