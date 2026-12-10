package command

import (
	"context"
	"errors"
	"fmt"

	"gentalent/internal/messaging/domain"
	"gentalent/internal/messaging/port"
)

type DeliveryNoticeKind string

const (
	DeliveryRecorded         DeliveryNoticeKind = "recorded"
	DeliveryMissingPending   DeliveryNoticeKind = "missing_pending"
	DeliveryDuplicateMessage DeliveryNoticeKind = "duplicate_message"
)

type DeliveryNotice struct {
	Kind      DeliveryNoticeKind
	Key       string
	Status    domain.State
	MessageID string
	Err       error
}

type Flusher struct {
	Store  port.DeliveryStore
	Sender port.Sender
	Reader port.MessageReader
}

func (f Flusher) Flush(ctx context.Context) ([]DeliveryNotice, error) {
	replies, err := f.Store.ActiveReplies(ctx)
	if err != nil {
		return nil, err
	}
	var notices []DeliveryNotice
	for _, reply := range replies {
		step, err := f.deliver(ctx, reply)
		notices = append(notices, step...)
		if err != nil {
			return notices, err
		}
	}
	return notices, nil
}

func (f Flusher) deliver(ctx context.Context, reply domain.Reply) ([]DeliveryNotice, error) {
	if reply.State == domain.Queued {
		return f.send(ctx, reply)
	}
	if f.Reader == nil {
		return nil, nil
	}
	message, err := f.Reader.Retrieve(ctx, reply.PendingID)
	switch {
	case errors.Is(err, port.ErrMessageMissing):
		notices := []DeliveryNotice{{Kind: DeliveryMissingPending, Key: reply.Key, Err: err}}
		recorded, recordErr := f.record(ctx, reply, domain.Uncertain, "")
		return append(notices, recorded...), recordErr
	case err != nil:
		return nil, err
	}
	if state := message.Delivery(reply.PendingID); state != domain.Pending {
		return f.record(ctx, reply, state, message.ID)
	}
	return nil, nil
}

func (f Flusher) send(ctx context.Context, reply domain.Reply) ([]DeliveryNotice, error) {
	claimed, err := f.Store.Transition(ctx, reply.Key, domain.Queued, domain.Sending, "")
	if err != nil || claimed != domain.Sending {
		return nil, err
	}
	reply.State = domain.Sending
	receipt, err := f.Sender.Send(ctx, reply.Outgoing)
	record := context.WithoutCancel(ctx)
	switch {
	case err != nil || (!receipt.Preview && receipt.PendingID == ""):
		notices, recordErr := f.record(record, reply, domain.Uncertain, "")
		return notices, errors.Join(
			fmt.Errorf("send %s is uncertain. Check the thread, then use resolve-send", reply.Key),
			err, recordErr,
		)
	case receipt.Preview:
		return f.record(record, reply, domain.Previewed, "")
	default:
		return f.record(record, reply, domain.Pending, receipt.PendingID)
	}
}

func (f Flusher) record(ctx context.Context, reply domain.Reply, state domain.State, id string) ([]DeliveryNotice, error) {
	recorded, err := f.Store.Transition(ctx, reply.Key, reply.State, state, id)
	if err != nil {
		return nil, fmt.Errorf("record %s for reply %s: %w", state, reply.Key, err)
	}
	switch {
	case recorded == "" && reply.State == domain.Sending:
		return nil, fmt.Errorf("reply %s changed while recording %s", reply.Key, state)
	case recorded == "":
		return nil, nil
	}
	var notices []DeliveryNotice
	if recorded != state {
		notices = append(notices, DeliveryNotice{Kind: DeliveryDuplicateMessage, Key: reply.Key, Status: recorded, MessageID: id})
	}
	notices = append(notices, DeliveryNotice{Kind: DeliveryRecorded, Key: reply.Key, Status: recorded, MessageID: id})
	return notices, nil
}
