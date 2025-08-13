package utils

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/dop251/goja"
)

// TemplateData represents the data available for template evaluation
type TemplateData struct {
	Input  map[string]interface{} `json:"input"`
	Vars   map[string]interface{} `json:"vars"`
	Result interface{}            `json:"result"`
}

// EvaluateTemplate evaluates a template string with the given data
// It supports both simple variable substitution ({{variable}}) and JavaScript expressions ({{= expression}})
// It also handles nested JSON objects with template variables while preserving data types
func EvaluateTemplate(template string, data TemplateData) (string, error) {
	// First, try to unmarshal the template as JSON
	var jsonData interface{}
	if err := json.Unmarshal([]byte(template), &jsonData); err == nil {
		// If it's valid JSON, process it recursively
		processed, err := processJSONWithTemplates(jsonData, data)
		if err != nil {
			return "", fmt.Errorf("error processing JSON template: %v", err)
		}
		// Convert back to JSON string
		result, err := json.Marshal(processed)
		if err != nil {
			return "", fmt.Errorf("error marshaling processed JSON: %v", err)
		}
		return string(result), nil
	}

	// If it's not JSON, process as a simple string template
	re := regexp.MustCompile(`\{\{([^}]+)}}`)

	// Replace all matches in the template
	result := re.ReplaceAllStringFunc(template, func(match string) string {
		// Remove the {{ and }} delimiters
		expr := strings.TrimSpace(match[2 : len(match)-2])

		// Handle different types of expressions
		switch {
		case strings.HasPrefix(expr, "=") && len(expr) > 1:
			// JavaScript expression
			return evaluateJSExpression(expr[1:], data)
		case strings.HasPrefix(expr, "$"):
			// Simple variable access (e.g., $input.tableName)
			val := getNestedValue(expr[1:], data)
			//// Convert the value to string for template replacement
			//return fmt.Sprintf("%v", val)
			// If it's a map or slice, marshal to JSON string
			switch v := val.(type) {
			case map[string]interface{}, []interface{}:
				jsonBytes, err := json.Marshal(v)
				if err != nil {
					return fmt.Sprintf("{{error: %v}}", err)
				}
				return string(jsonBytes)
			case nil:
				return ""
			default:
				return fmt.Sprintf("%v", v)
			}
		default:
			// Return the original match if we don't know how to handle it
			return match
		}
	})
	if strings.Contains(result, "<nil>") || strings.Contains(result, "<null>") {
		return "", fmt.Errorf("error evaluating template: %s", result)
	}

	return result, nil
}

// processJSONWithTemplates recursively processes a JSON-like structure and replaces template variables
func processJSONWithTemplates(data interface{}, templateData TemplateData) (interface{}, error) {
	val := NormalizeMapTypes(data)
	switch v := val.(type) {
	case string:
		// If it's a string, try to process it as a template
		if strings.Contains(v, "{{") && strings.Contains(v, "}}") {
			// If it's a template variable, evaluate it
			if strings.HasPrefix(strings.TrimSpace(v), "{{") && strings.HasSuffix(strings.TrimSpace(v), "}}") {
				templateStr := strings.TrimSpace(v[2 : len(v)-2])
				if strings.HasPrefix(templateStr, "$") {
					// Direct variable reference, get the value with type preservation
					return getNestedValue(templateStr[1:], templateData), nil
				}
			}
			// Otherwise, process as a regular template string
			return EvaluateTemplate(v, templateData)
		}
		return v, nil
	case map[string]interface{}:
		// If it's a map, process each value
		result := make(map[string]interface{})
		for key, val := range v {
			processed, err := processJSONWithTemplates(val, templateData)
			if err != nil {
				return nil, err
			}
			result[key] = processed
		}
		return result, nil
	case []interface{}:
		// If it's an array, process each element
		var result []interface{}
		for _, item := range v {
			processed, err := processJSONWithTemplates(item, templateData)
			if err != nil {
				return nil, err
			}
			result = append(result, processed)
		}
		return result, nil
	default:
		// For other types (numbers, booleans, null), return as is
		return v, nil
	}
}

// evaluateJSExpression evaluates a JavaScript expression with the given data
func evaluateJSExpression(expr string, data TemplateData) string {
	vm := goja.New()

	// Register the data in the VM
	vm.Set("input", data.Input)
	vm.Set("vars", data.Vars)
	vm.Set("result", data.Result)

	// Evaluate the expression
	val, err := vm.RunString(expr)
	if err != nil {
		return fmt.Sprintf("{{error: %s}}", err.Error())
	}

	// Convert the result to a string
	return val.String()
}

// getNestedValue gets a nested value from a map using dot notation, supporting array indexing, preserving the original type
func getNestedValue(path string, data TemplateData) interface{} {
	parts := strings.Split(path, ".")
	if len(parts) < 1 {
		return nil
	}

	// Root object
	var current interface{}
	switch parts[0] {
	case "input":
		current = data.Input
	case "vars":
		current = data.Vars
	case "result":
		current = data.Result
	default:
		return nil
	}

	// Traverse
	for i := 1; i < len(parts); i++ {
		part := parts[i]
		current = NormalizeMapTypes(current)

		// Handle output[0] or output[*]
		if idxStart := strings.Index(part, "["); idxStart > 0 && strings.HasSuffix(part, "]") {
			arrayName := part[:idxStart]
			indexStr := part[idxStart+1 : len(part)-1]

			// Expecting current to be a map at this stage
			rv := reflect.ValueOf(current)
			if rv.Kind() != reflect.Map {
				return nil
			}

			val := rv.MapIndex(reflect.ValueOf(arrayName))
			if !val.IsValid() {
				return nil
			}

			arr, ok := val.Interface().([]interface{})
			if !ok {
				return nil
			}

			// Wildcard
			if indexStr == "*" {
				current = arr
				continue
			}

			// Numeric index
			idx, err := strconv.Atoi(indexStr)
			if err != nil || idx < 0 || idx >= len(arr) {
				return nil
			}
			current = arr[idx]
			continue
		}

		// Handle numeric part without brackets (e.g. result[0].name → "0")
		if idx, err := strconv.Atoi(part); err == nil {
			if arr, ok := current.([]interface{}); ok {
				if idx >= 0 && idx < len(arr) {
					current = arr[idx]
					continue
				}
				return nil
			}
		}

		// Regular map traversal
		rv := reflect.ValueOf(current)
		if rv.Kind() != reflect.Map {
			return nil
		}

		val := rv.MapIndex(reflect.ValueOf(part))
		if !val.IsValid() {
			return nil
		}
		current = val.Interface()
	}

	return current
}

// ProcessQueryTemplate is a convenience function that processes a query template with input data
func ProcessQueryTemplate(query string, input map[string]interface{}) (string, error) {
	data := TemplateData{
		Input:  input,
		Vars:   make(map[string]interface{}),
		Result: nil,
	}

	return EvaluateTemplate(query, data)
}

// NormalizeMapTypes ensures all map-like types become map[string]interface{}
func NormalizeMapTypes(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Map:
		out := make(map[string]interface{}, rv.Len())
		for _, key := range rv.MapKeys() {
			kStr, ok := key.Interface().(string)
			if !ok {
				continue
			}
			out[kStr] = NormalizeMapTypes(rv.MapIndex(key).Interface())
		}
		return out

	case reflect.Slice, reflect.Array:
		out := make([]interface{}, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = NormalizeMapTypes(rv.Index(i).Interface())
		}
		return out

	default:
		return val
	}
}
