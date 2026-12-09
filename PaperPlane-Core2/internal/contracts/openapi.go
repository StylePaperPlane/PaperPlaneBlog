package contracts

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

type schemaMap = map[string]any
type schemaBuilder struct{ names map[reflect.Type]string }

func (b schemaBuilder) schema(t reflect.Type, root bool) (schemaMap, error) {
	if t == nil {
		return schemaMap{"type": "string", "format": "binary"}, nil
	}
	if name := b.names[t]; name != "" && !root {
		return schemaMap{"$ref": "#/components/schemas/" + name}, nil
	}
	switch t.Kind() {
	case reflect.Pointer:
		inner, e := b.schema(t.Elem(), false)
		return schemaMap{"anyOf": []any{inner, schemaMap{"type": "null"}}}, e
	case reflect.String:
		return schemaMap{"type": "string"}, nil
	case reflect.Int, reflect.Int64:
		return schemaMap{"type": "integer", "format": "int64"}, nil
	case reflect.Bool:
		return schemaMap{"type": "boolean"}, nil
	case reflect.Interface:
		return schemaMap{"type": "null"}, nil // only nil response data is part of this contract
	case reflect.Slice:
		items, e := b.schema(t.Elem(), false)
		return schemaMap{"type": "array", "items": items}, e
	case reflect.Struct:
		props := schemaMap{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.Anonymous {
				inner, e := b.schema(f.Type, true)
				if e != nil {
					return nil, e
				}
				for k, v := range inner["properties"].(schemaMap) {
					props[k] = v
				}
				required = append(required, inner["required"].([]string)...)
				continue
			}
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "" || tag[0] == "-" {
				return nil, fmt.Errorf("contract field %s.%s needs an explicit JSON name", t.Name(), f.Name)
			}
			field, e := b.schema(f.Type, false)
			if e != nil {
				return nil, e
			}
			if format := f.Tag.Get("format"); format != "" {
				field["format"] = format
			}
			if strings.HasSuffix(f.Name, "Time") {
				timeSchema := field
				if f.Type.Kind() == reflect.Pointer {
					timeSchema = field["anyOf"].([]any)[0].(schemaMap)
				}
				timeSchema["pattern"] = `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`
				timeSchema["description"] = "Asia/Shanghai wall clock: YYYY-MM-DD HH:mm:ss"
			}
			if enum := f.Tag.Get("enum"); enum != "" {
				values := []any{}
				base := f.Type
				if base.Kind() == reflect.Pointer {
					base = base.Elem()
					values = append(values, nil)
				}
				for _, v := range strings.Split(enum, ",") {
					if base.Kind() == reflect.Int {
						n, e := strconv.Atoi(v)
						if e != nil {
							return nil, e
						}
						values = append(values, n)
					} else {
						values = append(values, v)
					}
				}
				field["enum"] = values
			}
			props[tag[0]] = field
			if !strings.Contains(f.Tag.Get("json"), ",omitempty") {
				required = append(required, tag[0])
			}
		}
		return schemaMap{"type": "object", "properties": props, "required": required, "additionalProperties": false}, nil
	default:
		return nil, fmt.Errorf("unsupported contract type %s", t)
	}
}
func OpenAPI() ([]byte, error) {
	if e := ValidateOperations(Operations()); e != nil {
		return nil, e
	}
	types := map[string]reflect.Type{
		"NoteSummary": reflect.TypeFor[NoteSummary](), "NoteDetail": reflect.TypeFor[NoteDetail](),
		"CreateNoteRequest": reflect.TypeFor[CreateNoteRequest](), "PatchNoteRequest": reflect.TypeFor[PatchNoteRequest](), "SearchNotesRequest": reflect.TypeFor[SearchNotesRequest](),
		"NoteListResponse": reflect.TypeFor[PagedEnvelope[NoteSummary]](), "NoteDetailResponse": reflect.TypeFor[Envelope[NoteDetail]](), "EmptyResponse": reflect.TypeFor[Envelope[any]](),
		"ErrorResponse": reflect.TypeFor[ErrorResponse](), "ProtectionResponse": reflect.TypeFor[ProtectionResponse](),
	}
	for name, t := range resourceTypes() {
		types[name] = t
	}
	b := schemaBuilder{names: map[reflect.Type]string{}}
	for name, t := range types {
		b.names[t] = name
	}
	schemas := schemaMap{}
	for name, t := range types {
		s, e := b.schema(t, true)
		if e != nil {
			return nil, e
		}
		schemas[name] = s
	}
	paths := schemaMap{}
	for _, op := range Operations() {
		response, e := b.schema(op.Response, false)
		if e != nil {
			return nil, e
		}
		headers := schemaMap{"X-Request-ID": schemaMap{"description": "Server-generated diagnostic correlation ID", "schema": schemaMap{"type": "string"}}}
		responseMedia := "application/json"
		if op.BinaryResponse {
			responseMedia = "*/*"
		}
		responses := schemaMap{"200": schemaMap{"description": "Success", "headers": headers, "content": schemaMap{responseMedia: schemaMap{"schema": response}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "429", "500", "503"} {
			failure := schemaMap{"oneOf": []any{schemaMap{"$ref": "#/components/schemas/ErrorResponse"}, schemaMap{"$ref": "#/components/schemas/ProtectionResponse"}}}
			responses[status] = schemaMap{"description": "Request rejected; correlate via X-Request-ID", "headers": headers, "content": schemaMap{"application/json": schemaMap{"schema": failure}}}
		}
		operation := schemaMap{"operationId": op.ID, "responses": responses}
		if op.Access == AdminAccess {
			operation["security"] = []any{schemaMap{"bearerAuth": []any{}}}
		}
		if op.Request != nil {
			schema, e := b.schema(op.Request, false)
			if e != nil {
				return nil, e
			}
			media := op.RequestMedia
			if media == "" {
				media = "application/json"
			}
			operation["requestBody"] = schemaMap{"required": true, "content": schemaMap{media: schemaMap{"schema": schema}}}
		}
		parameters := []any{}
		if strings.Contains(op.Path, "{id}") {
			parameters = append(parameters, schemaMap{"name": "id", "in": "path", "required": true, "schema": schemaMap{"type": "integer", "minimum": 1}})
		}
		if strings.Contains(op.Path, "{level}") {
			parameters = append(parameters, schemaMap{"name": "level", "in": "path", "required": true, "schema": schemaMap{"type": "integer", "enum": []int{1, 2}}})
		}
		if strings.Contains(op.Path, "{filename}") {
			parameters = append(parameters, schemaMap{"name": "filename", "in": "path", "required": true, "schema": schemaMap{"type": "string"}})
		}
		for _, name := range op.Query {
			parameters = append(parameters, schemaMap{"name": name, "in": "query", "schema": schemaMap{"type": "string"}})
		}
		if op.Paged {
			for _, name := range []string{"page", "pageSize"} {
				limit := 100000
				if name == "pageSize" {
					limit = 100
				}
				parameters = append(parameters, schemaMap{"name": name, "in": "query", "schema": schemaMap{"type": "integer", "minimum": 1, "maximum": limit}})
			}
		}
		if len(parameters) > 0 {
			operation["parameters"] = parameters
		}
		if paths[op.Path] == nil {
			paths[op.Path] = schemaMap{}
		}
		paths[op.Path].(schemaMap)[strings.ToLower(op.Method)] = operation
	}
	doc := schemaMap{"openapi": "3.1.1", "info": schemaMap{"title": "PaperPlane Core2", "version": "2.0.0", "description": "Generated from Go contracts. Times use YYYY-MM-DD HH:mm:ss in Asia/Shanghai. All /api/v2 routes. Creation/update times are server-owned. Tag creation uses explicit tagKey and fatherTag only for level 2. Binary downloads retain the stored image content type. PATCH null leaves a field unchanged."}, "paths": paths, "components": schemaMap{"schemas": schemas, "securitySchemes": schemaMap{"bearerAuth": schemaMap{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}}}}
	data, e := json.MarshalIndent(doc, "", "  ")
	return append(data, '\n'), e
}
