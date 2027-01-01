// Contains common diff suppress functions.

package tpgresource

import (
	"net"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func EmptyOrDefaultStringSuppress(defaultVal string) schema.SchemaDiffSuppressFunc {
	return func(k, old, new string, d *schema.ResourceData) bool {
		return (old == "" && new == defaultVal) || (new == "" && old == defaultVal)
	}
}

func EmptyOrFalseSuppressBoolean(k, old, new string, d *schema.ResourceData) bool {
	return (old == "" && new == "false") || (new == "" && old == "false")
}

func CaseDiffSuppress(_, old, new string, _ *schema.ResourceData) bool {
	return strings.ToUpper(old) == strings.ToUpper(new)
}

func EmptyOrUnsetBlockDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	o, n := d.GetChange(strings.TrimSuffix(k, ".#"))
	return EmptyOrUnsetBlockDiffSuppressLogic(k, old, new, o, n)
}

// The core logic for EmptyOrUnsetBlockDiffSuppress, in a format that is more conducive
// to unit testing.
func EmptyOrUnsetBlockDiffSuppressLogic(k, old, new string, o, n interface{}) bool {
	if !strings.HasSuffix(k, ".#") {
		return false
	}
	var l []interface{}
	if old == "0" && new == "1" {
		l = n.([]interface{})
	} else if new == "0" && old == "1" {
		l = o.([]interface{})
	} else {
		// we don't have one set and one unset, so don't suppress the diff
		return false
	}

	contents, ok := l[0].(map[string]interface{})
	if !ok {
		return false
	}
	for _, v := range contents {
		if !IsEmptyValue(reflect.ValueOf(v)) {
			return false
		}
	}
	return true
}

func TimestampDiffSuppress(format string) schema.SchemaDiffSuppressFunc {
	return func(_, old, new string, _ *schema.ResourceData) bool {
		oldT, err := time.Parse(format, old)
		if err != nil {
			return false
		}

		newT, err := time.Parse(format, new)
		if err != nil {
			return false
		}

		return oldT == newT
	}
}

const maxProtobufDurationSeconds = 315576000000

var protobufDurationRegexp = regexp.MustCompile(`^(-?)(0|[1-9][0-9]*)(?:\.([0-9]{1,9}))?s$`)

// DurationDiffSuppress suppresses diffs between equivalent google.protobuf.Duration
// JSON strings (for example, "60.0s" and "60s"). It accepts strict seconds-only
// syntax (optional '-', no leading zeros, up to 9 fractional digits, trailing 's',
// within ±315576000000.999999999s) and returns false if either value fails to parse.
// https://developers.google.com/protocol-buffers/docs/reference/google.protobuf#duration
func DurationDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	oSecs, oNanos, ok := parseProtobufDuration(old)
	if !ok {
		return false
	}
	nSecs, nNanos, ok := parseProtobufDuration(new)
	if !ok {
		return false
	}
	return oSecs == nSecs && oNanos == nNanos
}

func parseProtobufDuration(s string) (int64, int32, bool) {
	m := protobufDurationRegexp.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	secs, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil || secs > maxProtobufDurationSeconds {
		return 0, 0, false
	}
	var nanos int32
	if frac := m[3]; frac != "" {
		for i := 0; i < 9; i++ {
			nanos *= 10
			if i < len(frac) {
				nanos += int32(frac[i] - '0')
			}
		}
	}
	if m[1] == "-" {
		secs, nanos = -secs, -nanos
	}
	return secs, nanos, true
}

// Suppress diffs when the value read from api
// has the project number instead of the project name
func ProjectNumberDiffSuppress(_, old, new string, _ *schema.ResourceData) bool {
	var a2, b2 string
	re := regexp.MustCompile("projects/\\d+")
	reN := regexp.MustCompile("projects/[^/]+")
	replacement := []byte("projects/equal")
	a2 = string(re.ReplaceAll([]byte(old), replacement))
	b2 = string(reN.ReplaceAll([]byte(new), replacement))
	return a2 == b2
}

