// Command specgen emits the HTTP reference from routes.json and protobuf descriptors.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	_ "github.com/99xiangqin/dating-app-server/internal/domains"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

type route struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Domain      string `json:"domain"`
	RPCMethod   string `json:"rpcMethod"`
	Public      bool   `json:"public"`
	Admin       bool   `json:"admin"`
	Idempotency bool   `json:"idempotency"`
}

type object = map[string]any

func main() {
	if err := generate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate() error {
	content, err := os.ReadFile("api/routes.json")
	if err != nil {
		return err
	}
	var routes []route
	if err := json.Unmarshal(content, &routes); err != nil {
		return err
	}

	methods := make(map[string]protoreflect.MethodDescriptor)
	messages := make(map[string]protoreflect.MessageDescriptor)
	for _, r := range routes {
		parts := strings.Split(strings.TrimPrefix(r.RPCMethod, "/"), "/")
		if len(parts) != 2 {
			return fmt.Errorf("invalid RPC method %q", r.RPCMethod)
		}
		descriptor, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(parts[0]))
		if err != nil {
			return err
		}
		service, ok := descriptor.(protoreflect.ServiceDescriptor)
		if !ok {
			return fmt.Errorf("not a service: %s", parts[0])
		}
		method := service.Methods().ByName(protoreflect.Name(parts[1]))
		if method == nil {
			return fmt.Errorf("unknown method %s", r.RPCMethod)
		}
		methods[r.RPCMethod] = method
		collectMessages(messages, method.Input())
		collectMessages(messages, method.Output())
	}

	schemas := object{}
	for name, message := range messages {
		properties := object{}
		fields := message.Fields()
		for i := 0; i < fields.Len(); i++ {
			field := fields.Get(i)
			properties[field.JSONName()] = fieldSchema(field)
		}
		schemas[name] = object{"type": "object", "properties": properties, "additionalProperties": false}
	}
	paths := object{}
	for _, r := range routes {
		method := methods[r.RPCMethod]
		parameters := []object{{"name": "X-Request-ID", "in": "header", "required": false, "schema": object{"type": "string"}}}
		if r.Idempotency {
			parameters = append(parameters, object{"name": "Idempotency-Key", "in": "header", "required": true, "schema": object{"type": "string", "minLength": 1, "maxLength": 128}})
		}
		security := []object{}
		if !r.Public {
			security = append(security, object{"bearerAuth": []string{}})
		}
		responses := object{"200": object{"description": "Implemented operation response", "content": object{"application/json": object{"schema": messageSchema(method.Output())}}}}
		for code, description := range map[string]string{"400": "Invalid request", "401": "Authentication required", "403": "Insufficient permissions", "413": "Request too large", "429": "Rate limited", "501": "Business operation is intentionally unimplemented", "503": "Required service unavailable"} {
			responses[code] = object{"description": description}
		}
		paths[r.Path] = object{strings.ToLower(r.Method): object{
			"operationId":   r.Domain + string(method.Name()),
			"summary":       string(method.Name()),
			"tags":          []string{r.Domain},
			"parameters":    parameters,
			"security":      security,
			"x-grpc-method": r.RPCMethod,
			"x-admin-only":  r.Admin,
			"requestBody":   object{"required": true, "content": object{"application/json": object{"schema": messageSchema(method.Input())}}},
			"responses":     responses,
		}}
	}
	spec := object{
		"openapi":    "3.1.0",
		"info":       object{"title": "99相亲服务端 API", "version": "0.1.0", "description": "Infrastructure scaffold. Business RPC handlers return Unimplemented (HTTP 501). Requests and successful responses use protobuf JSON. Identity is derived from the verified bearer token. Admin endpoints are served by admin-api."},
		"servers":    []object{{"url": "http://localhost:8080", "description": "Local app-api"}},
		"paths":      paths,
		"components": object{"securitySchemes": object{"bearerAuth": object{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}}, "schemas": schemas},
	}
	encoded, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile("api/openapi.json", append(encoded, '\n'), 0644); err != nil {
		return err
	}
	return os.WriteFile("api/dating.api", []byte(apiDSL(routes, methods, messages)), 0644)
}

