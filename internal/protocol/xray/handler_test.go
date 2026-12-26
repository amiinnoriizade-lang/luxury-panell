package xray

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/proxy/vless"
	"google.golang.org/grpc"
)

type testHandlerServer struct {
	command.UnimplementedHandlerServiceServer
	mu           sync.Mutex
	addedTag     string
	addedEmail   string
	addedID      string
	addedFlow    string
	removedTag   string
	removedEmail string
}

func (s *testHandlerServer) AlterInbound(_ context.Context, request *command.AlterInboundRequest) (*command.AlterInboundResponse, error) {
	raw, err := request.Operation.GetInstance()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch operation := raw.(type) {
	case *command.AddUserOperation:
		account, err := operation.User.Account.GetInstance()
		if err != nil {
			return nil, err
		}
		vlessAccount, ok := account.(*vless.Account)
		if !ok {
			return nil, fmt.Errorf("unexpected account type %T", account)
		}
		s.addedTag = request.Tag
		s.addedEmail = operation.User.Email
		s.addedID = vlessAccount.Id
		s.addedFlow = vlessAccount.Flow
	case *command.RemoveUserOperation:
		s.removedTag = request.Tag
		s.removedEmail = operation.Email
	default:
		return nil, fmt.Errorf("unexpected Xray operation %T", raw)
	}
	return &command.AlterInboundResponse{}, nil
}

func TestHandlerServiceAddsAndRemovesVLESSClient(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	service := &testHandlerServer{}
	command.RegisterHandlerServiceServer(server, service)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	manager := Manager{APIAddress: listener.Addr().String()}
	ctx := context.Background()
	if err := manager.AddVLESSClient(ctx, "inbound-vless", "alice@luxury.local", "123e4567-e89b-42d3-a456-426614174000", "xtls-rprx-vision"); err != nil {
		t.Fatal(err)
	}
	if err := manager.RemoveClient(ctx, "inbound-vless", "alice@luxury.local"); err != nil {
		t.Fatal(err)
	}

	service.mu.Lock()
	defer service.mu.Unlock()
	if service.addedTag != "inbound-vless" || service.addedEmail != "alice@luxury.local" || service.addedID != "123e4567-e89b-42d3-a456-426614174000" || service.addedFlow != "xtls-rprx-vision" {
		t.Fatalf("unexpected added client: %+v", service)
	}
	if service.removedTag != "inbound-vless" || service.removedEmail != "alice@luxury.local" {
		t.Fatalf("unexpected removed client: %+v", service)
	}
}
