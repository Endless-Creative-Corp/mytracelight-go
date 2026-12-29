<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight gRPC Interceptor for MyTraceLight-go SDK

**go.dev:** [https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/grpc](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/grpc)

**Example:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/grpc


## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/grpc
```

## Server-Side Usage

```go
import (
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightgrpc "github.com/Endless-Creative-Corp/mytracelight-go/grpc"
)

func main() {
	// Initialize MyTraceLight
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "your-public-dsn",
	}); err != nil {
		fmt.Printf("MyTraceLight initialization failed: %v\n", err)
	}

	// Create gRPC server with MyTraceLight interceptors
	server := grpc.NewServer(
		grpc.UnaryInterceptor(mytracelightgrpc.UnaryServerInterceptor(mytracelightgrpc.ServerOptions{
			Repanic: true,
		})),
		grpc.StreamInterceptor(mytracelightgrpc.StreamServerInterceptor(mytracelightgrpc.ServerOptions{
			Repanic: true,
		})),
	)

	// Register reflection for debugging
	reflection.Register(server)

	// Start the server
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		mytracelight.CaptureException(err)
		fmt.Printf("Failed to listen: %v\n", err)
		return
	}

	fmt.Println("Server running...")
	if err := server.Serve(listener); err != nil {
		mytracelight.CaptureException(err)
	}
}
```


## Client-Side Usage

```go
import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightgrpc "github.com/Endless-Creative-Corp/mytracelight-go/grpc"
)

func main() {
	// Initialize MyTraceLight
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "your-public-dsn",
	}); err != nil {
		fmt.Printf("MyTraceLight initialization failed: %v\n", err)
	}

	// Create gRPC client with MyTraceLight interceptors
	conn, err := grpc.NewClient(
		"localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(mytracelightgrpc.UnaryClientInterceptor()),
		grpc.WithStreamInterceptor(mytracelightgrpc.StreamClientInterceptor()),
	)
	if err != nil {
		mytracelight.CaptureException(err)
		fmt.Printf("Failed to connect: %v\n", err)
		return
	}
	defer conn.Close()

	client := NewYourServiceClient(conn)

	// Make a request
	_, err = client.YourMethod(context.Background(), &YourRequest{})
	if err != nil {
		mytracelight.CaptureException(err)
		fmt.Printf("Error calling method: %v\n", err)
	}
}
```

## Configuration

Both the server and client interceptors accept options for customization:

### Server Options

```go
type ServerOptions struct {
	// Repanic determines whether the application should re-panic after recovery.
	Repanic bool

	// WaitForDelivery determines if the interceptor should block until events are sent to MyTraceLight.
	WaitForDelivery bool

	// Timeout sets the maximum duration for MyTraceLight event delivery.
	Timeout time.Duration
}
```

## Notes

- The interceptors automatically create and manage a MyTraceLight *Hub for each gRPC request or stream.
- Use the MyTraceLight SDK’s context-based APIs to capture exceptions and add additional context.
- Ensure you handle the context correctly to propagate tracing information across requests.
