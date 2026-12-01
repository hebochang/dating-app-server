package domains

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestAllPublishedRoutesReturnUnimplemented(t *testing.T) {
	contents, err := os.ReadFile("../../api/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var routes []struct {
		Domain    string `json:"domain"`
		RPCMethod string `json:"rpcMethod"`
	}
	if err := json.Unmarshal(contents, &routes); err != nil {
		t.Fatal(err)
	}
	groups := map[string][]string{
		"account":      {"account", "profile", "discovery"},
		"interaction":  {"interaction", "inbox", "game"},
		"verification": {"verification", "moderation"},
	}
	connections := make(map[string]*grpc.ClientConn)
	for group, domainNames := range groups {
		server := grpc.NewServer()
		if err := Register(server, group); err != nil {
			t.Fatal(err)
		}
		services := server.GetServiceInfo()
		if len(services) != len(domainNames) {
			t.Fatalf("%s has %d services, want %d", group, len(services), len(domainNames))
		}
		listener := bufconn.Listen(1024 * 1024)
		go func() { _ = server.Serve(listener) }()
		t.Cleanup(server.Stop)
		connection, err := grpc.NewClient("passthrough:///"+group, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = connection.Close() })
		for _, domain := range domainNames {
			connections[domain] = connection
		}
	}

	for _, route := range routes {
		t.Run(route.RPCMethod, func(t *testing.T) {
			parts := strings.Split(strings.TrimPrefix(route.RPCMethod, "/"), "/")
			if len(parts) != 2 {
				t.Fatalf("invalid method %q", route.RPCMethod)
			}
			descriptor, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(parts[0]))
			if err != nil {
				t.Fatal(err)
			}
			service, ok := descriptor.(protoreflect.ServiceDescriptor)
			if !ok {
				t.Fatalf("%q is not a service", parts[0])
			}
			method := service.Methods().ByName(protoreflect.Name(parts[1]))
			if method == nil {
				t.Fatalf("method %q is missing", parts[1])
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			connection := connections[route.Domain]
			if connection == nil {
				t.Fatalf("no RPC group for %s", route.Domain)
			}
			err = connection.Invoke(ctx, route.RPCMethod, dynamicpb.NewMessage(method.Input()), dynamicpb.NewMessage(method.Output()))
			// A missing service/method also returns Unimplemented. Check the domain handler's response.
			want := route.Domain + "." + parts[1] + " is not implemented"
			if status.Code(err) != codes.Unimplemented || status.Convert(err).Message() != want {
				t.Fatalf("got %v, want domain handler response %q", err, want)
			}
		})
	}
}

func TestRegisterRejectsUnknownDomain(t *testing.T) {
	server := grpc.NewServer()
	t.Cleanup(server.Stop)
	if err := Register(server, "unknown"); err == nil {
		t.Fatal("unknown domain was accepted")
	}
}
