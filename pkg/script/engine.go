package script

import (
	"encoding/json"
	"fmt"
	"github.com/dop251/goja"
	"log"
	"strings"
	"sync"
	"time"
)

// Engine handles script execution with proper sandboxing
type Engine struct {
	vmPool sync.Pool
}

// NewEngine creates a new script engine
func NewEngine() *Engine {
	return &Engine{
		vmPool: sync.Pool{
			New: func() interface{} {
				vm := goja.New()
				addUtils(vm)
				return vm
			},
		},
	}
}

// Execute executes a script with the given input data
func (e *Engine) Execute(code string, input map[string]interface{}) (interface{}, error) {
	vm := e.vmPool.Get().(*goja.Runtime)
	defer e.vmPool.Put(vm)

	// Reset the VM
	vm = goja.New()
	addUtils(vm)

	// Set up the VM with input
	if err := vm.Set("input", input); err != nil {
		return nil, fmt.Errorf("failed to set input: %v", err)
	}

	// Execute the script
	val, err := vm.RunString(code)
	if err != nil {
		return nil, fmt.Errorf("script execution error: %v", err)
	}

	// Get the result
	if goja.IsUndefined(val) || goja.IsNull(val) {
		if lastVal := vm.Get("__last__"); !goja.IsUndefined(lastVal) {
			return lastVal.Export(), nil
		}
		return nil, nil
	}

	return val.Export(), nil
}

// addUtils adds utility functions to the VM
func addUtils(vm *goja.Runtime) {
	// Console logging
	vm.Set("console", map[string]interface{}{
		"log": func(call goja.FunctionCall) goja.Value {
			args := make([]interface{}, len(call.Arguments))
			for i, v := range call.Arguments {
				args[i] = v.Export()
			}
			log.Println(args...)
			return goja.Undefined()
		},
	})

	// JSON utilities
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

	// Date utilities
	vm.Set("Date", map[string]interface{}{
		"now": func() int64 {
			return time.Now().UnixNano() / int64(time.Millisecond)
		},
		"format": func(format string, timestamp int64) string {
			t := time.Unix(0, timestamp*int64(time.Millisecond))
			return t.Format(format)
		},
	})

	// Math utilities
	vm.Set("Math", map[string]interface{}{
		"sum": func(args ...float64) float64 {
			var sum float64
			for _, n := range args {
				sum += n
			}
			return sum
		},
		"avg": func(args ...float64) float64 {
			if len(args) == 0 {
				return 0
			}
			var sum float64
			for _, n := range args {
				sum += n
			}
			return sum / float64(len(args))
		},
		"min": func(args ...float64) float64 {
			if len(args) == 0 {
				return 0
			}
			min := args[0]
			for _, n := range args[1:] {
				if n < min {
					min = n
				}
			}
			return min
		},
		"max": func(args ...float64) float64 {
			if len(args) == 0 {
				return 0
			}
			max := args[0]
			for _, n := range args[1:] {
				if n > max {
					max = n
				}
			}
			return max
		},
	})

	// String utilities
	vm.Set("String", map[string]interface{}{
		"toUpperCase": func(s string) string {
			return strings.ToUpper(s)
		},
		"toLowerCase": func(s string) string {
			return strings.ToLower(s)
		},
		"trim": func(s string) string {
			return strings.TrimSpace(s)
		},
		"substring": func(s string, start, end int) string {
			if start < 0 {
				start = 0
			}
			if end > len(s) {
				end = len(s)
			}
			if start > end {
				return ""
			}
			return s[start:end]
		},
	})

	// Array utilities
	vm.Set("Array", map[string]interface{}{
		"sum": func(arr []interface{}) float64 {
			var sum float64
			for _, v := range arr {
				if n, ok := v.(float64); ok {
					sum += n
				}
			}
			return sum
		},
		"avg": func(arr []interface{}) float64 {
			if len(arr) == 0 {
				return 0
			}
			// Get the sum function from the VM
			sumFn, _ := goja.AssertFunction(vm.Get("Array").ToObject(vm).Get("sum"))
			sumVal, _ := sumFn(goja.Undefined(), vm.ToValue(arr))
			return sumVal.ToFloat() / float64(len(arr))
		},
		"map": func(arr []interface{}, fn func(interface{}) interface{}) []interface{} {
			result := make([]interface{}, len(arr))
			for i, v := range arr {
				result[i] = fn(v)
			}
			return result
		},
		"filter": func(arr []interface{}, fn func(interface{}) bool) []interface{} {
			var result []interface{}
			for _, v := range arr {
				if fn(v) {
					result = append(result, v)
				}
			}
			return result
		},
	})

	// Variables (persistent across script executions)
	variables := make(map[string]interface{})
	vm.Set("Vars", map[string]interface{}{
		"set": func(key string, value interface{}) {
			variables[key] = value
		},
		"get": func(key string) interface{} {
			return variables[key]
		},
		"delete": func(key string) {
			delete(variables, key)
		},
		"clear": func() {
			variables = make(map[string]interface{})
		},
	})
}
