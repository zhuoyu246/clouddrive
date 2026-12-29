// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

type Consul struct {
	next atomic.Uint64
	URL  string
	HTTP *http.Client
}

func NewConsul(endpoint string) *Consul {
	return &Consul{URL: endpoint, HTTP: &http.Client{Timeout: 5 * time.Second}}
}
func (c *Consul) request(ctx context.Context, method, path string, body any, result any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("CONSUL_HTTP_TOKEN"); token != "" {
		req.Header.Set("X-Consul-Token", token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("consul status %d", resp.StatusCode)
	}
	if result != nil {
		return json.NewDecoder(resp.Body).Decode(result)
	}
	return nil
}
func (c *Consul) Register(ctx context.Context, name, id, host string, port int, health string) error {
	return c.request(ctx, "PUT", "/v1/agent/service/register", map[string]any{
		"Name": name, "ID": id, "Address": host, "Port": port,
		"Check": map[string]string{"HTTP": health, "Interval": "10s", "Timeout": "3s", "DeregisterCriticalServiceAfter": "1m"},
	}, nil)
}
func (c *Consul) Deregister(ctx context.Context, id string) error {
	return c.request(ctx, "PUT", "/v1/agent/service/deregister/"+url.PathEscape(id), nil, nil)
}
func (c *Consul) Resolve(ctx context.Context, name string) (string, error) {
	var entries []struct {
		Service struct {
			Address string
			Port    int
		}
		Node struct{ Address string }
	}
	if err := c.request(ctx, "GET", "/v1/health/service/"+url.PathEscape(name)+"?passing=true", nil, &entries); err != nil {
		return "", err
	}
	var addresses []string
	for _, e := range entries {
		host := e.Service.Address
		if host == "" {
			host = e.Node.Address
		}
		if host != "" && e.Service.Port > 0 {
			addresses = append(addresses, net.JoinHostPort(host, strconv.Itoa(e.Service.Port)))
		}
	}
	if len(addresses) > 0 {
		return addresses[(c.next.Add(1)-1)%uint64(len(addresses))], nil
	}
	return "", fmt.Errorf("no healthy instance for %s", name)
}
