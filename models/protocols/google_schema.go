package protocols

import (
	"bytes"
	"encoding/json"
	"strings"
)

func googleSchema(schema map[string]any) map[string]any {
	if schema == nil {
		return nil
	}
	data, err := json.Marshal(schema)
	if err != nil {
		return schema
	}
	var copy map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&copy) != nil {
		return schema
	}
	normalizeGoogleSchema(copy, "#", false)
	return copy
}

func normalizeGoogleSchema(node any, target string, safe bool) {
	if items, ok := node.([]any); ok {
		for _, child := range items {
			normalizeGoogleSchema(child, target, safe)
		}
		return
	}
	schema, ok := node.(map[string]any)
	if !ok {
		return
	}
	if !safe && (schema["$ref"] == target || schema["$ref"] == "#") {
		clear(schema)
		return
	}
	for _, bound := range []string{"minimum", "maximum"} {
		key := "exclusive" + strings.ToUpper(bound[:1]) + bound[1:]
		if exclusive, ok := schema[key].(bool); ok {
			delete(schema, key)
			if limit, numeric := schema[bound].(json.Number); exclusive && numeric {
				schema[key] = limit
				delete(schema, bound)
			}
		}
	}
	if tuple, ok := schema["items"].([]any); ok {
		schema["prefixItems"] = tuple
		delete(schema, "items")
		if extra, ok := schema["additionalItems"]; ok {
			schema["items"] = extra
			delete(schema, "additionalItems")
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	required := map[string]bool{}
	if names, ok := schema["required"].([]any); ok && properties != nil {
		filtered := names[:0]
		for _, value := range names {
			name, ok := value.(string)
			if _, exists := properties[name]; ok && exists {
				required[name] = true
				filtered = append(filtered, name)
			}
		}
		schema["required"] = filtered
	}
	for key, value := range schema {
		switch key {
		case "default", "examples", "const", "enum", "dependentRequired":
			continue
		case "properties", "patternProperties", "definitions", "$defs", "dependencies", "dependentSchemas":
			children, _ := value.(map[string]any)
			for name, child := range children {
				if key == "definitions" || key == "$defs" {
					normalizeGoogleSchema(child, "#/"+key+"/"+name, false)
				} else {
					normalizeGoogleSchema(child, target, safe || key == "properties" && !required[name])
				}
			}
		case "items":
			n, _ := schema["minItems"].(json.Number)
			minimum, _ := n.Float64()
			normalizeGoogleSchema(value, target, safe || minimum <= 0)
		default:
			normalizeGoogleSchema(value, target, safe)
		}
	}
}
