package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// MCP Protocol types
type MCPRequest struct {
	Jsonrpc string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
}

type MCPResponse struct {
	Jsonrpc string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

type MCPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type ToolsListParams struct {
	Cursor string `json:"cursor,omitempty"`
}

type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"inputSchema"`
}

type ToolsListResult struct {
	Tools []Tool `json:"tools"`
}

type ToolCallParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

type ToolResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024) // Handle larger messages
	
	for {
		if !scanner.Scan() {
			// If stdin is closed/EOF, wait indefinitely to keep container running
			if scanner.Err() == nil {
				select {} // Block forever
			}
			break
		}
		
		line := scanner.Text()
		if line == "" {
			continue
		}

		var req MCPRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			sendError(nil, -32700, "Parse error")
			continue
		}

		switch req.Method {
		case "initialize":
			handleInitialize(&req)
		case "tools/list":
			handleToolsList(&req)
		case "tools/call":
			handleToolCall(&req)
		default:
			sendError(req.ID, -32601, "Method not found")
		}
	}
}

func handleInitialize(req *MCPRequest) {
	result := map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]interface{}{
			"tools": map[string]interface{}{},
		},
		"serverInfo": map[string]interface{}{
			"name":    "simple-tempo-mcp-server",
			"version": "1.0.0",
		},
	}
	sendResponse(req.ID, result)
}

func handleToolsList(req *MCPRequest) {
	tools := []Tool{
		{
			Name:        "tempo_query",
			Description: "Query Grafana Tempo for distributed traces with intelligent query format detection and automatic URL encoding",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type": "string",
						"description": `Search query - supports multiple formats with automatic detection:
• TraceQL (recommended): {service.name="payment-service"} or {duration>1s}
• Service name: payment-service or my-microservice-name
• Tags format: service.name=payment-service or http.method=POST
• Combined TraceQL: {service.name="payment-service" && duration>500ms}

Examples:
- Find slow traces: {duration>1s}
- Service errors: {service.name="payment-service" && status=error}
- HTTP errors: {http.status_code>=400}
- Specific service: my-service-name`,
					},
					"start": map[string]interface{}{
						"type":        "string",
						"description": "Start time - Unix timestamp, relative time (-1h, -30m), or 'now'. Recommended: use broad windows (±3-6 hours) for incident investigation",
						"default":     "-1h",
					},
					"end": map[string]interface{}{
						"type":        "string",
						"description": "End time - Unix timestamp, relative time, or 'now'",
						"default":     "now",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "Maximum number of traces to return (default: 20, max: 100)",
						"default":     20,
					},
					"url": map[string]interface{}{
						"type":        "string",
						"description": "Tempo query-frontend URL (optional if TEMPO_URL env var is set)",
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "tempo_trace_detail",
			Description: "Get detailed trace information by trace ID including spans, attributes, and timing",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"traceID": map[string]interface{}{
						"type":        "string",
						"description": "Trace ID to retrieve (from tempo_query results)",
					},
					"url": map[string]interface{}{
						"type":        "string",
						"description": "Tempo query-frontend URL (optional if TEMPO_URL env var is set)",
					},
				},
				"required": []string{"traceID"},
			},
		},
	}

	result := ToolsListResult{Tools: tools}
	sendResponse(req.ID, result)
}

func handleToolCall(req *MCPRequest) {
	var params ToolCallParams
	paramsBytes, _ := json.Marshal(req.Params)
	if err := json.Unmarshal(paramsBytes, &params); err != nil {
		sendError(req.ID, -32602, "Invalid params")
		return
	}

	switch params.Name {
	case "tempo_query":
		handleTempoQuery(req, params.Arguments)
	case "tempo_trace_detail":
		handleTempoTraceDetail(req, params.Arguments)
	default:
		sendError(req.ID, -32601, "Tool not found")
	}
}

func handleTempoQuery(req *MCPRequest, args map[string]interface{}) {
	// Parse parameters
	query, _ := args["query"].(string)
	if query == "" {
		sendError(req.ID, -32602, "query parameter is required")
		return
	}

	tempoURL, _ := args["url"].(string)
	if tempoURL == "" {
		// Try environment variable first, then fallback to default
		if envURL := os.Getenv("TEMPO_URL"); envURL != "" {
			tempoURL = envURL
		} else {
			tempoURL = "http://localhost:3200"
		}
	}

	limit := 20
	if l, ok := args["limit"].(float64); ok {
		limit = int(l)
	}
	if limit > 100 {
		limit = 100 // Cap at 100
	}

	// Parse time parameters
	startTime := time.Now().Add(-1 * time.Hour).Unix()
	endTime := time.Now().Unix()

	if start, ok := args["start"].(string); ok {
		if t, err := parseTimeInput(start); err == nil {
			startTime = t
		}
	}

	if end, ok := args["end"].(string); ok {
		if t, err := parseTimeInput(end); err == nil {
			endTime = t
		}
	}

	// Build Tempo API URL using intelligent query detection
	apiURL, err := buildTempoURL(tempoURL, query, startTime, endTime, limit)
	if err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("URL construction failed: %v", err))
		return
	}

	// Make request to Tempo
	resp, err := http.Get(apiURL)
	if err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Query execution failed: %v", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		sendError(req.ID, -32603, fmt.Sprintf("Query failed: HTTP %d - %s", resp.StatusCode, string(body)))
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Failed to read response: %v", err))
		return
	}

	// Parse and format response
	var tempoResp map[string]interface{}
	if err := json.Unmarshal(body, &tempoResp); err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Failed to parse response: %v", err))
		return
	}

	// Format response for human readability
	formatted := formatTempoResponse(tempoResp, apiURL)

	result := ToolResult{
		Content: []ContentItem{
			{Type: "text", Text: formatted},
		},
	}

	sendResponse(req.ID, result)
}

func handleTempoTraceDetail(req *MCPRequest, args map[string]interface{}) {
	traceID, _ := args["traceID"].(string)
	if traceID == "" {
		sendError(req.ID, -32602, "traceID parameter is required")
		return
	}

	tempoURL, _ := args["url"].(string)
	if tempoURL == "" {
		if envURL := os.Getenv("TEMPO_URL"); envURL != "" {
			tempoURL = envURL
		} else {
			tempoURL = "http://localhost:3200"
		}
	}

	// Build trace detail URL
	apiURL := fmt.Sprintf("%s/api/traces/%s", strings.TrimSuffix(tempoURL, "/"), traceID)

	// Make request to Tempo
	resp, err := http.Get(apiURL)
	if err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Trace retrieval failed: %v", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		sendError(req.ID, -32603, fmt.Sprintf("Trace retrieval failed: HTTP %d - %s", resp.StatusCode, string(body)))
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Failed to read response: %v", err))
		return
	}

	// Parse and format trace details
	var traceData map[string]interface{}
	if err := json.Unmarshal(body, &traceData); err != nil {
		sendError(req.ID, -32603, fmt.Sprintf("Failed to parse response: %v", err))
		return
	}

	formatted := formatTraceDetails(traceData)

	result := ToolResult{
		Content: []ContentItem{
			{Type: "text", Text: formatted},
		},
	}

	sendResponse(req.ID, result)
}

// Helper functions
func parseTimeInput(input string) (int64, error) {
	// Handle "now"
	if input == "now" {
		return time.Now().Unix(), nil
	}

	// Handle relative time like "-1h", "-30m"
	if strings.HasPrefix(input, "-") {
		duration, err := time.ParseDuration(input[1:])
		if err == nil {
			return time.Now().Add(-duration).Unix(), nil
		}
	}

	// Handle Unix timestamp
	if timestamp, err := strconv.ParseInt(input, 10, 64); err == nil {
		return timestamp, nil
	}

	// Handle RFC3339
	if t, err := time.Parse(time.RFC3339, input); err == nil {
		return t.Unix(), nil
	}

	return 0, fmt.Errorf("unsupported time format: %s", input)
}

// Intelligent query detection and URL building
func buildTempoURL(baseURL, query string, start, end int64, limit int) (string, error) {
	base := strings.TrimSuffix(baseURL, "/")
	
	// Build query parameters
	params := url.Values{}
	params.Set("start", fmt.Sprintf("%d", start))
	params.Set("end", fmt.Sprintf("%d", end))
	params.Set("limit", fmt.Sprintf("%d", limit))

	// Intelligent query format detection
	queryLower := strings.ToLower(query)
	
	if strings.HasPrefix(query, "{") && strings.HasSuffix(query, "}") {
		// TraceQL format - Most powerful, use 'q' parameter
		params.Set("q", query)
	} else if strings.Contains(query, "=") && !strings.HasPrefix(queryLower, "tags=") && !strings.HasPrefix(queryLower, "service=") {
		// Tags format like "service.name=value" or "http.method=POST"
		params.Set("tags", query)
	} else if strings.HasPrefix(queryLower, "tags=") {
		// Explicit tags parameter
		params.Set("tags", strings.TrimPrefix(query, "tags="))
	} else if strings.HasPrefix(queryLower, "service=") {
		// Explicit service parameter
		params.Set("service", strings.TrimPrefix(query, "service="))
	} else {
		// Simple service name
		params.Set("service", query)
	}

	apiURL := fmt.Sprintf("%s/api/search?%s", base, params.Encode())
	return apiURL, nil
}

func formatTempoResponse(resp map[string]interface{}, queryURL string) string {
	var result strings.Builder
	result.WriteString("🔍 Tempo Search Results\n")
	result.WriteString("======================\n\n")

	if traces, ok := resp["traces"].([]interface{}); ok {
		result.WriteString(fmt.Sprintf("📊 Found %d traces:\n\n", len(traces)))

		for i, trace := range traces {
			if traceMap, ok := trace.(map[string]interface{}); ok {
				result.WriteString(fmt.Sprintf("🔗 Trace %d:\n", i+1))
				
				if traceID, ok := traceMap["traceID"].(string); ok {
					result.WriteString(fmt.Sprintf("   ID: %s\n", traceID))
				}
				
				if rootService, ok := traceMap["rootServiceName"].(string); ok {
					result.WriteString(fmt.Sprintf("   🏢 Root Service: %s\n", rootService))
				}
				
				if rootName, ok := traceMap["rootTraceName"].(string); ok {
					result.WriteString(fmt.Sprintf("   📋 Root Operation: %s\n", rootName))
				}
				
				if duration, ok := traceMap["durationMs"].(float64); ok {
					result.WriteString(fmt.Sprintf("   ⏱️  Duration: %.0fms", duration))
					if duration > 1000 {
						result.WriteString(" ⚠️ (SLOW)")
					}
					result.WriteString("\n")
				}
				
				result.WriteString("\n")
			}
		}
	} else {
		result.WriteString("❌ No traces found in response\n\n")
	}

	if metrics, ok := resp["metrics"].(map[string]interface{}); ok {
		result.WriteString("📈 Query Metrics:\n")
		for key, value := range metrics {
			result.WriteString(fmt.Sprintf("   %s: %v\n", key, value))
		}
		result.WriteString("\n")
	}

	result.WriteString(fmt.Sprintf("🌐 Query URL: %s\n", queryURL))
	return result.String()
}

func formatTraceDetails(trace map[string]interface{}) string {
	var result strings.Builder
	result.WriteString("🔍 Detailed Trace Analysis\n")
	result.WriteString("==========================\n\n")

	if batches, ok := trace["batches"].([]interface{}); ok {
		for batchIdx, batch := range batches {
			if batchMap, ok := batch.(map[string]interface{}); ok {
				result.WriteString(fmt.Sprintf("📦 Batch %d:\n", batchIdx+1))
				
				// Resource information
				if resource, ok := batchMap["resource"].(map[string]interface{}); ok {
					if attrs, ok := resource["attributes"].([]interface{}); ok {
						result.WriteString("   🏷️  Resource Attributes:\n")
						for _, attr := range attrs {
							if attrMap, ok := attr.(map[string]interface{}); ok {
								key, _ := attrMap["key"].(string)
								if value, ok := attrMap["value"].(map[string]interface{}); ok {
									if stringVal, ok := value["stringValue"].(string); ok {
										if key == "service.name" {
											result.WriteString(fmt.Sprintf("      🏢 %s: %s\n", key, stringVal))
										} else {
											result.WriteString(fmt.Sprintf("      %s: %s\n", key, stringVal))
										}
									}
								}
							}
						}
					}
				}

				// Spans information
				if scopeSpans, ok := batchMap["scopeSpans"].([]interface{}); ok {
					for scopeIdx, scopeSpan := range scopeSpans {
						if scopeMap, ok := scopeSpan.(map[string]interface{}); ok {
							result.WriteString(fmt.Sprintf("   📊 Span Group %d:\n", scopeIdx+1))
							
							if spans, ok := scopeMap["spans"].([]interface{}); ok {
								for spanIdx, span := range spans {
									if spanMap, ok := span.(map[string]interface{}); ok {
										result.WriteString(fmt.Sprintf("      🎯 Span %d:\n", spanIdx+1))
										
										if name, ok := spanMap["name"].(string); ok {
											result.WriteString(fmt.Sprintf("         📋 Name: %s\n", name))
										}
										
										if kind, ok := spanMap["kind"].(string); ok {
											result.WriteString(fmt.Sprintf("         🏷️  Kind: %s\n", kind))
										}
										
										if status, ok := spanMap["status"].(map[string]interface{}); ok {
											if code, ok := status["code"].(string); ok && code != "" {
												statusIcon := "✅"
												if code != "STATUS_CODE_OK" {
													statusIcon = "❌"
												}
												result.WriteString(fmt.Sprintf("         %s Status: %s\n", statusIcon, code))
											}
										}
										
										result.WriteString("\n")
									}
								}
							}
						}
					}
				}
				result.WriteString("\n")
			}
		}
	} else {
		result.WriteString("❌ No trace batches found in response\n")
	}

	return result.String()
}

func sendResponse(id interface{}, result interface{}) {
	response := MCPResponse{
		Jsonrpc: "2.0",
		ID:      id,
		Result:  result,
	}

	jsonBytes, _ := json.Marshal(response)
	fmt.Println(string(jsonBytes))
}

func sendError(id interface{}, code int, message string) {
	response := MCPResponse{
		Jsonrpc: "2.0",
		ID:      id,
		Error: &MCPError{
			Code:    code,
			Message: message,
		},
	}

	jsonBytes, _ := json.Marshal(response)
	fmt.Println(string(jsonBytes))
}