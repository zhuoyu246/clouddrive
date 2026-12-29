// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package transport

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	micro "github.com/asim/go-micro/v3"
	"github.com/asim/go-micro/v3/client"
	"github.com/asim/go-micro/v3/registry"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestProtobufDispatch(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	svc := micro.NewService(micro.Name("test.dispatch"), micro.Address(address), micro.Registry(registry.NewMemoryRegistry()))
	auth, err := NewAuthenticator("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	err = Register(svc, func(ctx context.Context, c Command) (any, error) {
		if err := auth.Verify(c, "test"); err != nil {
			return nil, err
		}
		return c.Operation, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Server().Start(); err != nil {
		t.Fatal(err)
	}
	defer svc.Server().Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := Command{Version: 1, Operation: "ping", Data: json.RawMessage("null")}
	auth.Sign(&cmd, "test")
	payload, _ := json.Marshal(cmd)
	cli := client.NewClient()
	req := cli.NewRequest("test.dispatch", "Dispatch.Call", wrapperspb.Bytes(payload))
	var out wrapperspb.BytesValue
	if err = cli.Call(ctx, req, &out, client.WithAddress(address), client.WithRetries(0)); err != nil {
		t.Fatal(err)
	}
	var reply Reply
	if err = json.Unmarshal(out.Value, &reply); err != nil {
		t.Fatal(err)
	}
	if string(reply.Data) != `"ping"` {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}
