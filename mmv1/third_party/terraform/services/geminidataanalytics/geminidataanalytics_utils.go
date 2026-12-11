// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package geminidataanalytics

import (
	"fmt"
	"strings"
)

// RewriteLocationEndpoint rewrites the default global geminidataanalytics base URL
// (including mTLS URLs) to the regional or multi-regional (REP) endpoint matching
// location, following the Conversational Analytics API data residency routing rules:
// hyphenated regions use geminidataanalytics-<loc>., while multi-regions (such as
// "us" or "eu") use geminidataanalytics.<loc>.rep.. Custom endpoint overrides are
// left unchanged.
func RewriteLocationEndpoint(url, location, universeDomain string) string {
	if location == "" || location == "global" {
		return url
	}
	if universeDomain == "" {
		universeDomain = "googleapis.com"
	}
	if strings.HasPrefix(url, "https://geminidataanalytics."+universeDomain+"/") ||
		strings.HasPrefix(url, "https://geminidataanalytics.mtls."+universeDomain+"/") {
		if strings.Contains(location, "-") {
			return strings.Replace(url, "https://geminidataanalytics.", fmt.Sprintf("https://geminidataanalytics-%s.", location), 1)
		}
		return strings.Replace(url, "https://geminidataanalytics.", fmt.Sprintf("https://geminidataanalytics.%s.rep.", location), 1)
	}
	return url
}
