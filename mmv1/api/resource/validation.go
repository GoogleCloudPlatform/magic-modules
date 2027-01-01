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

package resource

import (
	"fmt"
	"regexp"
	"strings"
)

// Support for schema ValidateFunc functionality.
type Validation struct {
	// Ensures the value matches this regex
	Regex    string `yaml:"regex,omitempty"`
	Function string `yaml:"function,omitempty"`
}

func (v Validation) Validate(rName, fieldPath, fieldType string) (es []error) {
	if v.Function == "" && v.Regex == "" {
		return nil
	}

	if v.Function != "" && v.Regex != "" {
		es = append(es, fmt.Errorf("property %s cannot set both validation.function and validation.regex in resource %s", fieldPath, rName))
	}

	if fieldType == "Duration" && (strings.Contains(v.Function, "verify.ValidateGoDuration") || strings.Contains(v.Function, "verify.ValidateNonNegativeGoDuration")) {
		es = append(es, fmt.Errorf("property %s of type Duration cannot use %s in resource %s; it validates Go time.ParseDuration syntax rather than protobuf Duration", fieldPath, v.Function, rName))
	}

	if v.Regex != "" {
		if fieldType != "" && fieldType != "String" && fieldType != "ResourceRef" && fieldType != "Duration" {
			es = append(es, fmt.Errorf("property %s validation.regex is only supported on String, ResourceRef, and Duration fields (got %s) in resource %s", fieldPath, fieldType, rName))
		}
		if _, err := regexp.Compile(v.Regex); err != nil {
			es = append(es, fmt.Errorf("property %s has invalid validation.regex %q in resource %s: %w", fieldPath, v.Regex, rName, err))
		}
	}

	return es
}
