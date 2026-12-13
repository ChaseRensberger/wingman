package route

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
)

func BedrockAuth() Auth {
	return AuthFunc(func(req *http.Request) error {
		host := req.URL.Hostname()
		region, domain, ok := strings.Cut(strings.TrimPrefix(host, "bedrock-runtime."), ".")
		if req.URL.Scheme != "https" || !strings.HasPrefix(host, "bedrock-runtime.") || !ok || region == "" || (domain != "amazonaws.com" && domain != "amazonaws.com.cn") {
			return fmt.Errorf("Bedrock signing requires a regional AWS runtime endpoint")
		}
		cfg, err := config.LoadDefaultConfig(req.Context(), config.WithRegion(region))
		if err != nil {
			return err
		}
		credentials, err := cfg.Credentials.Retrieve(req.Context())
		if err != nil {
			return err
		}
		if req.GetBody == nil {
			return fmt.Errorf("cannot sign non-replayable request")
		}
		body, err := req.GetBody()
		if err != nil {
			return err
		}
		defer body.Close()
		hash := sha256.New()
		if _, err := io.Copy(hash, body); err != nil {
			return err
		}
		return v4.NewSigner().SignHTTP(req.Context(), credentials, req, fmt.Sprintf("%x", hash.Sum(nil)), "bedrock", region, time.Now())
	})
}

func AWSEventStream(ctx context.Context, r io.Reader) iter.Seq2[Frame, error] {
	return func(yield func(Frame, error) bool) {
		decoder := eventstream.NewDecoder()
		reader := bufio.NewReader(r)
		for {
			if err := ctx.Err(); err != nil {
				yield(Frame{}, err)
				return
			}
			if _, err := reader.Peek(1); err == io.EOF {
				return
			} else if err != nil {
				yield(Frame{}, err)
				return
			}
			msg, err := decoder.Decode(reader, nil)
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			if err != nil {
				yield(Frame{}, err)
				return
			}
			header := func(key string) string { v, _ := msg.Headers.Get(key).(eventstream.StringValue); return string(v) }
			event := header(":event-type")
			switch header(":message-type") {
			case "exception":
				event = header(":exception-type")
			case "error":
				event = "error"
				if code := header(":error-code"); code != "" {
					msg.Payload, _ = json.Marshal(map[string]string{"code": code, "message": header(":error-message")})
				}
			case "event":
			default:
				yield(Frame{}, fmt.Errorf("invalid AWS stream message type"))
				return
			}
			if event == "" {
				yield(Frame{}, fmt.Errorf("missing AWS event type"))
				return
			}
			if !yield(Frame{Event: event, Data: string(msg.Payload)}, nil) {
				return
			}
		}
	}
}
