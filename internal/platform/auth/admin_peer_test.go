package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func TestAdminPeerInterceptor(t *testing.T) {
	admin := &x509.Certificate{Raw: []byte("admin"), DNSNames: []string{"admin-api", "admin-api.dating.svc.cluster.local"}}
	app := &x509.Certificate{Raw: []byte("app"), DNSNames: []string{"app-api"}}
	commonNameOnly := &x509.Certificate{Raw: []byte("common-name"), Subject: pkix.Name{CommonName: "admin-api"}}
	lookalike := &x509.Certificate{Raw: []byte("lookalike"), DNSNames: []string{"admin-api.attacker.invalid", "*-api"}}
	verified := func(leaf *x509.Certificate) context.Context {
		return peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{
			HandshakeComplete: true, PeerCertificates: []*x509.Certificate{leaf}, VerifiedChains: [][]*x509.Certificate{{leaf}},
		}}})
	}
	for _, test := range []struct {
		name, method string
		ctx          context.Context
		allowed      bool
	}{
		{"admin workload", moderationReviewMethod, verified(admin), true},
		{"app workload", moderationReviewMethod, verified(app), false},
		{"no TLS peer", moderationReviewMethod, context.Background(), false},
		{"common name does not grant identity", moderationReviewMethod, verified(commonNameOnly), false},
		{"lookalike SAN", moderationReviewMethod, verified(lookalike), false},
		{"header cannot grant identity", moderationReviewMethod, metadata.NewIncomingContext(verified(app), metadata.Pairs("x-workload-id", "admin-api", "x-role", "admin")), false},
		{"other RPC passes through", "/dating.moderation.v1.ModerationService/SubmitReport", context.Background(), true},
		{"similar method passes through", "/dating.moderation.v1.ModerationService/ReviewOther", context.Background(), true},
		{"unverified client certificate", moderationReviewMethod, peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{HandshakeComplete: true, PeerCertificates: []*x509.Certificate{admin}}}}), false},
		{"verified CA does not grant leaf identity", moderationReviewMethod, peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{HandshakeComplete: true, PeerCertificates: []*x509.Certificate{app}, VerifiedChains: [][]*x509.Certificate{{app, admin}}}}}), false},
		{"different peer and verified leaf", moderationReviewMethod, peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{HandshakeComplete: true, PeerCertificates: []*x509.Certificate{app}, VerifiedChains: [][]*x509.Certificate{{admin}}}}}), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := false
			request := new(struct{})
			response, err := AdminPeerInterceptor()(test.ctx, request, &grpc.UnaryServerInfo{FullMethod: test.method}, func(ctx context.Context, actual any) (any, error) {
				called = true
				if actual != request {
					t.Fatal("interceptor changed the request")
				}
				return "handler-response", nil
			})
			if called != test.allowed {
				t.Fatalf("handler called=%v, want %v", called, test.allowed)
			}
			if test.allowed && (err != nil || response != "handler-response") {
				t.Fatalf("allowed request result=%v error=%v", response, err)
			}
			if !test.allowed && status.Code(err) != codes.PermissionDenied {
				t.Fatalf("denied request error=%v, want PermissionDenied", err)
			}
		})
	}
}
