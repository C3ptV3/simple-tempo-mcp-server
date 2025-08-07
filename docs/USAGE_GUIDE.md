# Usage Guide for AI Assistants

## Overview
The Improved Tempo MCP Server provides AI assistants with powerful capabilities to query and analyze distributed tracing data from Grafana Tempo. This guide explains how to effectively use the available tools.

## Available Tools

### 1. `tempo_query` - Search for traces
Query Grafana Tempo for distributed traces using intelligent format detection.

### 2. `tempo_trace_detail` - Get detailed trace information  
Retrieve comprehensive information about a specific trace using its trace ID.

## Query Format Guidelines

### ✅ TraceQL Queries (RECOMMENDED)
TraceQL is the most powerful query language. The server automatically detects and properly encodes TraceQL syntax.

**Format:** `{field=value}` or `{field operator value}`

**Examples:**
- Find slow traces: `{duration>1s}`
- Service-specific traces: `{service.name="payment-service"}`  
- Error traces: `{status=error}`
- HTTP errors: `{http.status_code>=400}`
- Combined conditions: `{service.name="payment-service" && duration>500ms}`
- Resource attributes: `{resource.service.name="api-gateway"}`

### ✅ Service Name Queries
**Format:** Just the service name
**Examples:**
- `payment-service`
- `user-authentication-service`
- `api-gateway`

### ✅ Tags Format Queries  
**Format:** `key=value` or `tags=key=value`
**Examples:**
- `service.name=payment-service`
- `http.method=POST`
- `tags=service.name=payment-service`

## Time Range Strategy

### Best Practices:
1. **Use broad time windows** - Always search ±3-6 hours around incident time
2. **Unix timestamps** work best for precision
3. **Relative times** are convenient: `-1h`, `-30m`, `-6h`

### Time Format Examples:
- Recent traces: `start=-1h, end=now`
- Around specific incident: `start=1754454996, end=1754541396`  
- Broad investigation: `start=-6h, end=now`
- RFC3339: `start=2025-01-06T12:30:00Z`

## Common Investigation Patterns

### 1. Service Performance Issues
```json
{
  "tool": "tempo_query",
  "query": "{service.name=\"SERVICE_NAME\" && duration>1s}",
  "start": "-6h",
  "end": "now", 
  "limit": 50
}
```

### 2. Error Investigation
```json
{
  "tool": "tempo_query",
  "query": "{service.name=\"SERVICE_NAME\" && status=error}",
  "start": "-3h",
  "end": "now",
  "limit": 20
}
```

### 3. HTTP Error Analysis
```json
{
  "tool": "tempo_query", 
  "query": "{http.status_code>=400}",
  "start": "-2h",
  "end": "now",
  "limit": 30
}
```

### 4. Cross-Service Issues
```json
{
  "tool": "tempo_query",
  "query": "{span.name=\"database-call\" && duration>500ms}",
  "start": "-4h", 
  "end": "now",
  "limit": 25
}
```

## Response Analysis

### Trace Information Available:
- **traceID**: Unique identifier for detailed analysis
- **rootServiceName**: Entry point service  
- **rootTraceName**: High-level operation name
- **durationMs**: Total trace duration
- **Service relationships**: Inferred from spans

### Follow-up Actions:
1. Use `tempo_trace_detail` with interesting trace IDs
2. Identify patterns in error traces
3. Correlate slow traces with specific services
4. Timeline analysis of incidents

## Troubleshooting Tips

### If No Results:
1. **Expand time range** - Try ±6 hours instead of ±1 hour
2. **Simplify query** - Use just service name instead of complex TraceQL
3. **Check service names** - Use exact names from your infrastructure
4. **Verify time format** - Use Unix timestamps for precision

### Query Optimization:
1. Start with broad queries, then narrow down
2. Use service name first to verify data exists  
3. Add conditions incrementally
4. Consider trace sampling rates in your results

## Example Investigation Workflow

### Step 1: Verify Service Data
```json
{
  "tool": "tempo_query",
  "query": "payment-service", 
  "start": "-1h",
  "end": "now"
}
```

### Step 2: Find Performance Issues
```json
{
  "tool": "tempo_query",
  "query": "{service.name=\"payment-service\" && duration>1s}",
  "start": "-3h", 
  "end": "now"
}
```

### Step 3: Investigate Errors  
```json
{
  "tool": "tempo_query",
  "query": "{service.name=\"payment-service\" && status=error}",
  "start": "-3h",
  "end": "now"
}
```

### Step 4: Deep Dive on Specific Trace
```json
{
  "tool": "tempo_trace_detail",
  "traceID": "[from previous results]"
}
```

## Advanced Query Examples

### Complex TraceQL Queries
```bash
# Find slow database operations
{span.name=~".*db.*" && duration>500ms}

# API errors with user context
{http.status_code>=400 && user.id!=""}

# Cross-service communication issues  
{service.name="api-gateway" && downstream.service.name="payment-service"}

# Resource-based filtering
{resource.service.version="v2.1" && duration>1s}
```

### Time-based Analysis
```bash
# Peak hours analysis
start=-8h, end=-6h

# Incident correlation  
start=1754454996, end=1754458596  # 1-hour window

# Trend analysis
start=-24h, end=now, limit=100
```

## Important Notes

- **URL Encoding**: Server handles this automatically - use raw TraceQL syntax
- **Time Flexibility**: Always use broader time ranges than you think you need
- **Service Names**: Use exact service names from your deployment  
- **Sampling**: Remember that traces may be sampled - adjust expectations accordingly
- **Tempo Version**: This server is compatible with Tempo instances that support TraceQL

## Response Format

### Query Results
- 🔍 **Formatted Headers**: Clear section markers
- 📊 **Trace Summary**: ID, service, operation, duration  
- ⚠️ **Performance Indicators**: Slow trace warnings
- 🌐 **Query URL**: For debugging and verification

### Trace Details
- 📦 **Batch Information**: Resource grouping
- 🏷️ **Attributes**: Service and resource metadata
- 🎯 **Span Details**: Individual operation information
- ✅/❌ **Status Indicators**: Visual status representation

Use this MCP server to efficiently investigate distributed tracing data and correlate performance issues across your microservices architecture.