func collectMessages(messages map[string]protoreflect.MessageDescriptor, message protoreflect.MessageDescriptor) {
	name := string(message.FullName())
	if name == "google.protobuf.Timestamp" || messages[name] != nil {
		return
	}
	messages[name] = message
	for i := 0; i < message.Fields().Len(); i++ {
		if nested := message.Fields().Get(i).Message(); nested != nil {
			collectMessages(messages, nested)
		}
	}
}

func messageSchema(message protoreflect.MessageDescriptor) object {
	if message.FullName() == "google.protobuf.Timestamp" {
		return object{"type": "string", "format": "date-time"}
	}
	return object{"$ref": "#/components/schemas/" + string(message.FullName())}
}

func fieldSchema(field protoreflect.FieldDescriptor) object {
	var schema object
	switch field.Kind() {
	case protoreflect.MessageKind:
		schema = messageSchema(field.Message())
	case protoreflect.BoolKind:
		schema = object{"type": "boolean"}
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		schema = object{"type": "string", "pattern": "^[0-9]+$", "description": "Unsigned 64-bit integer encoded as decimal text by ProtoJSON."}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		schema = object{"type": "string", "pattern": "^-?[0-9]+$"}
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		schema = object{"type": "integer", "minimum": 0, "maximum": 4294967295}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		schema = object{"type": "integer", "format": "int32"}
	case protoreflect.EnumKind:
		values := []string{}
		for i := 0; i < field.Enum().Values().Len(); i++ {
			values = append(values, string(field.Enum().Values().Get(i).Name()))
		}
		schema = object{"type": "string", "enum": values}
	default:
		schema = object{"type": "string"}
	}
	if field.IsList() {
		return object{"type": "array", "items": schema}
	}
	return schema
}

func typeName(message protoreflect.MessageDescriptor) string {
	parts := strings.Split(string(message.FullName()), ".")
	for index, part := range parts {
		parts[index] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

func apiDSL(routes []route, methods map[string]protoreflect.MethodDescriptor, messages map[string]protoreflect.MessageDescriptor) string {
	var output strings.Builder
	output.WriteString("// Generated by go run ./api/specgen. Contract reference for the descriptor-driven gateway.\nsyntax = \"v1\"\n\ninfo (\n\ttitle: \"99相亲 API\"\n\tdesc: \"Business operations return HTTP 501 until implemented.\"\n\tversion: \"0.1.0\"\n)\n\n")
	names := make([]string, 0, len(messages))
	for name := range messages {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		message := messages[name]
		fmt.Fprintf(&output, "type %s {\n", typeName(message))
		for i := 0; i < message.Fields().Len(); i++ {
			field := message.Fields().Get(i)
			fieldType := "string"
			switch field.Kind() {
			case protoreflect.MessageKind:
				if field.Message().FullName() != "google.protobuf.Timestamp" {
					fieldType = typeName(field.Message())
				}
			case protoreflect.BoolKind:
				fieldType = "bool"
			case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
				fieldType = "uint32"
			}
			if field.IsList() {
				fieldType = "[]" + fieldType
			}
			jsonName := field.JSONName()
			goName := strings.ToUpper(jsonName[:1]) + jsonName[1:]
			fmt.Fprintf(&output, "\t%s %s `json:\"%s,optional\"`\n", goName, fieldType, jsonName)
		}
		output.WriteString("}\n\n")
	}
	for _, r := range routes {
		method := methods[r.RPCMethod]
		output.WriteString("@server (\n")
		fmt.Fprintf(&output, "\tgroup: %s\n", r.Domain)
		if !r.Public {
			output.WriteString("\tjwt: Auth\n")
		}
		if r.Admin {
			output.WriteString("\tmiddleware: AdminAuth\n")
		}
		output.WriteString(")\nservice dating-api {\n")
		fmt.Fprintf(&output, "\t@handler %s%s\n\t%s %s (%s) returns (%s)\n", r.Domain, method.Name(), strings.ToLower(r.Method), r.Path, typeName(method.Input()), typeName(method.Output()))
		output.WriteString("}\n\n")
	}
	return output.String()
}
