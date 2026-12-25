package service

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// upstreamRateNewAPIPricingPath returns the pricing data of a New API upstream,
// whose group_ratio map carries the multiplier of every group.
const upstreamRateNewAPIPricingPath = "/api/pricing"

// upstreamRateSub2APIAvailableGroupsPath lists the groups a normal Sub2API
// account may use, with their multipliers, when the account has no admin access.
const upstreamRateSub2APIAvailableGroupsPath = "/api/v1/groups/available"

var (
	// upstreamRateListKeys are the fields an upstream may wrap its group list in.
	upstreamRateListKeys = []string{"data", "items", "groups", "list", "records", "results"}
	// upstreamRateTotalKeys tell how many groups a paginated answer holds.
	upstreamRateTotalKeys = []string{"total", "total_count", "totalCount", "count"}
	upstreamRateIdKeys    = []string{"id", "group_id", "groupId"}
	upstreamRateNameKeys  = []string{"name", "group_name", "groupName"}
	// upstreamRateRatioKeys are the names an upstream may give the multiplier of
	// a group.
	upstreamRateRatioKeys = []string{"multiplier", "rate", "ratio", "group_ratio", "groupRatio", "rate_multiplier", "rateMultiplier"}
)

// UpstreamGroupRate is one upstream group and the multiplier it is billed at.
type UpstreamGroupRate struct {
	GroupId    string
	GroupName  string
	Multiplier float64
}

// upstreamRateGroupEntry is a group as the upstream listed it, before its
// multiplier is known.
type upstreamRateGroupEntry struct {
	GroupId    string
	GroupName  string
	Multiplier *float64
}

// collectUpstreamGroupRates reads the group multipliers of a channel's upstream
// through read-only requests. complete is false when the answer reports more
// groups than it returned, so a group missing from it is on another page rather
// than gone. source names where the multipliers came from.
func collectUpstreamGroupRates(channelId int, platform string, baseURL string) ([]UpstreamGroupRate, bool, string, error) {
	if remaining := upstreamRateLimitRemaining(baseURL); remaining > 0 {
		return nil, false, "", fmt.Errorf("upstream host is rate limited, retry in %s", remaining)
	}
	if platform == ReconcileUpstreamSub2API {
		body, err := readUpstreamRatePath(channelId, baseURL, upstreamRateSub2APIGroupsPath)
		if errors.Is(err, ErrUpstreamRateForbidden) {
			// A normal account cannot read the admin list; the groups it may
			// use carry the same multipliers.
			body, err = readUpstreamRatePath(channelId, baseURL, upstreamRateSub2APIAvailableGroupsPath)
		}
		if err != nil {
			return nil, false, "", err
		}
		return parseSub2APIGroupRates(body)
	}
	return collectNewAPIGroupRates(channelId, baseURL)
}

// readUpstreamRatePath reads one upstream endpoint and pauses the whole host
// after a 429, so the remaining channels of that host stop asking too.
func readUpstreamRatePath(channelId int, baseURL string, path string) ([]byte, error) {
	body, err := UpstreamRateGetJSON(channelId, path)
	if errors.Is(err, ErrUpstreamRateRateLimited) {
		markUpstreamRateLimited(baseURL, 0)
	}
	return body, err
}

func parseSub2APIGroupRates(body []byte) ([]UpstreamGroupRate, bool, string, error) {
	payload, err := decodeUpstreamRatePayload(body)
	if err != nil {
		return nil, false, "", err
	}
	entries, source := readUpstreamRateGroups(payload)
	groups := make([]UpstreamGroupRate, 0, len(entries))
	for _, entry := range entries {
		if entry.Multiplier == nil {
			continue
		}
		groups = append(groups, UpstreamGroupRate{GroupId: entry.GroupId, GroupName: entry.GroupName, Multiplier: *entry.Multiplier})
	}
	if len(groups) == 0 {
		return nil, false, source, errors.New("upstream returned no group rates")
	}
	sortUpstreamGroupRates(groups)
	return groups, !upstreamRateReportsMoreGroups(payload, len(entries)), source, nil
}