// Suppresses diffs where `routing_mode` is unset (empty string) vs. explicitly set
// to "EXPLICIT_ROUTING_MODE". Since null/empty is treated as the default
// EXPLICIT_ROUTING_MODE, both values collapse into the same state. This ensures
// Terraform does not show unnecessary differences unless the value is explicitly
// changed to "NEXT_HOP_ROUTING_MODE".
func SuppressRoutingModeDefault(_, old, new string, _ *schema.ResourceData) bool {
	if old == new {
		return true
	}
	return (old == "" && new == "EXPLICIT_ROUTING_MODE") ||
		(old == "EXPLICIT_ROUTING_MODE" && new == "")
}

// Suppress diffs when the value read from api
// has the project ID instead of the project number
func ProjectIDDiffSuppress(_, old, new string, _ *schema.ResourceData) bool {
	var a2, b2 string
	re := regexp.MustCompile("projects/[^/]+")
	reN := regexp.MustCompile("projects/\\d+")
	replacement := []byte("projects/equal")
	a2 = string(re.ReplaceAll([]byte(old), replacement))
	b2 = string(reN.ReplaceAll([]byte(new), replacement))
	return a2 == b2
}

// Suppress diffs when comparing bare project IDs/numbers or "projects/{project}"
// resource names, including when one value is a project ID and the other is a project number.
func CompareProjectNames(_, old, new string, _ *schema.ResourceData) bool {
	oldBare := strings.TrimPrefix(old, "projects/")
	newBare := strings.TrimPrefix(new, "projects/")
	if oldBare == newBare {
		return true
	}
	if oldBare == "" || newBare == "" || strings.Contains(oldBare, "/") || strings.Contains(newBare, "/") {
		return false
	}
	_, oldErr := StringToFixed64(oldBare)
	_, newErr := StringToFixed64(newBare)
	return (oldErr == nil) != (newErr == nil)
}

func IsNewResource(diff TerraformResourceDiff) bool {
	name := diff.Get("name")
	return name.(string) == ""
}

func CompareCryptoKeyVersions(_, old, new string, _ *schema.ResourceData) bool {
	// The API can return cryptoKeyVersions even though it wasn't specified.
	// format: projects/<project>/locations/<region>/keyRings/<keyring>/cryptoKeys/<key>/cryptoKeyVersions/1

	kmsKeyWithoutVersions := strings.Split(old, "/cryptoKeyVersions")[0]
	if kmsKeyWithoutVersions == new {
		return true
	}

	return false
}

func CidrOrSizeDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	// If the user specified a size and the API returned a full cidr block, suppress.
	return strings.HasPrefix(new, "/") && strings.HasSuffix(old, new)
}

// Base64DiffSuppress compares two Base64 strings, ignoring differences
// between standard encoding and web safe URL encoding, padding, and
// embedded line endings.
func Base64DiffSuppress(_, old, new string, _ *schema.ResourceData) bool {
	r := strings.NewReplacer("\r", "", "\n", "", "+", "-", "/", "_", "=", "")
	normalizedOld := r.Replace(old)
	normalizedNew := r.Replace(new)
	return normalizedOld == normalizedNew
}

func CaseInsensitiveHash(v interface{}) int {
	return Hashcode(strings.ToLower(v.(string)))
}

// Suppress diffs where the API returns a larger or equal major revision ID than configured.
// This handles cases where the server automatically upgrades the major revision of a control.
func SuppressMajorRevisionId(_, old, new string, _ *schema.ResourceData) bool {
	if old == new {
		return true
	}
	oldVal, err1 := strconv.Atoi(old)
	newVal, err2 := strconv.Atoi(new)
	if err1 == nil && err2 == nil {
		return oldVal >= newVal
	}
	return false
}

// IpAddressDiffSuppress compares two IP addresses for semantic equality,
// suppressing diffs caused by different IPv6 string representations
// (e.g. RFC 5952 zero-compression, leading zeros, or hex casing).
func IpAddressDiffSuppress(_, old, new string, _ *schema.ResourceData) bool {
	if old == "" || new == "" {
		return false
	}
	oldIP := net.ParseIP(old)
	newIP := net.ParseIP(new)
	if oldIP != nil && newIP != nil {
		return oldIP.Equal(newIP)
	}
	return old == new
}
