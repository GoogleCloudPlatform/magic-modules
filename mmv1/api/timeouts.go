// Copyright 2024 Google Inc.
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

package api

import "fmt"

// Default timeout for all operation types is 20, the Terraform default
// (https://www.terraform.io/plugin/sdkv2/resources/retries-and-customizable-timeouts)
// minutes. This can be overridden for each resource.
const DEFAULT_INSERT_TIMEOUT_MINUTES = 20
const DEFAULT_UPDATE_TIMEOUT_MINUTES = 20
const DEFAULT_DELETE_TIMEOUT_MINUTES = 20

// Provides timeout information for the different operation types
type Timeouts struct {
	InsertMinutes int `yaml:"insert_minutes,omitempty"`
	UpdateMinutes int `yaml:"update_minutes,omitempty"`
	DeleteMinutes int `yaml:"delete_minutes,omitempty"`
}

func NewTimeouts() *Timeouts {
	return &Timeouts{
		InsertMinutes: DEFAULT_INSERT_TIMEOUT_MINUTES,
		UpdateMinutes: DEFAULT_UPDATE_TIMEOUT_MINUTES,
		DeleteMinutes: DEFAULT_DELETE_TIMEOUT_MINUTES,
	}
}

func defaultTimeouts(hasUpdate bool) *Timeouts {
	if !hasUpdate {
		return &Timeouts{
			InsertMinutes: DEFAULT_INSERT_TIMEOUT_MINUTES,
			DeleteMinutes: DEFAULT_DELETE_TIMEOUT_MINUTES,
		}
	}
	return NewTimeouts()
}

// Validate checks that when a timeouts block is specified, every timeout key
// emitted for the resource (insert_minutes, delete_minutes, and update_minutes
// when updatable) is positive, and that update_minutes is not set on resources
// without update support.
func (t *Timeouts) Validate(rName, fieldPath string, hasUpdate bool) (es []error) {
	if t == nil {
		return nil
	}
	if t.InsertMinutes <= 0 {
		es = append(es, fmt.Errorf("%s.insert_minutes must be > 0 (got %d) in resource %s", fieldPath, t.InsertMinutes, rName))
	}
	if hasUpdate {
		if t.UpdateMinutes <= 0 {
			es = append(es, fmt.Errorf("%s.update_minutes must be > 0 (got %d) in resource %s", fieldPath, t.UpdateMinutes, rName))
		}
	} else if t.UpdateMinutes != 0 {
		es = append(es, fmt.Errorf("%s.update_minutes must not be set on immutable resource %s (got %d)", fieldPath, rName, t.UpdateMinutes))
	}
	if t.DeleteMinutes <= 0 {
		es = append(es, fmt.Errorf("%s.delete_minutes must be > 0 (got %d) in resource %s", fieldPath, t.DeleteMinutes, rName))
	}
	return es
}

// IsZero enables the omitempty tag on the parent Resource struct.
// If Timeouts matches the default values, it is considered zero and omitted entirely.
func (t *Timeouts) IsZero() bool {
	if t == nil {
		return true
	}
	return *t == *defaultTimeouts(true) || *t == *defaultTimeouts(false)
}

// MarshalYAML implements a custom marshaller for the Timeouts struct.
func (t *Timeouts) MarshalYAML() (interface{}, error) {
	// Use a type alias to prevent infinite recursion.
	type Alias Timeouts

	// TEMP: Retain legacy behavior where we only strip the block if
	// ALL values are default. If any value differs, we write the full block.
	// This prevents partial objects like { insert: 40 } (implicitly update=20)
	// from being written if the intention is { insert: 40, update: 20, delete: 20 }.
	//
	// If it matches defaults exactly, return nil to print 'null' (or omit via IsZero).
	if t.IsZero() {
		return nil, nil
	}

	// Return the struct as is (cast to Alias).
	// Because the fields have `omitempty` but are `int`, they will print
	// unless they are 0. Since defaults are 20, they will print explicitly.
	return (*Alias)(t), nil
}
