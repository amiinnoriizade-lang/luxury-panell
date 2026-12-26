package xray

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/common/protocol"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/proxy/vless"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// AddVLESSClient adds a client to an already-running managed inbound through
// Xray HandlerService. The caller must persist the matching client in the
// encrypted inbound configuration before invoking this method.
func (m Manager) AddVLESSClient(ctx context.Context, tag, email, id, flow string) error {
	if tag == "" || email == "" || id == "" {
		return errors.New("Xray inbound tag, client email and UUID are required")
	}
	conn, err := grpc.NewClient(m.apiAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("create Xray HandlerService connection: %w", err)
	}
	defer conn.Close()

	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := command.NewHandlerServiceClient(conn)
	account := serial.ToTypedMessage(&vless.Account{Id: id, Flow: flow})
	request := &command.AlterInboundRequest{
		Tag: tag,
		Operation: serial.ToTypedMessage(&command.AddUserOperation{
			User: &protocol.User{Email: email, Account: account},
		}),
	}
	if _, err := client.AlterInbound(callCtx, request); err != nil {
		return fmt.Errorf("add VLESS client to Xray inbound %q: %w", tag, err)
	}
	return nil
}

// RemoveClient removes a client from an already-running managed inbound by
// its stable email identity. Xray's HandlerService uses email for removal.
func (m Manager) RemoveClient(ctx context.Context, tag, email string) error {
	if tag == "" || email == "" {
		return errors.New("Xray inbound tag and client email are required")
	}
	conn, err := grpc.NewClient(m.apiAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("create Xray HandlerService connection: %w", err)
	}
	defer conn.Close()

	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := command.NewHandlerServiceClient(conn)
	request := &command.AlterInboundRequest{
		Tag:       tag,
		Operation: serial.ToTypedMessage(&command.RemoveUserOperation{Email: email}),
	}
	if _, err := client.AlterInbound(callCtx, request); err != nil {
		return fmt.Errorf("remove Xray client from inbound %q: %w", tag, err)
	}
	return nil
}
