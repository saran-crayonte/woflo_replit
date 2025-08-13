package handlers

import (
	"encoding/json"
	"fmt"
	"github.com/dop251/goja"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"woflo/models"
	"woflo/pkg/script"
)



// ConditionEngine handles condition evaluation with a shared VM and script execution
type ConditionEngine struct {
	vmPool      sync.Pool
	scriptEngine *script.Engine
}

var (
	instance *ConditionEngine
	once     sync.Once
)

// GetConditionEngine returns a singleton instance of ConditionEngine
func GetConditionEngine() *ConditionEngine {
	once.Do(func() {
		instance = &ConditionEngine{
			vmPool: sync.Pool{
				New: func() interface{} {
					return goja.New()
				},
			},
			scriptEngine: script.NewEngine(),
		}
	})
	return instance
}

// EvaluateCondition evaluates a single condition with direct values
func (ce *ConditionEngine) EvaluateCondition(cond models.Condition, ignoreCase, convertTypes bool) (bool, error) {
	// Get a VM from the pool
	vm := ce.vmPool.Get().(*goja.Runtime)
	defer ce.vmPool.Put(vm)

	// Reset the VM
	vm = goja.New()

	// Validate and convert values if needed
	left, right, err := ce.prepareValues(cond)
	if err != nil {
		return false, err
	}

	// Build the comparison expression
	expr, err := buildComparison(cond.Operator, left, right, ignoreCase, convertTypes)
	if err != nil {
		return false, err
	}

	// Prepare the script
	script := fmt.Sprintf(`
    const left = %s === "null" ? null : %s;
    const right = %s === "null" ? null : %s;
    const result = %s;
    result;
`, left, left, right, right, expr)

	// Run the script
	value, err := vm.RunString(script)
	if err != nil {
		return false, fmt.Errorf("error evaluating condition: %v", err)
	}

	return value.ToBoolean(), nil
}

func (ce *ConditionEngine) prepareValues(cond models.Condition) (string, string, error) {
	// Handle null left value
	if cond.LeftValue == nil {
		return "null", "null", nil
	}

	// Marshal values to JSON
	left, err := json.Marshal(cond.LeftValue)
	if err != nil {
		return "", "", fmt.Errorf("invalid left value: %v", err)
	}

	// Handle null right value
	var right []byte
	if cond.RightValue == nil {
		right = []byte("null")
	} else {
		right, err = json.Marshal(cond.RightValue)
		if err != nil {
			return "", "", fmt.Errorf("invalid right value: %v", err)
		}
	}

	leftStr := string(left)
	rightStr := string(right)

	// Handle type-specific conversions
	switch cond.Operator {
	// For numeric comparisons
	case "is_greater_than", "is_less_than", "is_greater_than_or_equal_to", "is_less_than_or_equal_to",
		"length_equal_to", "length_not_equal_to", "length_greater_than", "length_less_than",
		"length_greater_than_or_equal_to", "length_less_than_or_equal_to":
		// Remove quotes for numbers
		leftStr = strings.Trim(leftStr, `"`)
		rightStr = strings.Trim(rightStr, `"`)

	// For date comparisons
	case "is_after", "is_before", "is_after_or_equal_to", "is_before_or_equal_to":
		// Ensure dates are properly formatted
		if !strings.HasPrefix(leftStr, `"`) && !strings.HasSuffix(leftStr, `"`) {
			leftStr = fmt.Sprintf(`"%s"`, leftStr)
		}
		if !strings.HasPrefix(rightStr, `"`) && !strings.HasSuffix(rightStr, `"`) {
			rightStr = fmt.Sprintf(`"%s"`, rightStr)
		}
	}

	return leftStr, rightStr, nil
}

