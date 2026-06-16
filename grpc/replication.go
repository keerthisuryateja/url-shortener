package grpc

import (
	"context"
	"log"
	"net"
	"sync"
	"time"

	"url-shortener/core"
	"url-shortener/db"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type GrpcServer struct {
	UnimplementedReplicatorServer
	db *db.DB
	cm *core.ClusterManager
}

func NewReplicatorServer(database *db.DB, cm *core.ClusterManager) *GrpcServer {
	return &GrpcServer{
		db: database,
		cm: cm,
	}
}

func (s *GrpcServer) ReplicateURL(ctx context.Context, req *ReplicateRequest) (*ReplicateResponse, error) {
	log.Printf("[gRPC Server] Replicating short ID '%s' -> '%s'", req.ShortId, req.OriginalUrl)
	if err := s.db.SaveURL(req.ShortId, req.OriginalUrl); err != nil {
		log.Printf("[gRPC Server] DB save failed: %v", err)
		return &ReplicateResponse{Success: false}, err
	}
	return &ReplicateResponse{Success: true}, nil
}

func (s *GrpcServer) Ping(ctx context.Context, req *PingRequest) (*PingResponse, error) {
	s.cm.UpdatePeerStatus(int(req.NodeId), "Healthy", req.Role)
	return &PingResponse{
		NodeId:  int32(s.cm.NodeID),
		Role:    s.cm.GetRole(),
		Success: true,
	}, nil
}

func StartGRPCServer(port string, server *GrpcServer) {
	lis, err := net.Listen("tcp", port)
	if err != nil {
		log.Fatalf("[gRPC Server] Failed to listen on port %s: %v", port, err)
	}

	s := grpc.NewServer()
	RegisterReplicatorServer(s, server)

	log.Printf("[gRPC Server] Listening on %s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("[gRPC Server] Serve failed: %v", err)
	}
}

var grpcConns sync.Map // Map of target address string to *grpc.ClientConn for connection pooling

func getGRPCConnection(addr string) (*grpc.ClientConn, error) {
	if val, ok := grpcConns.Load(addr); ok {
		return val.(*grpc.ClientConn), nil
	}
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	grpcConns.Store(addr, conn)
	return conn, nil
}

// ReplicateURLToPeers broadcasts a saved URL mapping to all active peer nodes asynchronously.
func ReplicateURLToPeers(cm *core.ClusterManager, shortID, originalURL string) {
	_, _, peersSnapshot := cm.GetStateSnapshot()

	for id, addr := range peersSnapshot {
		go func(nodeID int, targetAddr string) {
			conn, err := getGRPCConnection(targetAddr)
			if err != nil {
				log.Printf("[gRPC Client] Failed to dial peer %d (%s): %v", nodeID, targetAddr, err)
				cm.UpdatePeerStatus(nodeID, "Offline", "Follower")
				return
			}

			client := NewReplicatorClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			res, err := client.ReplicateURL(ctx, &ReplicateRequest{
				ShortId:     shortID,
				OriginalUrl: originalURL,
			})

			if err != nil || !res.Success {
				log.Printf("[gRPC Client] Replication failed for peer %d (%s): %v", nodeID, targetAddr, err)
				cm.UpdatePeerStatus(nodeID, "Offline", "Follower")
			} else {
				role := cm.GetPeerRole(nodeID)
				cm.UpdatePeerStatus(nodeID, "Healthy", role)
			}
		}(id, addr)
	}
}

// StartHeartbeatLoop runs periodic node ping requests to evaluate cluster state and run elections.
func StartHeartbeatLoop(cm *core.ClusterManager, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			myNodeID, myRole, peersSnapshot := cm.GetStateSnapshot()

			var wg sync.WaitGroup
			for id, addr := range peersSnapshot {
				wg.Add(1)
				go func(nodeID int, targetAddr string) {
					defer wg.Done()
					conn, err := getGRPCConnection(targetAddr)
					if err != nil {
						cm.UpdatePeerStatus(nodeID, "Offline", "Follower")
						return
					}

					client := NewReplicatorClient(conn)
					ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
					defer cancel()

					res, err := client.Ping(ctx, &PingRequest{
						NodeId: int32(myNodeID),
						Role:   myRole,
					})

					if err != nil {
						cm.UpdatePeerStatus(nodeID, "Offline", "Follower")
					} else {
						cm.UpdatePeerStatus(nodeID, "Healthy", res.Role)
					}
				}(id, addr)
			}

			wg.Wait()
			cm.ElectLeader()
		}
	}()
}

