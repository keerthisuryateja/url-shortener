# Stage 1: Build binary and compile Proto definitions
FROM golang:1.21-alpine AS builder

# Install protobuf compiler and Git
RUN apk add --no-cache protobuf git

# Setup Go environment paths
ENV GOPATH=/go
ENV PATH=$PATH:$GOPATH/bin

# Install Go protoc plugin generators
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.31.0 && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.3.0

WORKDIR /src

# Copy source code files
COPY . .

# Generate proto code files inside container before building
RUN protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative grpc/replication.proto


# Now tidy the modules to generate go.sum including dependencies for the generated code
RUN go mod tidy
RUN go mod download

# Build the optimized executable binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server cmd/main.go

# Stage 2: Minimal runtime image
FROM alpine:3.18
RUN apk add --no-cache ca-certificates

WORKDIR /app

# Copy the compiled binary and database schema from the builder stage
COPY --from=builder /app/server .
COPY --from=builder /src/db/schema.sql ./db/schema.sql

# Expose HTTP and gRPC ports
EXPOSE 8080 50051

CMD ["./server"]