// collectNewAPIGroupRates reads the groups of a New API upstream and prices
// them with the group_ratio map of its pricing data. A group the pricing data
// does not mention keeps the ratio the group list carried.
func collectNewAPIGroupRates(channelId int, baseURL string) ([]UpstreamGroupRate, bool, string, error) {
	groupsBody, err := readUpstreamRatePath(channelId, baseURL, upstreamRateNewAPIGroupsPath)
	if err != nil {
		return nil, false, "", err
	}
	groupsPayload, err := decodeUpstreamRatePayload(groupsBody)
	if err != nil {
		return nil, false, "", err
	}
	entries, source := readUpstreamRateGroups(groupsPayload)

	ratios, ratioSource := map[string]float64{}, ""
	pricingBody, pricingErr := readUpstreamRatePath(channelId, baseURL, upstreamRateNewAPIPricingPath)
	if pricingErr == nil {
		if pricingPayload, decodeErr := decodeUpstreamRatePayload(pricingBody); decodeErr == nil {
			ratios, ratioSource = readUpstreamRateRatioMap(pricingPayload)
		}
	}

	groups := make([]UpstreamGroupRate, 0, len(entries))
	for _, entry := range entries {
		multiplier := entry.Multiplier
		if priced, ok := ratios[entry.GroupName]; ok {
			multiplier = &priced
		} else if priced, ok := ratios[entry.GroupId]; ok {
			multiplier = &priced
		}
		if multiplier == nil {
			continue
		}
		groups = append(groups, UpstreamGroupRate{GroupId: entry.GroupId, GroupName: entry.GroupName, Multiplier: *multiplier})
	}
	if len(groups) == 0 {
		// Only the ratio map is available, so its keys name the groups.
		for name, ratio := range ratios {
			groups = append(groups, UpstreamGroupRate{GroupId: name, GroupName: name, Multiplier: ratio})
		}
		source = ratioSource
	} else if ratioSource != "" {
		source += "+" + ratioSource
	}
	if len(groups) == 0 {
		if pricingErr != nil {
			return nil, false, "", fmt.Errorf("upstream returned no group rates: %w", pricingErr)
		}
		return nil, false, "", errors.New("upstream returned no group rates")
	}
	sortUpstreamGroupRates(groups)
	return groups, !upstreamRateReportsMoreGroups(groupsPayload, len(entries)), source, nil
}

func decodeUpstreamRatePayload(body []byte) (any, error) {
	var payload any
	if err := common.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("upstream response is not valid JSON: %w", err)
	}
	return payload, nil
}

// readUpstreamRateGroups reads the groups of a response, whether they come as
// a list of objects or as an object keyed by group name. source names where
// they were found.
func readUpstreamRateGroups(payload any) ([]upstreamRateGroupEntry, string) {
	if list, source := findUpstreamRateList(payload); list != nil {
		entries := make([]upstreamRateGroupEntry, 0, len(list))
		for _, item := range list {
			object, ok := item.(map[string]any)
			if !ok {
				continue
			}
			entry := upstreamRateGroupEntry{
				GroupId:   firstUpstreamRateText(object, upstreamRateIdKeys...),
				GroupName: firstUpstreamRateText(object, upstreamRateNameKeys...),
			}
			if entry.GroupId == "" {
				entry.GroupId = entry.GroupName
			}
			if entry.GroupName == "" {
				entry.GroupName = entry.GroupId
			}
			if entry.GroupId == "" {
				continue
			}
			if multiplier, ok := firstUpstreamRateNumber(object, upstreamRateRatioKeys...); ok {
				entry.Multiplier = &multiplier
			}
			entries = append(entries, entry)
		}
		return entries, source
	}

	object, ok := payload.(map[string]any)
	if !ok {
		return nil, ""
	}
	for _, key := range []string{"data", "groups", "items"} {
		groupMap, ok := object[key].(map[string]any)
		if !ok || len(groupMap) == 0 {
			continue
		}
		entries := make([]upstreamRateGroupEntry, 0, len(groupMap))
		for name, value := range groupMap {
			entry := upstreamRateGroupEntry{GroupId: name, GroupName: name}
			switch typed := value.(type) {
			case map[string]any:
				if id := firstUpstreamRateText(typed, upstreamRateIdKeys...); id != "" {
					entry.GroupId = id
				}
				if displayName := firstUpstreamRateText(typed, upstreamRateNameKeys...); displayName != "" {
					entry.GroupName = displayName
				}
				if multiplier, ok := firstUpstreamRateNumber(typed, upstreamRateRatioKeys...); ok {
					entry.Multiplier = &multiplier
				}
			default:
				// A count beside the groups is pagination data, not a group.
				if slices.Contains(upstreamRateTotalKeys, name) {
					continue
				}
				if multiplier, ok := upstreamRateNumber(value); ok {
					entry.Multiplier = &multiplier
				}
			}
			entries = append(entries, entry)
		}
		return entries, key
	}
	return nil, ""
}

