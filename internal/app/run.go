// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package app

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	micro "github.com/asim/go-micro/v3"
	"github.com/asim/go-micro/v3/registry"
	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/httpapi"
	"github.com/example/clouddrive/internal/messaging"
	"github.com/example/clouddrive/internal/observe"
	"github.com/example/clouddrive/internal/repository"
	"github.com/example/clouddrive/internal/service"
	"github.com/example/clouddrive/internal/storage"
	"github.com/example/clouddrive/internal/transport"
	"github.com/redis/go-redis/v9"
)

func stores() (storage.Registry, error) {
	ceph, err := storage.NewCeph(config.Env("CEPH_ENDPOINT", "ceph:7480"), os.Getenv("CEPH_ACCESS_KEY"), os.Getenv("CEPH_SECRET_KEY"), config.Env("CEPH_BUCKET", "clouddrive"), config.Env("CEPH_SECURE", "false") == "true")
	if err != nil {
		return nil, err
	}
	aliyun, err := storage.NewAliOSS(config.Env("OSS_ENDPOINT", "https://oss-cn-hangzhou.aliyuncs.com"), os.Getenv("OSS_ACCESS_KEY"), os.Getenv("OSS_SECRET_KEY"), config.Env("OSS_BUCKET", "clouddrive"))
	if err != nil {
		return nil, err
	}
	return storage.Registry{"ceph": ceph, "oss": aliyun}, nil
}
func Run(role string) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	auth, err := transport.NewAuthenticator(os.Getenv("RPC_SIGNING_KEY"))
	if err != nil {
		return err
	}
	shutdown, err := observe.InitTracing(ctx, role)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(closeCtx)
	}()
	consul := transport.NewConsul(config.Env("CONSUL_URL", "http://consul:8500"))
	// Consul resolves the RPC address explicitly. The local registry prevents duplicate discovery.
	m := micro.NewService(micro.Name(config.RPCName+role), micro.Address(config.Env("RPC_ADDRESS", ":9000")), micro.Registry(registry.NewMemoryRegistry()))
	m.Init()
	rpc := transport.Caller{Client: m.Client(), Registry: consul, Auth: auth}
	if role == "gateway" {
		secret := os.Getenv("JWT_SECRET")
		if len(secret) < 32 {
			return fmt.Errorf("JWT_SECRET must contain at least 32 bytes")
		}
		ops := &http.Server{Addr: config.Env("HEALTH_ADDRESS", ":8081"), Handler: healthMux("", nil), ReadHeaderTimeout: 5 * time.Second}
		listener, e := net.Listen("tcp", ops.Addr)
		if e != nil {
			return e
		}
		defer ops.Close()
		go func() {
			if e := ops.Serve(listener); e != nil && e != http.ErrServerClosed {
				log.Print(e)
			}
		}()
		srv := &http.Server{Addr: config.Env("HTTP_ADDRESS", ":8080"), Handler: (httpapi.API{RPC: rpc, Secret: []byte(secret)}).Router(), ReadHeaderTimeout: 5 * time.Second}
		go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
		err := srv.ListenAndServe()
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
	var handler transport.Handler
	var ready func(context.Context) error
	var backend storage.Registry

	if role == "upload" || role == "download" || role == "transfer" {
		backend, err = stores()
		if err != nil {
			return err
		}
	}
	switch role {
	case "account":
		handler = (service.Account{RPC: rpc}).Handle
	case "database":
		repo, e := repository.Open(os.Getenv("MYSQL_DSN"))
		if e != nil {
			return e
		}
		if config.Env("AUTO_MIGRATE", "false") == "true" {
			if e = repo.Migrate(); e != nil {
				return e
			}
		}
		pool, e := repo.DB.DB()
		if e != nil {
			return e
		}
		defer pool.Close()
		ready = pool.PingContext
		handler = (service.Database{Repo: repo}).Handle
	case "upload":
		opt, e := redis.ParseURL(config.Env("REDIS_URL", "redis://redis:6379/0"))
		if e != nil {
			return e
		}
		cache := redis.NewClient(opt)
		defer cache.Close()
		ready = func(ctx context.Context) error { return cache.Ping(ctx).Err() }
		handler = (service.Upload{RPC: rpc, Redis: cache, Stores: backend}).Handle
	case "download":
		handler = (service.Download{RPC: rpc, Stores: backend}).Handle
	case "transfer":
		handler = (service.Transfer{RPC: rpc, Stores: backend, Broker: messaging.Broker{URL: os.Getenv("RABBITMQ_URL")}}).Handle
	default:
		return fmt.Errorf("unknown role %s", role)
	}
	if err = transport.Register(m, func(ctx context.Context, c transport.Command) (any, error) {
		if err := auth.Verify(c, role); err != nil {
			return nil, err
		}
		return handler(ctx, c)
	}); err != nil {
		return err
	}
	host := os.Getenv("SERVICE_HOST")
	if host == "" {
		return fmt.Errorf("SERVICE_HOST must be the routable instance IP or DNS name")
	}
	_, rpcPort, err := net.SplitHostPort(config.Env("RPC_ADDRESS", ":9000"))
	if err != nil {
		return err
	}
	_, healthPort, err := net.SplitHostPort(config.Env("HEALTH_ADDRESS", ":8081"))
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(rpcPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid RPC port")
	}
	id := config.RPCName + role + "-" + net.JoinHostPort(host, rpcPort)
	health := "http://" + net.JoinHostPort(host, healthPort) + "/healthz"
	healthServer := &http.Server{Addr: config.Env("HEALTH_ADDRESS", ":8081"), Handler: healthMux(rpcPort, ready), ReadHeaderTimeout: 5 * time.Second}
	healthListener, err := net.Listen("tcp", healthServer.Addr)
	if err != nil {
		return err
	}
	go func() {
		if e := healthServer.Serve(healthListener); e != nil && e != http.ErrServerClosed {
			log.Print(e)
		}
	}()
	defer healthServer.Close()
	if err = consul.Register(ctx, config.RPCName+role, id, host, port, health); err != nil {
		return err
	}
	defer consul.Deregister(context.Background(), id)
	if role == "transfer" {
		worker := service.Transfer{RPC: rpc, Stores: backend, Broker: messaging.Broker{URL: os.Getenv("RABBITMQ_URL")}}
		go worker.Dispatch(ctx)
		go func() {
			for ctx.Err() == nil {
				e := worker.Broker.Consume(ctx, worker.Process)
				if e != nil && ctx.Err() == nil {
					log.Printf("consumer stopped: %v", e)
					select {
					case <-ctx.Done():
						return
					case <-time.After(5 * time.Second):
					}
				}
			}
		}()
	}
	go func() { <-ctx.Done(); _ = m.Server().Stop() }()
	return m.Run()
}

func healthMux(rpcPort string, ready func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", observe.Metrics())
	mux.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if rpcPort == "" {
			_, _ = w.Write([]byte("ok"))
			return
		}
		if ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if err := ready(ctx); err != nil {
				http.Error(w, "dependency not ready", 503)
				return
			}
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", rpcPort), time.Second)
		if err != nil {
			http.Error(w, "RPC not ready", http.StatusServiceUnavailable)
			return
		}
		_ = conn.Close()
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}
