// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const Queue = "clouddrive.transfers"

type Transfer struct {
	JobID  string `json:"job_id"`
	UserID string `json:"user_id"`
	FileID string `json:"file_id"`
	Target string `json:"target"`
}
type Broker struct{ URL string }

func (b Broker) Publish(ctx context.Context, t Transfer) error {
	conn, err := amqp.Dial(b.URL)
	if err != nil {
		return err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if _, err = ch.QueueDeclare(Queue, true, false, false, false, nil); err != nil {
		return err
	}
	if err = ch.Confirm(false); err != nil {
		return err
	}
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", Queue, true, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, Timestamp: time.Now(), Body: body,
	})
	if err != nil {
		return err
	}
	ok, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("broker rejected message")
	}
	return nil
}

// Consume uses manual acknowledgements. Failed jobs are rejected for a configured dead-letter policy.
func (b Broker) Consume(ctx context.Context, handle func(context.Context, Transfer) error) error {
	conn, err := amqp.Dial(b.URL)
	if err != nil {
		return err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if _, err = ch.QueueDeclare(Queue, true, false, false, false, nil); err != nil {
		return err
	}
	if _, err = ch.QueueDeclare(Queue+".failed", true, false, false, false, nil); err != nil {
		return err
	}
	if err = ch.Confirm(false); err != nil {
		return err
	}
	if err = ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("rabbitmq connection closed")
			}
			var job Transfer
			err := json.Unmarshal(d.Body, &job)
			if err == nil {
				err = handle(ctx, job)
			}
			if err != nil {
				// Preserve failed messages before acknowledging the original delivery.
				confirm, publishErr := ch.PublishWithDeferredConfirmWithContext(ctx, "", Queue+".failed", true, false, amqp.Publishing{
					ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: d.Body,
				})
				if publishErr != nil {
					_ = d.Nack(false, true)
					return publishErr
				}
				accepted, waitErr := confirm.WaitContext(ctx)
				if waitErr != nil || !accepted {
					_ = d.Nack(false, true)
					return fmt.Errorf("failed to preserve message: %v", waitErr)
				}
				_ = d.Ack(false)
			} else {
				_ = d.Ack(false)
			}
		}
	}
}
