package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/99xiangqin/dating-app-server/internal/domains"
	"github.com/99xiangqin/dating-app-server/internal/platform/auth"
	"github.com/99xiangqin/dating-app-server/internal/platform/config"
	"github.com/99xiangqin/dating-app-server/internal/platform/dependencies"
	"github.com/99xiangqin/dating-app-server/internal/platform/events"
	"github.com/99xiangqin/dating-app-server/internal/platform/health"
	"github.com/99xiangqin/dating-app-server/internal/platform/transport"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	zmetrics "github.com/zeromicro/go-zero/core/prometheus"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	path := flag.String("f", "/app/config.yaml", "service configuration")
	check := flag.Bool("check", false, "validate configuration and exit")
	flag.Parse()
	c, err := config.Load(*path)
	if err == nil && !*check {
		err = run(c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(c config.Config) error {
	// Serve only metrics on a private mux. The default mux also registers pprof.
	if c.Prometheus.Host != "" {
		listener, err := net.Listen("tcp", net.JoinHostPort(c.Prometheus.Host, strconv.Itoa(c.Prometheus.Port)))
		if err != nil {
			return err
		}
		mux := http.NewServeMux()
		mux.Handle("GET "+c.Prometheus.Path, promhttp.Handler())
		metrics := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 10 * time.Second}
		go func() { _ = metrics.Serve(listener) }()
		defer metrics.Close()
		c.Prometheus.Host = ""
		zmetrics.Enable()
	}
	c.DevServer.Enabled = false
	clients, err := dependencies.Open(c)
	if err != nil {
		return err
	}
	defer clients.Close()
	var gateway *transport.Gateway
	if c.Role == "api" || c.Role == "admin" || c.Role == "websocket" {
		gateway, err = transport.NewGateway(c)
		if err != nil {
			return err
		}
		defer gateway.Close()
	}
	management := health.New(c, func(ctx context.Context) error {
		if err := clients.Check(ctx); err != nil {
			return err
		}
		if gateway != nil {
			return gateway.Check(ctx)
		}
		if c.Role == "worker" && c.Worker.Enabled {
			rows, err := clients.DB.QueryContext(ctx, "SELECT event_id FROM platform_outbox LIMIT 0")
			if err != nil {
				return err
			}
			return rows.Close()
		}
		return nil
	})
	listener, err := net.Listen("tcp", management.HTTP.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	go func() {
		if err := management.HTTP.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logx.Error("management listener stopped")
		}
	}()
	defer management.HTTP.Close()
	proc.AddWrapUpListener(func() { management.Draining.Store(true) })

	switch c.Role {
	case "api", "admin":
		return runAPI(c, gateway)
	case "rpc":
		return runRPC(c)
	case "websocket":
		return runWebSocket(c, gateway)
	case "worker":
		return runWorker(c, clients)
	}
	return fmt.Errorf("unknown role %q", c.Role)
}

func runAPI(c config.Config, gateway *transport.Gateway) error {
	var rc rest.RestConf
	if err := conf.FillDefault(&rc); err != nil {
		return err
	}
	rc.ServiceConf, rc.Host, rc.Port = c.ServiceConf, c.HTTP.Host, c.HTTP.Port
	rc.Timeout, rc.MaxBytes = c.HTTP.TimeoutMS, c.HTTP.MaxBytes
	// Built-in HTTP breaker treats intentional 501 placeholders as service failures.
	rc.Middlewares.Breaker = false
	rc.Middlewares.Log = false
	rc.Middlewares.Gunzip = false
	server, err := rest.NewServer(rc)
	if err != nil {
		return err
	}
	defer server.Stop()
	gateway.Register(server)
	server.Start()
	return nil
}

func runRPC(c config.Config) error {
	var rc zrpc.RpcServerConf
	if err := conf.FillDefault(&rc); err != nil {
		return err
	}
	rc.ServiceConf, rc.ListenOn = c.ServiceConf, c.RPC.ListenOn
	rc.Middlewares.Stat = false // Built-in request logging may include private message bodies.
	rc.Middlewares.Breaker = false
	server, err := zrpc.NewServer(rc, func(s *grpc.Server) {
		if err := domains.Register(s, c.Domain); err != nil {
			panic(err)
		}
	})
	if err != nil {
		return err
	}
	defer server.Stop()
	server.AddUnaryInterceptors(auth.ServiceInterceptor(os.Getenv(c.Security.ServiceTokenEnv)))
	if c.Security.TLS.Enabled {
		cfg, err := transport.TLS(c.Security.TLS, true)
		if err != nil {
			return err
		}
		server.AddOptions(grpc.Creds(credentials.NewTLS(cfg)))
		server.AddUnaryInterceptors(auth.AdminPeerInterceptor())
	}
	server.Start()
	return nil
}

func runWorker(c config.Config, clients *dependencies.Clients) error {
	if err := c.ServiceConf.SetUp(); err != nil {
		return err
	}
	if !c.Worker.Enabled {
		logx.Infof("worker %s paused by configuration", c.Worker.Kind)
		wait := proc.AddShutdownListener(func() {})
		wait()
		return nil
	}
	publisher, err := events.NewKafkaPublisher(c.Dependencies.Kafka.Brokers, c.Dependencies.Kafka.Topic, events.WithKafkaTransport(clients.KafkaTransport))
	if err != nil {
		return err
	}
	defer publisher.Close()
	opts := events.DefaultRelayOptions()
	opts.OnError = func(error) { logx.Error("outbox pass failed; check database, broker and retained rows") }
	relay, err := events.NewRelay(events.NewSQLStore(clients.DB), publisher, opts)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	proc.AddWrapUpListener(cancel)
	if err := relay.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func runWebSocket(c config.Config, gateway *transport.Gateway) error {
	if err := c.ServiceConf.SetUp(); err != nil {
		return err
	}
	sockets, err := transport.NewWebSocketGateway(gateway, c.WebSocket)
	if err != nil {
		return err
	}
	gauge := prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "dating_ws_connections", Help: "Open WebSocket sessions including handshakes."}, func() float64 { return float64(sockets.Active()) })
	if err := prometheus.Register(gauge); err != nil {
		return err
	}
	defer prometheus.Unregister(gauge)
	mux := http.NewServeMux()
	mux.Handle("GET /v1/ws", sockets)
	server := &http.Server{Addr: net.JoinHostPort(c.HTTP.Host, strconv.Itoa(c.HTTP.Port)), Handler: mux, ReadHeaderTimeout: 3 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	wait := proc.AddWrapUpListener(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
		_ = sockets.Close(ctx)
	})
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		wait()
		return nil
	}
	return err
}
