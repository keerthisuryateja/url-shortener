# Distributed URL Shortener

This is a distributed, multi-node URL shortener built in Go. It replicates URL mappings across nodes via active gRPC broadcast, manages leader election through health checks, and logs click metrics asynchronously in the background.

The system is fronted by Nginx, which acts as a load balancer and serves a live cluster dashboard displaying active node states, consensus roles, and shortened link analytics.

---

## Architecture Overview

```mermaid
graph TD
    Client[Web Browser / API Client] -->|HTTP Port 8081| Nginx{Nginx Load Balancer}
    Nginx -->|Static Files| Dash[Visual Dashboard]
    Nginx -->|API Route /api| App1[App Node 1]
    Nginx -->|API Route /api| App2[App Node 2]
    Nginx -->|API Route /api| App3[App Node 3]

    App1 -->|gRPC Replication & Pings| App2
    App1 -->|gRPC Replication & Pings| App3
    App2 -->|gRPC Replication & Pings| App1
    App2 -->|gRPC Replication & Pings| App3
    App3 -->|gRPC Replication & Pings| App1
    App3 -->|gRPC Replication & Pings| App2

    App1 -->|Write/Read| DB1[(Postgres - db:node1)]
    App2 -->|Write/Read| DB2[(Postgres - db:node2)]
    App3 -->|Write/Read| DB3[(Postgres - db:node3)]
```

### Design Details
* **Active Replication**: Shortening a URL on any node writes locally and broadcasts the payload to all healthy peers via gRPC (`ReplicateURL`), keeping all databases in sync.
* **Leader Election**: Nodes exchange periodic heartbeat pings. The online node with the lowest configured Node ID is designated as `Leader`; others act as `Followers`.
* **Async Analytics**: Redirections are non-blocking. Click events (short ID & browser) are pushed to a buffered channel and written to Postgres by background worker goroutines.
* **Database Isolations**: A single PostgreSQL container hosts separate databases (`node1`, `node2`, `node3`) to simulate an isolated multi-database configuration.

---
Demo Video:
https://github.com/user-attachments/assets/4b7156a3-63df-4cd2-9c0c-d09450767a72

## Getting Started

### 1. Build and Run
You only need **Docker** and **Docker Compose** installed. Run this from the root directory:

```bash
docker compose -f docker/docker-compose.yml up --build
```

### 2. Access the Dashboard
Open your browser and navigate to:
**[http://localhost:8081/dashboard/](http://localhost:8081/dashboard/)**

Here you'll see:
* The live status of the cluster nodes (online/offline status, address, leader/follower roles).
* The shortening tool form.
* A live-updating analytics table listing recent shortened links and total click counts.

---

## Verifying Cluster Features

### 1. gRPC Replication
1. Shorten a URL on the dashboard (e.g. `https://github.com`).
2. The request goes through Nginx to one of the Go nodes, which replicates the URL mapping to the other Go nodes.
3. Access any node's database directly (e.g. `node2`) using a SQL client. You'll see the record has been fully synchronized.

### 2. Fault Tolerance & Election
1. Open the dashboard to see which node is currently marked as `Leader` (usually Node 1).
2. Kill the leader node container from your terminal:
   ```bash
   docker stop url-shortener-app-node-1-1
   ```
3. Watch the dashboard: Node 1 will turn red (OFFLINE).
4. The remaining active nodes (Node 2 & Node 3) will detect the dropout and automatically elect Node 2 as the new `Leader`.
5. Shortening and redirects will continue to work normally.

---

## Local Development

The generated protobuf Go stubs (`replication.pb.go` and `replication_grpc.pb.go`) are already checked into `grpc/`. This means you can work on the Go files and run the tests without needing the `protoc` compiler installed on your host.

### Sync Dependencies
Ensure Go 1.21+ is installed locally, then download the modules:
```bash
go mod tidy
```

### Rebuilding Protobuf Stubs (Optional)
If you modify `grpc/replication.proto`, you can re-generate the Go bindings using Docker without installing `protoc` on your host:

```bash
docker run --rm -v "${PWD}:/src" -w /src golang:1.21-alpine sh -c "apk add --no-cache protobuf && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.31.0 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.3.0 && protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative grpc/replication.proto"
```
