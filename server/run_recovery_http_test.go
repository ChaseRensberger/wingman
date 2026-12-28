package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/store"
	"github.com/chaserensberger/wingman/store/memory"
)

func TestRunCancellationRequestPaths(t *testing.T) {
	for _, workflow := range []string{"production", "proxied-development"} {
		t.Run(workflow, func(t *testing.T) {
			frontend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("API request reached the frontend: %s", r.URL.Path)
			}))
			defer frontend.Close()
			data := memory.NewStore()
			owner, err := data.EnsureDefaultClient()
			if err != nil {
				t.Fatal(err)
			}
			cfg := Config{Store: data, Username: "test", Password: "recovery-test-password"}
			if workflow == "proxied-development" {
				cfg.ConsoleDevURL = frontend.URL
			}
			server := New(cfg)
			defer server.Close(context.Background())
			host := httptest.NewServer(server)
			defer host.Close()
			target := host.URL
			for _, specific := range []bool{false, true} {
				sid := fmt.Sprintf("ses_cancel_%t", specific)
				if err := data.CreateSession(&store.Session{ID: sid, ClientID: owner.ID}); err != nil {
					t.Fatal(err)
				}
				admitted, err := data.AdmitSessionRun(t.Context(), store.SessionRun{SessionID: sid})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := data.ClaimNextSessionRun(t.Context(), sid); err != nil {
					t.Fatal(err)
				}
				runCtx, cancel := context.WithCancel(t.Context())
				defer cancel()
				server.runs.mu.Lock()
				server.runs.runCancel[sid] = cancel
				server.runs.runIDs[sid] = admitted.Run.ID
				server.runs.mu.Unlock()
				path := "/sessions/" + sid + "/abort"
				if specific {
					path = "/sessions/" + sid + "/runs/" + admitted.Run.ID + "/abort"
				}
				request, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, target+path, nil)
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
				if response.StatusCode != http.StatusUnauthorized {
					t.Fatalf("unauthenticated cancellation = %d", response.StatusCode)
				}
				request.SetBasicAuth("test", "recovery-test-password")
				response, err = http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				if specific {
					var cancelled api.SessionRun
					err = json.NewDecoder(response.Body).Decode(&cancelled)
					if err != nil || cancelled.Status != "aborted" || cancelled.ErrorType != "cancelled" {
						response.Body.Close()
						t.Fatalf("cancellation response = %#v, %v", cancelled, err)
					}
				}
				response.Body.Close()
				want := http.StatusOK
				if specific {
					want = http.StatusAccepted
				}
				if response.StatusCode != want || runCtx.Err() == nil {
					t.Fatalf("cancel = %d, context = %v", response.StatusCode, runCtx.Err())
				}
				request, _ = http.NewRequestWithContext(t.Context(), http.MethodGet, target+"/sessions/"+sid+"/runs/"+admitted.Run.ID, nil)
				request.SetBasicAuth("test", "recovery-test-password")
				response, err = http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				var saved api.SessionRun
				err = json.NewDecoder(response.Body).Decode(&saved)
				response.Body.Close()
				if err != nil || saved.Status != "aborted" || saved.ErrorType != "cancelled" {
					t.Fatalf("saved cancellation = %#v, %v", saved, err)
				}
			}
		})
	}
}