// buildComparison generates the appropriate JavaScript comparison expression
func buildComparison(operator, left, right string, ignoreCase, convertTypes bool) (string, error) {
	// Helper function to handle case sensitivity
	caseAware := func(value string) string {
		if ignoreCase {
			return fmt.Sprintf("String(%s).toLowerCase()", value)
		}
		return fmt.Sprintf("String(%s)", value)
	}

	switch operator {
	// Common operators
	case "exists":
		return fmt.Sprintf("(%s !== undefined && %s !== null)", left, left), nil
	case "does_not_exist":
		return fmt.Sprintf("(%s === undefined || %s === null)", left, left), nil
	case "is_empty":
		return fmt.Sprintf("(%s === null || %s === undefined || %s === '' || (Array.isArray(%s) && %s.length === 0) || (typeof %s === 'object' && %s !== null && Object.keys(%s).length === 0))",
			left, left, left, left, left, left, left, left), nil
	case "is_not_empty":
		return fmt.Sprintf("!(%s === null || %s === undefined || %s === '' || (Array.isArray(%s) && %s.length === 0) || (typeof %s === 'object' && %s !== null && Object.keys(%s).length === 0))",
			left, left, left, left, left, left, left, left), nil
	case "is_equal_to":
		if ignoreCase {
			return fmt.Sprintf("(String(%s).toLowerCase() === String(%s).toLowerCase())", left, right), nil
		}
		if convertTypes {
			return fmt.Sprintf("%s == %s", left, right), nil
		}
		return fmt.Sprintf("%s === %s", left, right), nil
	case "is_not_equal_to":
		if convertTypes {
			return fmt.Sprintf("%s != %s", left, right), nil
		}
		return fmt.Sprintf("%s !== %s", left, right), nil
	case "is_null":
		return fmt.Sprintf("(%s === null || %s === undefined)", left, left), nil
	// String specific
	case "contains":
		return fmt.Sprintf("%s.includes(%s)", caseAware(left), caseAware(right)), nil
	case "does_not_contain":
		return fmt.Sprintf("!%s.includes(%s)", caseAware(left), caseAware(right)), nil
	case "starts_with":
		return fmt.Sprintf("%s.startsWith(%s)", caseAware(left), caseAware(right)), nil
	case "does_not_start_with":
		return fmt.Sprintf("!%s.startsWith(%s)", caseAware(left), caseAware(right)), nil
	case "ends_with":
		return fmt.Sprintf("%s.endsWith(%s)", caseAware(left), caseAware(right)), nil
	case "does_not_end_with":
		return fmt.Sprintf("!%s.endsWith(%s)", caseAware(left), caseAware(right)), nil
	case "matches_regex":
		return fmt.Sprintf("new RegExp(%s).test(%s)", right, left), nil
	case "does_not_match_regex":
		return fmt.Sprintf("!new RegExp(%s).test(%s)", right, left), nil

	// Number specific
	case "is_greater_than":
		return fmt.Sprintf("Number(%s) > Number(%s)", left, right), nil
	case "is_less_than":
		return fmt.Sprintf("Number(%s) < Number(%s)", left, right), nil
	case "is_greater_than_or_equal_to":
		return fmt.Sprintf("Number(%s) >= Number(%s)", left, right), nil
	case "is_less_than_or_equal_to":
		return fmt.Sprintf("Number(%s) <= Number(%s)", left, right), nil

	// Date specific
	case "is_after":
		return fmt.Sprintf("new Date(%s) > new Date(%s)", left, right), nil
	case "is_before":
		return fmt.Sprintf("new Date(%s) < new Date(%s)", left, right), nil
	case "is_after_or_equal_to":
		return fmt.Sprintf("new Date(%s) >= new Date(%s)", left, right), nil
	case "is_before_or_equal_to":
		return fmt.Sprintf("new Date(%s) <= new Date(%s)", left, right), nil

	// Boolean specific
	case "is_true":
		return fmt.Sprintf("Boolean(%s) === true", left), nil
	case "is_false":
		return fmt.Sprintf("Boolean(%s) === false", left), nil

	// Array specific
	case "length_equal_to":
		return fmt.Sprintf("Array.isArray(%s) && %s.length === Number(%s)", left, left, right), nil
	case "length_not_equal_to":
		return fmt.Sprintf("!Array.isArray(%s) || %s.length !== Number(%s)", left, left, right), nil
	case "length_greater_than":
		return fmt.Sprintf("Array.isArray(%s) && %s.length > Number(%s)", left, left, right), nil
	case "length_less_than":
		return fmt.Sprintf("Array.isArray(%s) && %s.length < Number(%s)", left, left, right), nil
	case "length_greater_than_or_equal_to":
		return fmt.Sprintf("Array.isArray(%s) && %s.length >= Number(%s)", left, left, right), nil
	case "length_less_than_or_equal_to":
		return fmt.Sprintf("Array.isArray(%s) && %s.length <= Number(%s)", left, left, right), nil

	default:
		return "", fmt.Errorf("unsupported operator: %s", operator)
	}
}

