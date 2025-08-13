package utils

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

func FlattenInput(input map[string]interface{}) map[string]interface{} {
	flat := make(map[string]interface{})
	flattenRecursive("", input, flat)
	return flat
}
func flattenRecursive(prefix string, input map[string]interface{}, flat map[string]interface{}) {
	for k, v := range input {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}

		if m, ok := v.(map[string]interface{}); ok {
			flattenRecursive(key, m, flat)
		} else {
			flat[k] = v   // store without prefix for direct access
			flat[key] = v // store with prefix for full path access
		}
	}
}

func parsePath(path string) []interface{} {
	var parts []interface{}
	re := regexp.MustCompile(`\.|\[|\]`)
	tokens := re.Split(path, -1)

	for i, token := range tokens {
		if token == "" {
			continue
		}
		if i > 0 && strings.Contains(path, "["+token+"]") {
			if idx, err := strconv.Atoi(token); err == nil {
				parts = append(parts, idx)
				continue
			}
		}
		parts = append(parts, token)
	}
	return parts
}

func resolveJSONPath(data interface{}, path string) (interface{}, error) {
	if strings.HasPrefix(path, "$input.") {
		path = strings.TrimPrefix(path, "$input.")
	}

	parts := parsePath(path)

	current := data
	current = NormalizeMapTypes(current)
	for i := 0; i < len(parts); i++ {
		part := parts[i]

		switch p := part.(type) {
		case string:
			m, ok := current.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("expected map for key '%s'", p)
			}
			current, ok = m[p]
			if !ok {
				return nil, fmt.Errorf("key '%s' not found", p)
			}

			// Only auto-pick [0] if next part is a field access
			if i+1 < len(parts) {
				if _, isField := parts[i+1].(string); isField {
					if arr, ok := current.([]interface{}); ok && len(arr) > 0 {
						current = arr[0]
					}
				}
			}

		case int:
			arr, ok := current.([]interface{})
			if !ok {
				return nil, fmt.Errorf("expected array to index %d", p)
			}
			if p < 0 || p >= len(arr) {
				return nil, fmt.Errorf("index %d out of bounds", p)
			}
			current = arr[p]
		}
	}

	return current, nil
}

func ProcessExpressionsOld(template string, input map[string]interface{}) (string, error) {
	re := regexp.MustCompile(`\{\{\s*(\$.+?)\s*\}\}`)

	matches := re.FindAllStringSubmatch(template, -1)
	if len(matches) == 0 {
		return template, nil // no template expressions found
	}

	resolved := template
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		fullExpr := match[0] // like {{ $input.xyz }}
		jsonPath := match[1] // like $input.xyz

		val, err := resolveJSONPath(input, jsonPath)
		if err != nil {
			return "", fmt.Errorf("failed to resolve expression %s: %w", fullExpr, err)
		}
		resolved = strings.ReplaceAll(resolved, fullExpr, fmt.Sprintf("%v", val))
	}

	return resolved, nil
}
