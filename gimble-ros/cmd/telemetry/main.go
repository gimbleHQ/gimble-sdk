package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"gimble.dev/gimble-ros/chat"
	"gimble.dev/gimble-ros/chat/ingest"
	"gimble.dev/gimble-ros/chat/tools"
	"gimble.dev/gimble-ros/internal/ros"
)

// version is set at build time via -ldflags
var version = "dev"

type sessionEntry struct {
	session  *chat.ChatSession
	lastUsed time.Time
}

var (
	sessions   = map[string]*sessionEntry{}
	sessionsMu sync.Mutex
)

const sessionTTL = 30 * time.Minute

func main() {
	host := envOr("GIMBLE_TRACE_HOST", "0.0.0.0")
	port := envOr("GIMBLE_TRACE_PORT", "8001")
	container := os.Getenv("GIMBLE_ROS_DOCKER_CONTAINER")

	var runner ros.Runner
	if container != "" {
		runner = ros.DockerRunner{Container: container}
		log.Printf("[gimble-telemetry] using DockerRunner (container: %s)", container)
	} else {
		runner = ros.ExecRunner{}
		log.Printf("[gimble-telemetry] using ExecRunner (ros2 on PATH)")
	}

	go reapSessions()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /graph", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ros.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		graph, err := ros.CollectSystemGraph(ctx, runner)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, graph.JSON())
	})

	mux.HandleFunc("GET /logs", func(w http.ResponseWriter, r *http.Request) {
		logs, err := ros.CollectNodeLogs("")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, logs.JSON())
	})

	mux.HandleFunc("GET /diagnostics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ros.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		graph, err := ros.CollectSystemGraph(ctx, runner)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		topicNames := make([]string, 0, len(graph.Topics))
		for _, t := range graph.Topics {
			topicNames = append(topicNames, t.Name)
		}
		nodeNames := make([]string, 0, len(graph.Nodes))
		for _, n := range graph.Nodes {
			nodeNames = append(nodeNames, n.Name)
		}
		diag := ros.CollectDiagnostics(ctx, runner, topicNames, nodeNames)
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.MarshalIndent(diag, "", "  ")
		w.Write(b)
	})

	mux.HandleFunc("POST /trace", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ros.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		session, err := ros.StartROS2Trace(ctx, runner, "")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"session": session})
	})

	mux.HandleFunc("POST /analyze", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ros.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		var topics []string
		if r.Body != nil {
			var body struct {
				TopicSamples []string `json:"topic_samples"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && len(body.TopicSamples) > 0 {
				topics = body.TopicSamples
			}
		}
		result, err := tools.AnalyzeROSSystemWithTopics(ctx, runner, topics)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.MarshalIndent(result, "", "  ")
		w.Write(b)
	})

	mux.HandleFunc("POST /chat", func(w http.ResponseWriter, r *http.Request) {
		handleChat(w, r, runner)
	})

	mux.HandleFunc("POST /chat/refresh", func(w http.ResponseWriter, r *http.Request) {
		handleChatRefresh(w, r)
	})

	mux.HandleFunc("GET /chat/sessions", func(w http.ResponseWriter, r *http.Request) {
		handleChatSessions(w)
	})

	addr := host + ":" + port
	log.Printf("[gimble-telemetry] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

type chatReq struct {
	Question  string `json:"question"`
	SessionID string `json:"session_id,omitempty"`
}

type chatResp struct {
	Answer    string `json:"answer"`
	SessionID string `json:"session_id"`
}

func handleChat(w http.ResponseWriter, r *http.Request, runner ros.Runner) {
	var req chatReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if req.Question == "" {
		http.Error(w, `"question" field is required`, http.StatusBadRequest)
		return
	}

	entry, err := getOrCreateSession(req.SessionID, runner, r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	answer, err := entry.session.Ask(r.Context(), req.Question)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sessionsMu.Lock()
	entry.lastUsed = time.Now()
	sessionsMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(chatResp{Answer: answer, SessionID: req.SessionID})
}

func handleChatRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	sessionsMu.Lock()
	entry, ok := sessions[req.SessionID]
	sessionsMu.Unlock()
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	summary, err := entry.session.Refresh(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sessionsMu.Lock()
	entry.lastUsed = time.Now()
	sessionsMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"diff_summary": summary})
}

func handleChatSessions(w http.ResponseWriter) {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()

	type info struct {
		SessionID string `json:"session_id"`
		Messages  int    `json:"messages"`
		LastUsed  string `json:"last_used"`
	}
	var list []info
	for id, e := range sessions {
		list = append(list, info{
			SessionID: id,
			Messages:  e.session.HistoryLen(),
			LastUsed:  e.lastUsed.Format(time.RFC3339),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

func getOrCreateSession(id string, runner ros.Runner, ctx context.Context) (*sessionEntry, error) {
	sessionsMu.Lock()
	if entry, ok := sessions[id]; ok && id != "" {
		sessionsMu.Unlock()
		return entry, nil
	}
	sessionsMu.Unlock()

	if id == "" {
		id = randomID()
	}

	store, err := tools.DefaultSnapshotStore()
	if err != nil {
		return nil, err
	}
	pipeline, _ := ingest.NewPipelineFromEnv()
	sess := chat.NewChatSession(runner, pipeline, store)

	if err := sess.CollectInitialContext(ctx); err != nil {
		return nil, fmt.Errorf("collecting initial context: %w", err)
	}

	entry := &sessionEntry{session: sess, lastUsed: time.Now()}
	sessionsMu.Lock()
	sessions[id] = entry
	sessionsMu.Unlock()

	return entry, nil
}

func reapSessions() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		sessionsMu.Lock()
		for id, e := range sessions {
			if time.Since(e.lastUsed) > sessionTTL {
				delete(sessions, id)
				log.Printf("[gimble-telemetry] reaped session %s", id)
			}
		}
		sessionsMu.Unlock()
	}
}

func randomID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