func (ce *ConditionEngine) ProcessExpression(expr string, input map[string]interface{}) (interface{}, error) {
	// Check if this is a script execution (format: {{$script:script_id}} or {{$script:script_id:function_name}})
	if strings.HasPrefix(expr, "{{$") && strings.Contains(expr, "script:") {
		// Extract script ID and optional function name
		scriptParts := strings.Split(strings.Trim(expr, "{}$ "), ":")
		if len(scriptParts) < 2 {
			return nil, fmt.Errorf("invalid script format. Expected {{$script:script_id}} or {{$script:script_id:function_name}}")
		}

		scriptID := strings.TrimSpace(scriptParts[1])
		var functionName string
		if len(scriptParts) > 2 {
			functionName = strings.TrimSpace(scriptParts[2])
		}

		// Get the script from database (in a real implementation)
		// For now, we'll just return an error
		return nil, fmt.Errorf("script execution not implemented. Script ID: %s, Function: %s", scriptID, functionName)
	}

	// Handle regular expression evaluation
	vm := ce.vmPool.Get().(*goja.Runtime)
	defer ce.vmPool.Put(vm)

	// Reset the VM
	vm = goja.New()

	resultVal, ok := input["result"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf(`"result" key is missing or not an object`)
	}

	outputVal, ok := resultVal["output"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf(`"output" key is missing or not an object`)
	}

	// Set up the VM with input and utility functions
	if err := vm.Set("input", outputVal); err != nil {
		return "", fmt.Errorf("failed to set input: %v", err)
	}

	// Add console.log support
	vm.Set("console", map[string]interface{}{
		"log": func(call goja.FunctionCall) goja.Value {
			args := make([]interface{}, len(call.Arguments))
			for i, v := range call.Arguments {
				args[i] = v.Export()
			}
			fmt.Println(args...)
			return goja.Undefined()
		},
	})

	// Add utility functions
	vm.Set("JSON", map[string]interface{}{
		"stringify": func(v interface{}) (string, error) {
			b, err := json.Marshal(v)
			if err != nil {
				return "", err
			}
			return string(b), nil
		},
		"parse": func(s string) (interface{}, error) {
			var v interface{}
			err := json.Unmarshal([]byte(s), &v)
			return v, err
		},
	})

	// Process the template
	val, err := processTemplate(expr, vm, outputVal)
	if err != nil {
		fmt.Printf("%s -> ERROR: %v\n", expr, err)
		return "", err
	}

	// If final output is JSON, unmarshal to preserve types
	var parsed interface{}
	if json.Unmarshal([]byte(val), &parsed) == nil {
		return parsed, nil
	}
	return val, nil
}

var placeholderRe = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)

