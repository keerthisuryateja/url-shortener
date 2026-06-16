package core

import (
	"sync"
)

type NodeInfo struct {
	NodeID  int    `json:"node_id"`
	Address string `json:"address"`
	Role    string `json:"role"`
	Status  string `json:"status"`
}

type ClusterManager struct {
	mu          sync.RWMutex
	NodeID      int
	Address     string
	Peers       map[int]string
	PeerStatus  map[int]string
	PeerRoles   map[int]string
	CurrentRole string
}

func NewClusterManager(nodeID int, address string, peers map[int]string) *ClusterManager {
	status := make(map[int]string)
	roles := make(map[int]string)
	for id := range peers {
		status[id] = "Offline"
		roles[id] = "Follower"
	}
	return &ClusterManager{
		NodeID:      nodeID,
		Address:     address,
		Peers:       peers,
		PeerStatus:  status,
		PeerRoles:   roles,
		CurrentRole: "Follower",
	}
}

func (cm *ClusterManager) UpdatePeerStatus(id int, status string, role string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	if _, ok := cm.Peers[id]; ok {
		cm.PeerStatus[id] = status
		cm.PeerRoles[id] = role
	}
}

// ElectLeader runs leader selection. The online node with the lowest NodeID is promoted to Leader.
func (cm *ClusterManager) ElectLeader() {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	lowestActiveID := cm.NodeID

	for id, status := range cm.PeerStatus {
		if status == "Healthy" && id < lowestActiveID {
			lowestActiveID = id
		}
	}

	if lowestActiveID == cm.NodeID {
		cm.CurrentRole = "Leader"
	} else {
		cm.CurrentRole = "Follower"
	}
}

func (cm *ClusterManager) GetClusterStatus() []NodeInfo {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	statusList := []NodeInfo{
		{
			NodeID:  cm.NodeID,
			Address: cm.Address,
			Role:    cm.CurrentRole,
			Status:  "Healthy",
		},
	}

	for id, addr := range cm.Peers {
		statusList = append(statusList, NodeInfo{
			NodeID:  id,
			Address: addr,
			Role:    cm.PeerRoles[id],
			Status:  cm.PeerStatus[id],
		})
	}

	return statusList
}

func (cm *ClusterManager) IsLeader() bool {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.CurrentRole == "Leader"
}

func (cm *ClusterManager) GetRole() string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.CurrentRole
}

func (cm *ClusterManager) GetStateSnapshot() (int, string, map[int]string) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	
	peersSnapshot := make(map[int]string)
	for id, addr := range cm.Peers {
		peersSnapshot[id] = addr
	}
	
	return cm.NodeID, cm.CurrentRole, peersSnapshot
}

func (cm *ClusterManager) GetPeerRole(id int) string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.PeerRoles[id]
}


