package dependencies

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"os"
	"time"

	"github.com/99xiangqin/dating-app-server/internal/platform/config"
	"github.com/go-sql-driver/mysql"
	redis "github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/plain"
)

type Clients struct {
	DB             *sql.DB
	AdditionalDBs  map[string]*sql.DB
	Redis          redis.UniversalClient
	KafkaDialer    *kafka.Dialer
	KafkaTransport *kafka.Transport
	Brokers        []string
}

func Open(c config.Config) (*Clients, error) {
	clients := &Clients{}
	if c.Dependencies.MySQL.Enabled {
		db := c.Dependencies.MySQL
		primary, err := openMySQL(c.Mode, db, db.DSNEnv)
		if err != nil {
			return nil, err
		}
		clients.DB = primary
		clients.AdditionalDBs = make(map[string]*sql.DB, len(db.AdditionalDSNEnvs))
		for _, key := range db.AdditionalDSNEnvs {
			pool, err := openMySQL(c.Mode, db, key)
			if err != nil {
				clients.Close()
				return nil, err
			}
			clients.AdditionalDBs[key] = pool
		}
	}
	if c.Dependencies.Redis.Enabled {
		r := c.Dependencies.Redis
		addresses := r.Addresses
		if len(addresses) == 0 {
			addresses = []string{r.Address}
		}
		options := &redis.UniversalOptions{Addrs: addresses, Username: r.Username, Password: os.Getenv(r.PasswordEnv), DialTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, MaxRetries: 1}
		if r.TLS {
			options.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		clients.Redis = redis.NewUniversalClient(options)
	}
	if c.Dependencies.Kafka.Enabled {
		k := c.Dependencies.Kafka
		dialer := &kafka.Dialer{Timeout: 3 * time.Second, DualStack: true}
		transport := &kafka.Transport{DialTimeout: 3 * time.Second}
		if k.TLS {
			dialer.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
			transport.TLS = dialer.TLS
		}
		username, password := os.Getenv(k.UsernameEnv), os.Getenv(k.PasswordEnv)
		if username != "" || password != "" {
			if username == "" || password == "" {
				clients.Close()
				return nil, errors.New("Kafka SASL requires both username and password")
			}
			mechanism := plain.Mechanism{Username: username, Password: password}
			dialer.SASLMechanism, transport.SASL = mechanism, mechanism
		}
		clients.KafkaDialer, clients.KafkaTransport, clients.Brokers = dialer, transport, k.Brokers
	}
	return clients, nil
}

func openMySQL(mode string, dbConfig config.MySQL, envKey string) (*sql.DB, error) {
	value := os.Getenv(envKey)
	if value == "" {
		return nil, errors.New("missing MySQL DSN")
	}
	dsn, err := mysql.ParseDSN(value)
	if err != nil {
		return nil, errors.New("invalid MySQL DSN")
	}
	if mode == "pro" && (dsn.TLSConfig == "" || dsn.TLSConfig == "false" || dsn.TLSConfig == "skip-verify" || dsn.TLSConfig == "preferred") {
		return nil, errors.New("production MySQL requires verified TLS")
	}
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.Timeout, dsn.ReadTimeout, dsn.WriteTimeout = 3*time.Second, 5*time.Second, 5*time.Second
	connector, err := mysql.NewConnector(dsn)
	if err != nil {
		return nil, errors.New("invalid MySQL connector configuration")
	}
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(dbConfig.MaxOpen)
	pool.SetMaxIdleConns(dbConfig.MaxIdle)
	pool.SetConnMaxLifetime(5 * time.Minute)
	pool.SetConnMaxIdleTime(time.Minute)
	return pool, nil
}

// Check returns a dependency name rather than driver errors, which may contain credentials.
func (c *Clients) Check(ctx context.Context) error {
	if c.DB != nil {
		if err := c.DB.PingContext(ctx); err != nil {
			return errors.New("mysql unavailable")
		}
	}
	for _, db := range c.AdditionalDBs {
		if err := db.PingContext(ctx); err != nil {
			return errors.New("mysql unavailable")
		}
	}
	if c.Redis != nil {
		if err := c.Redis.Ping(ctx).Err(); err != nil {
			return errors.New("redis unavailable")
		}
	}
	if c.KafkaDialer != nil {
		for _, broker := range c.Brokers {
			connection, err := c.KafkaDialer.DialContext(ctx, "tcp", broker)
			if err != nil {
				continue
			}
			deadline := time.Now().Add(2 * time.Second)
			if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
				deadline = d
			}
			_ = connection.SetDeadline(deadline)
			_, err = connection.ApiVersions()
			_ = connection.Close()
			if err == nil {
				return nil
			}
		}
		return errors.New("kafka unavailable")
	}
	return nil
}

func (c *Clients) Close() {
	if c.DB != nil {
		_ = c.DB.Close()
	}
	for _, db := range c.AdditionalDBs {
		_ = db.Close()
	}
	if c.Redis != nil {
		_ = c.Redis.Close()
	}
	if c.KafkaTransport != nil {
		c.KafkaTransport.CloseIdleConnections()
	}
}
