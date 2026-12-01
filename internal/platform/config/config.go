package config

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
)

// rpcDomains maps the service identities used for discovery and mutual TLS
// to the protobuf domains hosted on each listener.
var rpcDomains = map[string][]string{
	"account":      {"account", "profile", "discovery"},
	"interaction":  {"interaction", "inbox", "game"},
	"verification": {"verification", "moderation"},
}

func DomainsForRPC(group string) []string {
	return slices.Clone(rpcDomains[group])
}

func RPCGroup(domain string) string {
	for group, domains := range rpcDomains {
		if slices.Contains(domains, domain) {
			return group
		}
	}
	return ""
}

type Config struct {
	service.ServiceConf
	Role         string
	Domain       string `json:",optional"`
	HTTP         HTTP
	RPC          RPC
	Management   Listener
	Auth         Auth
	Security     Security
	Dependencies Dependencies
	Backends     map[string]zrpc.RpcClientConf `json:",optional"`
	Worker       Worker
	WebSocket    WebSocket
}

type Listener struct {
	Host string `json:",default=127.0.0.1"`
	Port int    `json:",default=9091"`
}

type HTTP struct {
	Host      string `json:",default=127.0.0.1"`
	Port      int    `json:",default=8080"`
	TimeoutMS int64  `json:",default=3000"`
	MaxBytes  int64  `json:",default=65536"`
}

type RPC struct {
	ListenOn string `json:",default=127.0.0.1:8081"`
}

type Auth struct {
	Required  bool   `json:",default=true"`
	Issuer    string `json:",default=99xiangqin"`
	Audience  string `json:",default=dating-app"`
	SecretEnv string `json:",default=APP_JWT_SECRET"`
}

type TLS struct {
	Enabled  bool   `json:",default=false"`
	CertFile string `json:",optional"`
	KeyFile  string `json:",optional"`
	CAFile   string `json:",optional"`
}

type Security struct {
	ServiceTokenEnv string `json:",default=RPC_SHARED_SECRET"`
	TLS             TLS
}

type MySQL struct {
	Enabled           bool     `json:",default=false"`
	DSNEnv            string   `json:",default=MYSQL_DSN"`
	AdditionalDSNEnvs []string `json:",optional"`
	MaxOpen           int      `json:",default=20"`
	MaxIdle           int      `json:",default=5"`
}

type Redis struct {
	Enabled     bool     `json:",default=false"`
	Address     string   `json:",default=127.0.0.1:6379"`
	Addresses   []string `json:",optional"`
	Username    string   `json:",optional"`
	PasswordEnv string   `json:",default=REDIS_PASSWORD"`
	TLS         bool     `json:",default=false"`
}

type Kafka struct {
	Enabled     bool     `json:",default=false"`
	Brokers     []string `json:",optional"`
	Topic       string   `json:",default=dating.events"`
	UsernameEnv string   `json:",default=KAFKA_USERNAME"`
	PasswordEnv string   `json:",default=KAFKA_PASSWORD"`
	TLS         bool     `json:",default=false"`
}

type Dependencies struct {
	MySQL MySQL
	Redis Redis
	Kafka Kafka
}

type Worker struct {
	Kind    string `json:",default=outbox"`
	Enabled bool   `json:",default=false"`
}

type WebSocket struct {
	AllowedOrigins     []string `json:",optional"`
	MaxConnections     int      `json:",default=1000"`
	MaxMessageBytes    int64    `json:",default=16384"`
	HeartbeatSeconds   int      `json:",default=30"`
	AuthTimeoutSeconds int      `json:",default=5"`
}

func Load(path string) (Config, error) {
	var c Config
	if err := conf.Load(path, &c, conf.UseEnv()); err != nil {
		return c, err
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.Name == "" {
		return errors.New("Name is required")
	}
	switch c.Role {
	case "api", "admin", "websocket", "worker":
	case "rpc":
		if len(rpcDomains[c.Domain]) == 0 {
			return fmt.Errorf("unsupported RPC group %q", c.Domain)
		}
	default:
		return fmt.Errorf("unsupported role %q", c.Role)
	}
	if c.HTTP.Port < 1 || c.HTTP.Port > 65535 || c.Management.Port < 1 || c.Management.Port > 65535 {
		return errors.New("HTTP and Management ports must be in 1..65535")
	}
	if c.HTTP.MaxBytes < 1 || c.HTTP.TimeoutMS < 1 {
		return errors.New("HTTP body limit and timeout must be positive")
	}
	if !c.Auth.Required {
		return errors.New("Auth.Required must be true")
	}
	if len(os.Getenv(c.Security.ServiceTokenEnv)) < 32 {
		return fmt.Errorf("%s must contain at least 32 bytes", c.Security.ServiceTokenEnv)
	}
	if c.Role == "api" || c.Role == "admin" || c.Role == "websocket" {
		if len(os.Getenv(c.Auth.SecretEnv)) < 32 {
			return fmt.Errorf("%s must contain at least 32 bytes", c.Auth.SecretEnv)
		}
	}
	if c.Role == "admin" && c.Auth.Audience == "dating-app" {
		return errors.New("admin requires a separate JWT audience")
	}
	if c.WebSocket.MaxConnections < 1 || c.WebSocket.MaxMessageBytes < 1 || c.WebSocket.HeartbeatSeconds < 1 || c.WebSocket.AuthTimeoutSeconds < 1 {
		return errors.New("WebSocket limits must be positive")
	}
	if db := c.Dependencies.MySQL; db.Enabled {
		seen := make(map[string]bool)
		for _, key := range append([]string{db.DSNEnv}, db.AdditionalDSNEnvs...) {
			if key == "" || seen[key] {
				return errors.New("MySQL DSN environment keys must be nonempty and distinct")
			}
			if os.Getenv(key) == "" {
				return fmt.Errorf("%s is required", key)
			}
			seen[key] = true
		}
	}
	if c.Dependencies.MySQL.MaxOpen < 1 || c.Dependencies.MySQL.MaxIdle < 0 || c.Dependencies.MySQL.MaxIdle > c.Dependencies.MySQL.MaxOpen {
		return errors.New("invalid MySQL connection pool limits")
	}
	if c.Dependencies.Kafka.Enabled && len(c.Dependencies.Kafka.Brokers) == 0 {
		return errors.New("Kafka brokers are required")
	}
	if c.Worker.Enabled && c.Role == "worker" {
		if c.Worker.Kind != "outbox" {
			return errors.New("business consumers are unimplemented; keep Worker.Enabled=false")
		}
		if !c.Dependencies.MySQL.Enabled || !c.Dependencies.Kafka.Enabled {
			return errors.New("outbox worker requires MySQL and Kafka")
		}
	}
	if c.Mode == service.ProMode {
		if !c.Security.TLS.Enabled {
			return errors.New("production requires RPC mutual TLS")
		}
		if c.Dependencies.Redis.Enabled && !c.Dependencies.Redis.TLS {
			return errors.New("production Redis requires TLS")
		}
		if c.Dependencies.Kafka.Enabled && !c.Dependencies.Kafka.TLS {
			return errors.New("production Kafka requires TLS")
		}
	}
	if c.Security.TLS.Enabled && (c.Security.TLS.CAFile == "" || c.Security.TLS.CertFile == "" || c.Security.TLS.KeyFile == "") {
		return errors.New("RPC TLS requires CAFile, CertFile and KeyFile")
	}
	return nil
}