// findUpstreamRateList returns the array of groups in a response and where it
// was found. The array may be the response itself, one of its fields, or a
// field of its data object.
func findUpstreamRateList(payload any) ([]any, string) {
	switch typed := payload.(type) {
	case []any:
		return typed, "root"
	case map[string]any:
		for _, key := range upstreamRateListKeys {
			switch value := typed[key].(type) {
			case []any:
				return value, key
			case map[string]any:
				for _, nested := range upstreamRateListKeys {
					if list, ok := value[nested].([]any); ok {
						return list, key + "." + nested
					}
				}
			}
		}
	}
	return nil, ""
}

// readUpstreamRateRatioMap reads the group_ratio map of a pricing response,
// which names a group and the multiplier it is billed at.
func readUpstreamRateRatioMap(payload any) (map[string]float64, string) {
	object, ok := payload.(map[string]any)
	if !ok {
		return nil, ""
	}
	for _, key := range []string{"group_ratio", "groupRatio"} {
		if ratios, ok := readUpstreamRateRatioObject(object[key]); ok {
			return ratios, key
		}
		if data, ok := object["data"].(map[string]any); ok {
			if ratios, ok := readUpstreamRateRatioObject(data[key]); ok {
				return ratios, "data." + key
			}
		}
	}
	return nil, ""
}

func readUpstreamRateRatioObject(value any) (map[string]float64, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	ratios := make(map[string]float64, len(object))
	for name, raw := range object {
		if ratio, ok := upstreamRateNumber(raw); ok {
			ratios[name] = ratio
		}
	}
	return ratios, len(ratios) > 0
}

// upstreamRateReportsMoreGroups reports whether the answer says it holds more
// groups than it returned, which means a group missing from it is on another
// page rather than gone.
func upstreamRateReportsMoreGroups(payload any, returned int) bool {
	object, ok := payload.(map[string]any)
	if !ok {
		return false
	}
	containers := []map[string]any{object}
	if data, ok := object["data"].(map[string]any); ok {
		containers = append(containers, data)
	}
	for _, container := range containers {
		for _, key := range upstreamRateTotalKeys {
			if total, ok := upstreamRateNumber(container[key]); ok && int(total) > returned {
				return true
			}
		}
	}
	return false
}

// upstreamRateNumber reads a numeric field, which an upstream may also send as
// a string.
func upstreamRateNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return 0, false
		}
		return typed, true
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return 0, false
		}
		return number, true
	}
	return 0, false
}

func firstUpstreamRateNumber(object map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		if number, ok := upstreamRateNumber(object[key]); ok {
			return number, true
		}
	}
	return 0, false
}

// upstreamRateText reads an identifier or a name, which an upstream may send as
// a number.
func upstreamRateText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	return ""
}

func firstUpstreamRateText(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if text := upstreamRateText(object[key]); text != "" {
			return text
		}
	}
	return ""
}

func sortUpstreamGroupRates(groups []UpstreamGroupRate) {
	slices.SortFunc(groups, func(left, right UpstreamGroupRate) int {
		return strings.Compare(left.GroupId, right.GroupId)
	})
}
