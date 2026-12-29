// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package transport

import (
	"context"
	"encoding/json"
	"fmt"

	micro "github.com/asim/go-micro/v3"
	"github.com/asim/go-micro/v3/client"
	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/observe"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Command is the versioned application envelope carried over Protobuf.
type Command struct {
	Target    string            `json:"target"`
	Timestamp int64             `json:"timestamp"`
	Nonce     string            `json:"nonce"`
	Signature string            `json:"signature"`
	Trace     map[string]string `json:"trace,omitempty"`
	Version   int               `json:"version"`
	Operation string            `json:"operation"`
	UserID    string            `json:"user_id,omitempty"`
	Data      json.RawMessage   `json:"data"`
}
type Reply struct {
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
}
type Handler func(context.Context, Command) (any, error)
type Dispatch struct{ Handle Handler }

func (d *Dispatch) Call(ctx context.Context, in *wrapperspb.BytesValue, out *wrapperspb.BytesValue) error {
	var cmd Command
	if err := json.Unmarshal(in.Value, &cmd); err != nil {
		return err
	}
	if cmd.Version != 1 {
		return fmt.Errorf("unsupported protocol version")
	}
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(cmd.Trace))
	ctx, span := otel.Tracer("clouddrive/rpc").Start(ctx, "RPC "+cmd.Operation)
	defer span.End()
	result, err := d.Handle(ctx, cmd)
	reply := Reply{}
	if err != nil {
		reply.Error = err.Error()
	} else {
		reply.Data, err = json.Marshal(result)
		if err != nil {
			return err
		}
	}
	out.Value, err = json.Marshal(reply)
	return err
}

type Caller struct {
	Auth     *Authenticator
	Client   client.Client
	Registry *Consul
}

func (c Caller) Call(ctx context.Context, role, operation, user string, input, output any) (retErr error) {
	defer func() { observe.RPC(role, retErr) }()
	ctx, span := otel.Tracer("clouddrive/rpc").Start(ctx, "Call "+role+"."+operation)
	defer span.End()
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if c.Auth == nil {
		return fmt.Errorf("RPC authenticator required")
	}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	cmd := Command{Version: 1, Operation: operation, UserID: user, Data: data, Trace: carrier}
	c.Auth.Sign(&cmd, role)
	payload, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	address, err := c.Registry.Resolve(ctx, config.RPCName+role)
	if err != nil {
		return err
	}
	req := c.Client.NewRequest(config.RPCName+role, "Dispatch.Call", wrapperspb.Bytes(payload))
	var response wrapperspb.BytesValue
	if err = c.Client.Call(ctx, req, &response, client.WithAddress(address), client.WithRetries(0)); err != nil {
		return err
	}
	var reply Reply
	if err = json.Unmarshal(response.Value, &reply); err != nil {
		return err
	}
	if reply.Error != "" {
		return fmt.Errorf("%s", reply.Error)
	}
	if output == nil {
		return nil
	}
	return json.Unmarshal(reply.Data, output)
}
func Register(s micro.Service, h Handler) error {
	server := s.Server()
	return server.Handle(server.NewHandler(&Dispatch{Handle: h}))
}