func processTemplate(template string, vm *goja.Runtime, output map[string]interface{}) (string, error) {
	var data interface{}
	if err := json.Unmarshal([]byte(template), &data); err != nil {
		return "", fmt.Errorf("invalid template JSON: %w", err)
	}

	var replace func(interface{}) (interface{}, error)
	replace = func(node interface{}) (interface{}, error) {
		switch v := node.(type) {
		case string:
			// find all matches in this string
			matches := placeholderRe.FindAllStringSubmatchIndex(v, -1)
			if len(matches) == 0 {
				return v, nil
			}

			trimmed := strings.TrimSpace(v)

			// If single placeholder and it spans the whole trimmed string => replace with native type
			if len(matches) == 1 {
				start, end := matches[0][0], matches[0][1]
				// Check if trimmed string exactly equals the match substring
				if strings.TrimSpace(v[start:end]) == trimmed && trimmed == v[start:end] {
					// capture group for expr index: matches[0][2:4]
					groupStart, groupEnd := matches[0][2], matches[0][3]
					expr := strings.TrimSpace(v[groupStart:groupEnd])
					// ensure expr has no surrounding whitespace
					res, err := evalExpression(vm, expr, output)
					if err != nil {
						// leave as-is if eval fails
						return v, nil
					}
					return res, nil
				}
			}

			// Otherwise we must build a string with inline replacements.
			var b strings.Builder
			last := 0
			for _, m := range matches {
				start, end := m[0], m[1]
				groupStart, groupEnd := m[2], m[3]

				// append text before match
				if start > last {
					b.WriteString(v[last:start])
				}

				expr := strings.TrimSpace(v[groupStart:groupEnd])
				res, err := evalExpression(vm, expr, output)
				if err != nil {
					// on error, keep the original placeholder text
					b.WriteString(v[start:end])
				} else {
					// if result is string keep raw, otherwise marshal non-strings to compact JSON
					switch rv := res.(type) {
					case string:
						b.WriteString(rv)
					default:
						mb, marshalErr := json.Marshal(rv)
						if marshalErr != nil {
							// fallback to fmt.Sprint if marshal fails
							b.WriteString(fmt.Sprint(rv))
						} else {
							b.Write(mb)
						}
					}
				}
				last = end
			}
			// append remainder
			if last < len(v) {
				b.WriteString(v[last:])
			}
			return b.String(), nil

		case map[string]interface{}:
			for k, vv := range v {
				newV, err := replace(vv)
				if err != nil {
					return nil, err
				}
				v[k] = newV
			}
			return v, nil

		case []interface{}:
			for i, vv := range v {
				newV, err := replace(vv)
				if err != nil {
					return nil, err
				}
				v[i] = newV
			}
			return v, nil

		default:
			return v, nil
		}
	}

	outData, err := replace(data)
	if err != nil {
		return "", err
	}

	outBytes, err := json.Marshal(outData)
	if err != nil {
		return "", fmt.Errorf("failed to marshal processed template: %w", err)
	}
	return string(outBytes), nil
}

func evalExpression(vm *goja.Runtime, expr string, output map[string]interface{}) (interface{}, error) {
	clean := strings.TrimPrefix(expr, "$")

	if strings.HasPrefix(clean, "input.") {
		path := strings.TrimPrefix(clean, "input.")
		val, found := getByPath(output, path)
		if !found {
			return nil, fmt.Errorf("key not found: %s", path)
		}
		return val, nil
	}

	// fallback to Goja evaluation
	jsExpr := strings.ReplaceAll(clean, "$input", "input")
	v, err := vm.RunString(jsExpr)
	if err != nil {
		return nil, err
	}
	if goja.IsUndefined(v) {
		return nil, fmt.Errorf("key not found in: %s", expr)
	}
	return v.Export(), nil
}

func getByPath(data interface{}, path string) (interface{}, bool) {
	parts := regexp.MustCompile(`\.|\[|\]`).Split(path, -1)
	for i := 0; i < len(parts); {
		if parts[i] == "" {
			i++
			continue
		}
		switch v := data.(type) {
		case map[string]interface{}:
			if val, ok := v[parts[i]]; ok {
				data = val
				i++
			} else {
				return nil, false
			}
		case []interface{}:
			idx, err := strconv.Atoi(parts[i])
			if err != nil || idx < 0 || idx >= len(v) {
				return nil, false
			}
			data = v[idx]
			i++
		default:
			return nil, false
		}
	}
	return data, true
}

// deepSearch recursively finds the first occurrence of a key
func deepSearch(data interface{}, target string) (interface{}, bool) {
	//current := utils.NormalizeMapTypes(data)
	switch v := data.(type) {
	case map[string]interface{}:
		for k, val := range v {
			if k == target {
				return val, true
			}
			if foundVal, found := deepSearch(val, target); found {
				return foundVal, true
			}
		}
	case []interface{}:
		for _, item := range v {
			if foundVal, found := deepSearch(item, target); found {
				return foundVal, true
			}
		}
	}
	return nil, false
}
