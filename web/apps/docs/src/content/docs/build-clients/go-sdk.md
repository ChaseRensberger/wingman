---
title: "Go SDK"
description: "Connect to Wingman and create a session from Go."
---

# Go SDK

Create a session on the local Wingman service and print its ID. Run the application as the same user who started the service.

## Install

In a Go module, replace `VERSION` with the version from `wingman version`, including the leading `v`:

```bash
go get github.com/chaserensberger/wingman/client@VERSION
```

## Connect

`NewLocal` reads the service address and credentials. Save this as `main.go`:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/chaserensberger/wingman/client"
)

func main() {
	ctx := context.Background()
	wingman, err := client.NewLocal(ctx)
	if err != nil {
		log.Fatal(err)
	}

	title := "First session"
	result, err := wingman.CreateSessionWithResponse(ctx, nil, client.CreateSessionRequest{Title: &title})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.JSON201.Id)
}
```

Run `go run main.go`. The printed ID identifies the new session in `wingman session list`.

## Connect to a remote server

Use `client.New` with the server origin and [server credentials](/concepts/authentication). Send credentials only over an encrypted connection.

```go
wingman, err := client.New(
	"https://wingman.example",
	client.WithBasicAuth("wingman", os.Getenv("WINGMAN_PASSWORD")),
)
```

See the [Go client API](/reference/go-client-api) for request methods, streams, and errors.
