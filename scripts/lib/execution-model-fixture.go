// Explicit zero cost local OpenAI protocol fixture. Never calls a provider.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
)

var calls atomic.Int64

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"fixture": true, "calls": calls.Load(), "paidProviderCalls": 0})
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "fixture endpoint", 405)
			return
		}
		var wire struct {
			Messages []struct {
				Role       string `json:"role"`
				Content    string `json:"content"`
				ToolCallID string `json:"tool_call_id"`
			} `json:"messages"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&wire) != nil || len(wire.Messages) < 2 {
			http.Error(w, "bad fixture request", 400)
			return
		}
		calls.Add(1)
		var manifest struct {
			RoleID       string   `json:"roleId"`
			InputDigest  string   `json:"inputDigest"`
			ApprovedURLs []string `json:"approvedURLs"`
			CheckpointID string   `json:"checkpointId"`
		}
		if json.Unmarshal([]byte(wire.Messages[1].Content), &manifest) != nil || manifest.RoleID == "" {
			http.Error(w, "role manifest missing", 400)
			return
		}
		ids := []string{}
		for _, m := range wire.Messages {
			if m.Role == "tool" {
				ids = append(ids, m.ToolCallID)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if len(ids) == 0 {
			names := []string{"collaboration_context_read"}
			if manifest.RoleID == "researcher" {
				for index := range manifest.ApprovedURLs {
					names = append(names, fmt.Sprintf("web_read_%d", index))
				}
				if manifest.CheckpointID != "" {
					names = append(names, "workspace_checkpoint_read")
				}
			} else {
				names = append(names, "collaboration_candidate_read")
				if manifest.RoleID == "analyst" {
					names = append(names, "python_execute_approved")
				}
			}
			tools := []any{}
			for i, name := range names {
				args := "{}"
				if strings.HasPrefix(name, "web_read_") {
					args = fmt.Sprintf(`{"index":%s}`, strings.TrimPrefix(name, "web_read_"))
					name = "web_read"
				}
				tools = append(tools, map[string]any{"id": fmt.Sprintf("%s-tool-%d", manifest.RoleID, i), "type": "function", "function": map[string]any{"name": name, "arguments": args}})
			}
			json.NewEncoder(w).Encode(map[string]any{"id": "explicit-local-fixture-tools", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "", "tool_calls": tools}, "finish_reason": "tool_calls"}}, "usage": map[string]int{"prompt_tokens": 120, "completion_tokens": 30}})
			return
		}
		joined, _ := json.Marshal(wire.Messages)
		evidence := "Actual tool receipts were supplied to this independent role; local protocol fixture is not a paid model quality evaluation."
		if manifest.RoleID == "analyst" && !strings.Contains(string(joined), "researcher") {
			http.Error(w, "researcher evidence missing", 400)
			return
		}
		verdict := "candidate"
		if manifest.RoleID == "reviewer" {
			verdict = "pass"
		}
		result := map[string]any{"inputDigest": manifest.InputDigest, "roleId": manifest.RoleID, "summary": manifest.RoleID + " bounded conclusion (explicit local fixture)", "findings": []string{evidence}, "receiptIds": ids, "verdict": verdict}
		content, _ := json.Marshal(result)
		json.NewEncoder(w).Encode(map[string]any{"id": "explicit-local-fixture-final", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 150, "completion_tokens": 50}})
	})
	log.Fatal(http.ListenAndServe("0.0.0.0:8820", nil))
}
