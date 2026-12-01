package domains

import (
	"fmt"

	accountv1 "github.com/99xiangqin/dating-app-server/gen/dating/account/v1"
	discoveryv1 "github.com/99xiangqin/dating-app-server/gen/dating/discovery/v1"
	gamev1 "github.com/99xiangqin/dating-app-server/gen/dating/game/v1"
	inboxv1 "github.com/99xiangqin/dating-app-server/gen/dating/inbox/v1"
	interactionv1 "github.com/99xiangqin/dating-app-server/gen/dating/interaction/v1"
	moderationv1 "github.com/99xiangqin/dating-app-server/gen/dating/moderation/v1"
	profilev1 "github.com/99xiangqin/dating-app-server/gen/dating/profile/v1"
	verificationv1 "github.com/99xiangqin/dating-app-server/gen/dating/verification/v1"
	"github.com/99xiangqin/dating-app-server/internal/domains/account"
	"github.com/99xiangqin/dating-app-server/internal/domains/discovery"
	"github.com/99xiangqin/dating-app-server/internal/domains/game"
	"github.com/99xiangqin/dating-app-server/internal/domains/inbox"
	"github.com/99xiangqin/dating-app-server/internal/domains/interaction"
	"github.com/99xiangqin/dating-app-server/internal/domains/moderation"
	"github.com/99xiangqin/dating-app-server/internal/domains/profile"
	"github.com/99xiangqin/dating-app-server/internal/domains/verification"
	"github.com/99xiangqin/dating-app-server/internal/platform/config"
	"google.golang.org/grpc"
)

// Register binds all protobuf services owned by one physical RPC process.
func Register(server *grpc.Server, group string) error {
	domains := config.DomainsForRPC(group)
	if len(domains) == 0 {
		return fmt.Errorf("unknown RPC group %q", group)
	}
	for _, domain := range domains {
		if err := registerDomain(server, domain); err != nil {
			return err
		}
	}
	return nil
}

func registerDomain(server *grpc.Server, domain string) error {
	switch domain {
	case "account":
		accountv1.RegisterAccountServiceServer(server, &account.Server{})
	case "profile":
		profilev1.RegisterProfileServiceServer(server, &profile.Server{})
	case "discovery":
		discoveryv1.RegisterDiscoveryServiceServer(server, &discovery.Server{})
	case "interaction":
		interactionv1.RegisterInteractionServiceServer(server, &interaction.Server{})
	case "inbox":
		inboxv1.RegisterInboxServiceServer(server, &inbox.Server{})
	case "game":
		gamev1.RegisterGameServiceServer(server, &game.Server{})
	case "verification":
		verificationv1.RegisterVerificationServiceServer(server, &verification.Server{})
	case "moderation":
		moderationv1.RegisterModerationServiceServer(server, &moderation.Server{})
	default:
		return fmt.Errorf("unknown RPC domain %q", domain)
	}
	return nil
}
