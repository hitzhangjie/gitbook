package book

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// LoadRawConfig reads book.json into a generic map so unknown fields are
// preserved when the configuration is edited and written back. Numbers are
// kept as json.Number to avoid losing integer formatting.
func LoadRawConfig(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var doc map[string]interface{}
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("failed to parse book.json: %w", err)
	}
	if doc == nil {
		doc = map[string]interface{}{}
	}
	return doc, nil
}

// SaveRawConfig writes a generic configuration map back to book.json as
// indented JSON.
func SaveRawConfig(path string, doc map[string]interface{}) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	mode := os.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, data, mode)
}

// GetPath returns the value at a dot-separated path such as
// "pluginsConfig.plantuml.enabled" or "plugins.0".
func GetPath(doc map[string]interface{}, path string) (interface{}, bool, error) {
	parts, err := splitConfigPath(path)
	if err != nil {
		return nil, false, err
	}

	var current interface{} = doc
	for _, part := range parts {
		switch node := current.(type) {
		case map[string]interface{}:
			value, ok := node[part]
			if !ok {
				return nil, false, nil
			}
			current = value
		case []interface{}:
			idx, err := parseArrayIndex(part, len(node), false)
			if err != nil {
				return nil, false, err
			}
			current = node[idx]
		default:
			return nil, false, nil
		}
	}
	return current, true, nil
}

// SetPath sets the value at a dot-separated path, creating intermediate
// objects as needed. Existing arrays can be traversed with numeric indexes.
func SetPath(doc map[string]interface{}, path string, value interface{}) error {
	parts, err := splitConfigPath(path)
	if err != nil {
		return err
	}
	_, err = setConfigPathValue(doc, parts, value)
	return err
}

// UnsetPath removes the value at a dot-separated path. It reports whether a
// value was actually removed.
func UnsetPath(doc map[string]interface{}, path string) (bool, error) {
	parts, err := splitConfigPath(path)
	if err != nil {
		return false, err
	}
	_, removed, err := unsetConfigPathValue(doc, parts)
	return removed, err
}

func splitConfigPath(path string) ([]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("config path must not be empty")
	}
	parts := strings.Split(path, ".")
	for _, part := range parts {
		if part == "" {
			return nil, fmt.Errorf("invalid config path %q", path)
		}
	}
	return parts, nil
}

func parseArrayIndex(part string, length int, allowAppend bool) (int, error) {
	idx, err := strconv.Atoi(part)
	if err != nil || idx < 0 {
		return 0, fmt.Errorf("invalid array index %q", part)
	}
	if idx < length {
		return idx, nil
	}
	if allowAppend && idx == length {
		return idx, nil
	}
	return 0, fmt.Errorf("array index %d out of range (length %d)", idx, length)
}

func setConfigPathValue(node interface{}, parts []string, value interface{}) (interface{}, error) {
	part := parts[0]
	last := len(parts) == 1

	switch n := node.(type) {
	case map[string]interface{}:
		if last {
			n[part] = value
			return n, nil
		}
		child, ok := n[part]
		if !ok || child == nil {
			child = newConfigContainer(parts[1])
		}
		updated, err := setConfigPathValue(child, parts[1:], value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part, err)
		}
		n[part] = updated
		return n, nil
	case []interface{}:
		idx, err := parseArrayIndex(part, len(n), last)
		if err != nil {
			return nil, err
		}
		if last {
			if idx == len(n) {
				return append(n, value), nil
			}
			n[idx] = value
			return n, nil
		}
		if idx == len(n) {
			return nil, fmt.Errorf("array index %d out of range (length %d)", idx, len(n))
		}
		updated, err := setConfigPathValue(n[idx], parts[1:], value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part, err)
		}
		n[idx] = updated
		return n, nil
	default:
		return nil, fmt.Errorf("cannot set %q: parent is %s, not an object or array", part, jsonTypeName(node))
	}
}

func newConfigContainer(nextPart string) interface{} {
	if idx, err := strconv.Atoi(nextPart); err == nil && idx >= 0 {
		return []interface{}{}
	}
	return map[string]interface{}{}
}

func unsetConfigPathValue(node interface{}, parts []string) (interface{}, bool, error) {
	part := parts[0]
	last := len(parts) == 1

	switch n := node.(type) {
	case map[string]interface{}:
		child, ok := n[part]
		if !ok {
			return n, false, nil
		}
		if last {
			delete(n, part)
			return n, true, nil
		}
		updated, removed, err := unsetConfigPathValue(child, parts[1:])
		if err != nil || !removed {
			return n, removed, err
		}
		n[part] = updated
		return n, true, nil
	case []interface{}:
		idx, err := parseArrayIndex(part, len(n), false)
		if err != nil {
			return n, false, err
		}
		if last {
			return append(n[:idx], n[idx+1:]...), true, nil
		}
		updated, removed, err := unsetConfigPathValue(n[idx], parts[1:])
		if err != nil || !removed {
			return n, removed, err
		}
		n[idx] = updated
		return n, true, nil
	default:
		return node, false, nil
	}
}

func jsonTypeName(v interface{}) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number, float64, int, int64:
		return "number"
	case []interface{}:
		return "array"
	case map[string]interface{}:
		return "object"
	default:
		return fmt.Sprintf("%T", v)
	}
}
