package compute

import "regexp"

// emptySecurityPolicyReference returns an empty request body for the
// setSecurityPolicy / setEdgeSecurityPolicy API calls. Callers should add a
// "securityPolicy" key only when a non-empty policy URL is provided; omitting
// the key clears the policy on the resource.
func emptySecurityPolicyReference() map[string]interface{} {
	return map[string]interface{}{}
}

// Whether the backend is a global or regional NEG
func isNegBackend(backend map[string]interface{}) bool {
	backendGroup, ok := backend["group"]
	if !ok {
		return false
	}

	match, err := regexp.MatchString("(?:global|regions/[^/]+)/networkEndpointGroups", backendGroup.(string))
	if err != nil {
		// should not happen as long as the regexp pattern compiled correctly
		return false
	}
	return match
}
