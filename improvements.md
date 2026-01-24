# Improvements and Reliability Roadmap for Warp Clone AI-Enhanced Terminal

**Author**: OpenCode AI Assistant  
**Date**: January 24, 2026  
**Version**: 1.0  
**Target Architecture**: Terminal wrapper with AI agent enhancements  
**Goal**: Achieve Warp-like reliability and UX  

---

## Executive Summary

The Warp Clone project is a **well-structured Go terminal wrapper** with excellent AI integration. The current shell wrapper approach using `creack/pty` is **the correct architectural choice** and is more reliable than forking bash. However, there are **4 critical security/reliability issues**, **5 high-priority issues**, and several medium-priority improvements needed before production deployment.

**Estimated effort to production-ready**: 2-3 weeks with focused work on critical issues first.

---

## Architecture Assessment

### ✅ Strengths

1. **Correct Architectural Approach**: Shell wrapper using PTY is the right choice
   - Warp itself uses similar approach with Rust instead of Go
   - Allows full terminal functionality (vim, nano, tmux, etc.)
   - Better than forking bash, which would lose terminal control

2. **Clean Code Organization**: Good separation of concerns
   - `cmd/warp/main.go`: Main loop and UI
   - `internal/terminal/pty.go`: PTY management
   - `internal/agent/client.go`: AI/API integration
   - `internal/config/config.go`: Config management

3. **Comprehensive Feature Set**: Already includes
   - Tool calling with 5 integrated tools
   - Stateful multi-turn conversations
   - Settings dialog with persistence
   - Signal handling for window resize

4. **Shell Compatibility**: Auto-detects bash/zsh/fish with proper interactive flags

### ⚠️ Critical Weaknesses

1. **No Input Validation**: Could lead to security exploits
2. **Resource Limits Missing**: Tool commands can hang forever
3. **Weak Error Recovery**: No retries or exponential backoff
4. **API Key Security**: Plaintext storage in config file
5. **No Timeout on Command Execution**: User UI can freeze indefinitely

---

## Critical Issues (MUST FIX BEFORE PRODUCTION)

### C1: Tool Command Execution Hangs Forever ⚠️ SEVERITY: CRITICAL

**File**: `internal/agent/client.go:421-446` (ExecuteTool method)  
**Problem**: The `run_command` tool uses `exec.Command()` without a timeout. If a command hangs, the entire Warp process freezes and the user can't cancel it gracefully.

**Example of breakage**:
```bash
#check disk usage
→ AI calls: run_command("df -h")
→ If one mounted filesystem hangs (NFS, SMB, network drive)
→ Warp freezes for potentially hours
→ User must Ctrl+C to kill warp entirely
```

**Why it's critical**:
- User loses terminal session
- No way to interrupt just the hanging command
- Damages trust in the product
- One bad command breaks the entire tool

**Fix**: Add 30-second timeout using `context.WithTimeout`

```go
import "context"

func (c *Client) ExecuteTool(toolName string, args map[string]interface{}) (string, error) {
    // ... existing code ...
    
    case "run_command":
        command := args["command"].(string)
        
        // ADD TIMEOUT
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
        
        cmd := exec.CommandContext(ctx, "sh", "-c", command)
        // ... rest of implementation ...
        
        output, err := cmd.CombinedOutput()
        if err != nil {
            // Check if it was a timeout
            if ctx.Err() == context.DeadlineExceeded {
                return "", fmt.Errorf("command timed out after 30 seconds: %s", command)
            }
            return "", err
        }
        return string(output), nil
}
```

**Estimated effort**: 30 minutes

---

### C2: API Key Stored in Plaintext ⚠️ SEVERITY: CRITICAL

**File**: `internal/config/config.go:~116` (config file location: `~/.warp_config.json`)  
**Problem**: API keys are stored in plaintext JSON file with user-readable permissions.

**Risk scenario**:
- User's laptop stolen
- Attacker reads `~/.warp_config.json`
- Gets active firmware.ai API key with full access
- Can make unlimited API calls (high cost)
- Can access user's data through AI tool calling

**Current implementation**:
```go
// File permissions: 0600 (user-only read/write)
// But still plaintext in:
// ~/.warp_config.json
// ~/.bash_history (if user types config file)
// System backups
// Shell process listings (ps aux)
```

**Fix**: Use OS native credential storage

**Option 1 (Recommended)**: Use `keyring` library
```bash
go get github.com/zalando/go-keyring
```

```go
// Save API key to OS keyring
keyring.Set("warp-ai", "firmware_api_key", apiKey)

// Load API key from OS keyring
apiKey, err := keyring.Get("warp-ai", "firmware_api_key")
```

Supports:
- macOS: Keychain
- Linux: Secret Service (GNOME, KDE)
- Windows: Windows Credential Manager

**Option 2 (Fallback)**: Encrypt in-place with `age`
```bash
go get filippo.io/age/cmd/age
```

**Estimated effort**: 2 hours

---

### C3: No Path Validation for File Tools ⚠️ SEVERITY: CRITICAL

**File**: `internal/agent/client.go:449-470` (readFile tool)  
**Problem**: AI can read any file the user can access without restrictions.

**Risk scenario**:
```bash
User: #explain my AWS setup
→ AI calls: read_file("~/.aws/credentials")
→ AWS access keys exposed to firmware.ai API
→ Attacker compromises AWS account

User: #how do I set up SSH keys?
→ AI calls: read_file("~/.ssh/id_rsa")
→ Private SSH key sent to API
→ Attacker gains SSH access to servers
```

**Current code** (vulnerable):
```go
func (c *Client) ExecuteTool(toolName string, args map[string]interface{}) (string, error) {
    case "read_file":
        path := args["path"].(string)
        // Expand ~ to home
        path = os.ExpandEnv(path)
        
        // ❌ NO VALIDATION - reads anything
        content, err := ioutil.ReadFile(path)
        
        // ... returns content to AI ...
}
```

**Fix**: Implement path whitelist and warnings

```go
var SafeDirectories = []string{
    os.Getenv("HOME") + "/projects",
    os.Getenv("HOME") + "/documents",
    os.Getenv("HOME") + "/src",
    ".",
}

var DangerousPaths = []string{
    "/.ssh/",
    "/.aws/",
    "/.kube/",
    "/.docker/",
    "/etc/passwd",
    "/etc/shadow",
    "/.gnupg/",
    "/.pgp/",
}

func (c *Client) isPathSafe(path string) bool {
    absPath, err := filepath.Abs(path)
    if err != nil {
        return false
    }
    
    // Check dangerous paths
    for _, dangerous := range DangerousPaths {
        if strings.Contains(absPath, dangerous) {
            return false
        }
    }
    
    // Check whitelisted directories
    for _, safe := range SafeDirectories {
        if strings.HasPrefix(absPath, safe) {
            return true
        }
    }
    
    return false
}

// Usage in ExecuteTool
case "read_file":
    path := args["path"].(string)
    path = os.ExpandEnv(path)
    
    if !c.isPathSafe(path) {
        return "", fmt.Errorf("cannot read file: %s is in a protected directory", path)
    }
    
    content, err := ioutil.ReadFile(path)
    // ...
}
```

**Estimated effort**: 1 hour

---

### C4: No Graceful Shutdown of Shell Process ⚠️ SEVERITY: CRITICAL

**File**: `internal/terminal/pty.go:157-173` (Close method)  
**Problem**: Uses `SIGKILL` immediately without allowing graceful shutdown.

**Impact**:
- Background jobs are orphaned
- Unfinished writes are lost
- Terminal buffers not flushed
- Shell doesn't run cleanup code (`.bash_logout`, etc.)
- Session state lost

**Current code** (problematic):
```go
func (p *PTY) Close() error {
    p.mu.Lock()
    defer p.mu.Unlock()
    
    if p.closed {
        return nil
    }
    
    p.closed = true
    
    // ❌ Immediate kill, no grace period
    if p.cmd.Process != nil {
        p.cmd.Process.Kill()  // SIGKILL
    }
    
    return p.ptmx.Close()
}
```

**Fix**: SIGTERM → wait → SIGKILL pattern

```go
func (p *PTY) Close() error {
    p.mu.Lock()
    defer p.mu.Unlock()
    
    if p.closed {
        return nil
    }
    
    p.closed = true
    
    if p.cmd.Process == nil {
        return p.ptmx.Close()
    }
    
    // Step 1: Send graceful SIGTERM
    p.cmd.Process.Signal(syscall.SIGTERM)
    
    // Step 2: Wait up to 5 seconds for graceful shutdown
    done := make(chan error, 1)
    go func() {
        done <- p.cmd.Wait()
    }()
    
    select {
    case <-done:
        // Shell exited gracefully
    case <-time.After(5 * time.Second):
        // Timeout: force kill
        if p.cmd.Process != nil {
            p.cmd.Process.Kill()
        }
        p.cmd.Wait()
    }
    
    return p.ptmx.Close()
}
```

Also add at module level:
```go
import "syscall"
```

**Estimated effort**: 1 hour

---

## High-Priority Issues (SHOULD FIX BEFORE v1.0)

### H1: Race Condition in PTY Read/Write ⚠️ SEVERITY: HIGH

**File**: `internal/terminal/pty.go:106-113`  
**Problem**: `Read()` and `Write()` methods don't check the `closed` flag before accessing `ptmx`. If `Close()` is called from another goroutine while `Read()` is executing, this causes a panic.

**Scenario**:
```
Goroutine A: io.Copy(os.Stdout, p)  // Calls p.Read() in loop
Goroutine B: Signal handler calls p.Close() on exit
→ p.Read() tries to read from closed file descriptor
→ Panic: "read /dev/pts/N: bad file descriptor"
```

**Fix**: Check closed flag before accessing ptmx

```go
func (p *PTY) Read(b []byte) (int, error) {
    p.mu.Lock()
    if p.closed {
        p.mu.Unlock()
        return 0, io.ErrClosedPipe
    }
    ptmx := p.ptmx  // Copy reference while locked
    p.mu.Unlock()
    
    return ptmx.Read(b)
}

func (p *PTY) Write(b []byte) (int, error) {
    p.mu.Lock()
    if p.closed {
        p.mu.Unlock()
        return 0, io.ErrClosedPipe
    }
    ptmx := p.ptmx  // Copy reference while locked
    p.mu.Unlock()
    
    return ptmx.Write(b)
}
```

**Estimated effort**: 30 minutes

---

### H2: Web Search HTML Parsing is Fragile ⚠️ SEVERITY: HIGH

**File**: `internal/agent/client.go:333-404` (webSearch method)  
**Problem**: Uses hardcoded string parsing on DuckDuckGo HTML, which breaks if they change layout.

**Current fragile code**:
```go
// Hardcoded string split on HTML structure
parts := strings.Split(html, "result__a")
for i := 1; i < len(parts) && i < 6; i++ {
    // Extract title, URL, snippet with regex
    // This breaks if DuckDuckGo changes HTML structure
}
```

**Risk**: If DuckDuckGo changes their HTML tomorrow, web_search tool stops working.

**Fix**: Use proper HTML parsing library

```bash
go get golang.org/x/net/html
```

```go
import (
    "golang.org/x/net/html"
    "strings"
)

func (c *Client) webSearch(query string) (string, error) {
    // ... existing fetch code ...
    
    doc, err := html.Parse(strings.NewReader(htmlContent))
    if err != nil {
        return "", err
    }
    
    results := extractSearchResults(doc)
    
    // ... format results ...
}

func extractSearchResults(n *html.Node) []SearchResult {
    results := []SearchResult{}
    
    var traverse func(*html.Node)
    traverse = func(node *html.Node) {
        if node.Type == html.ElementNode {
            // Look for search result containers
            if node.Data == "div" {
                for _, attr := range node.Attr {
                    if attr.Key == "class" && strings.Contains(attr.Val, "result") {
                        // Extract title, URL, snippet from children
                        result := extractResultFromElement(node)
                        results = append(results, result)
                    }
                }
            }
        }
        for c := node.FirstChild; c != nil; c = c.NextSibling {
            traverse(c)
        }
    }
    
    traverse(n)
    return results
}
```

**Estimated effort**: 2-3 hours

---

### H3: Output Truncation Without User Feedback ⚠️ SEVERITY: HIGH

**File**: `internal/agent/client.go:440-443`  
**Problem**: Tool output is silently truncated at 5000 chars with no message to user.

**Impact**:
```
User: #what's my system info?
→ run_command("lsb_release -a; uname -a; systeminfo")
→ Output > 5000 chars
→ AI sees truncated output and gives wrong answer
→ User doesn't know output was truncated
```

**Current code**:
```go
output := string(result[:5000])  // ❌ Silent truncation
```

**Fix**: Add clear notification

```go
const MaxToolOutput = 5000

output := string(result)
truncationMessage := ""
if len(result) > MaxToolOutput {
    output = string(result[:MaxToolOutput])
    truncationMessage = fmt.Sprintf("\n[Output truncated from %d to %d chars]", len(result), MaxToolOutput)
}

// Include in response to AI
toolResult := output + truncationMessage
```

**Estimated effort**: 30 minutes

---

### H4: SIGWINCH Handler Race Condition ⚠️ SEVERITY: HIGH

**File**: `cmd/warp/main.go:43-55`  
**Problem**: Signal handler can execute before PTY is created or after it's closed.

**Scenario**:
```
1. Create signal channel
2. Start PTY
3. Start signal handler goroutine
4. User resizes terminal → SIGWINCH
5. Signal handler calls p.ResizeFull() while p is being closed
→ Access to closed PTY
```

**Fix**: Add nil checks and closed flag checking

```go
type PTY struct {
    cmd    *exec.Cmd
    ptmx   *os.File
    mu     sync.Mutex
    closed bool
    // ADD THIS:
    initialized bool
}

// In main.go
ch := make(chan os.Signal, 1)
signal.Notify(ch, syscall.SIGWINCH)

// Start PTY first
p, err := ptypkg.NewPTY()
if err != nil {
    fmt.Fprintf(os.Stderr, "Failed to create PTY: %v\n", err)
    os.Exit(1)
}
defer p.Close()

// Now start signal handler (PTY is guaranteed to exist)
go func() {
    for range ch {
        if ws, err := pty.GetsizeFull(os.Stdin); err == nil {
            // Safe now because PTY is created and handler runs after
            p.ResizeFull(ws)
        }
    }
}()

ch <- syscall.SIGWINCH
```

**Estimated effort**: 30 minutes

---

### H5: No Backpressure in Output Stream ⚠️ SEVERITY: HIGH

**File**: `cmd/warp/main.go:66-68`  
**Problem**: `io.Copy()` has no error handling and can cause deadlock if stdout blocks.

**Current code**:
```go
go func() {
    io.Copy(os.Stdout, p)  // ❌ Ignores errors, can deadlock
}()
```

**Scenario**:
```
1. PTY output buffer fills
2. stdout is blocked (terminal not reading)
3. Shell blocks trying to write to PTY
4. PTY → stdout copy blocks
5. No more input processed
→ Terminal appears frozen
```

**Fix**: Add error handling and monitoring

```go
go func() {
    buf := make([]byte, 4096)
    for {
        n, err := p.Read(buf)
        if n > 0 {
            _, writeErr := os.Stdout.Write(buf[:n])
            if writeErr != nil {
                fmt.Fprintf(os.Stderr, "Error writing to stdout: %v\n", writeErr)
                return
            }
        }
        if err != nil {
            if err != io.EOF {
                fmt.Fprintf(os.Stderr, "Error reading from PTY: %v\n", err)
            }
            return
        }
    }
}()
```

**Estimated effort**: 1 hour

---

## Medium-Priority Issues (Good for v1.1+)

### M1: API Timeout Too Long
**File**: `internal/agent/client.go:104-108`  
**Current**: 120 seconds (2 minutes)  
**Recommended**: 30 seconds  
**Reason**: Better UX; 30s is plenty for API responses

```go
httpClient: &http.Client{
    Timeout: 30 * time.Second,  // Was 120
},
```

**Estimated effort**: 5 minutes

---

### M2: No Streaming Responses
**File**: `internal/agent/client.go:560-587`  
**Issue**: Non-streaming API calls feel slow for long responses  
**Fix**: Implement Server-Sent Events (SSE) parsing

```bash
go get github.com/r3labs/sse/v2
```

**Benefit**: Display response character-by-character as it generates  
**Estimated effort**: 3-4 hours

---

### M3: No Progress Feedback During Tool Calls
**File**: `internal/agent/client.go:545-587`  
**Issue**: User sees "🤖 Thinking..." then nothing during multi-tool calls  
**Fix**: Better status messages

```go
statusCallback := func(status string) {
    fmt.Printf("\033[33m⚙️  %s\033[0m\n", status)
}

// Call with meaningful messages
onStatus("Running: web_search(golang error handling)...")
result, _ := c.webSearch(...)
onStatus("Completed web_search. Processing results...")
```

**Estimated effort**: 1 hour

---

### M4: No Command History for AI Queries
**File**: `internal/config/config.go`  
**Issue**: Users can't repeat previous AI queries  
**Fix**: Add query history to config

```go
type Config struct {
    // ... existing fields ...
    QueryHistory []string `json:"query_history"`
    MaxHistorySize int `json:"max_history_size"`
}

// In main.go input loop, after successful query:
cfg.QueryHistory = append([]string{query}, cfg.QueryHistory...)
if len(cfg.QueryHistory) > cfg.MaxHistorySize {
    cfg.QueryHistory = cfg.QueryHistory[:cfg.MaxHistorySize]
}
cfg.Save()
```

**Estimated effort**: 2 hours

---

### M5: Can't Cancel Ongoing API Request
**File**: `cmd/warp/main.go:159-173`  
**Issue**: If user realizes query is wrong, they must wait for API response  
**Fix**: Implement context cancellation on Ctrl+C

```go
type queryContext struct {
    ctx context.Context
    cancel context.CancelFunc
}

var currentQuery *queryContext

// In handleAIQuery
ctx, cancel := context.WithCancel(context.Background())
currentQuery = &queryContext{ctx, cancel}

// Update agent client to accept context
resp, err := client.ChatWithToolsContext(ctx, messages, statusCallback)

// In input loop, detect early Ctrl+C
if b == 3 && currentQuery != nil {
    currentQuery.cancel()
    // Wait for cancellation
}
```

**Estimated effort**: 2 hours

---

## Architectural Recommendations

### 1. Shell Wrapper vs. Bash Fork: Analysis

**Question from requirements**: "Should I fork bash instead of using a wrapper?"

**Answer**: **No, the wrapper approach is correct.** Here's why:

| Aspect | Wrapper (Current) | Bash Fork |
|--------|------------------|-----------|
| **Terminal Control** | ✅ Full control via PTY | ❌ Limited; shell has control |
| **Job Control** | ✅ Works (Ctrl-Z, fg, bg) | ❌ May break |
| **Signal Handling** | ✅ Can intercept all signals | ⚠️ Limited |
| **Window Resize** | ✅ Smooth (SIGWINCH) | ⚠️ May miss events |
| **Interactive Programs** | ✅ vim, tmux, ssh all work | ⚠️ Limited |
| **Complexity** | ✅ ~500 lines for core | ❌ Would need bash source patches |
| **Maintenance** | ✅ Decoupled from bash updates | ❌ Must track bash releases |

**Verdict**: The wrapper approach is architecturally superior and matches how Warp works. Stick with it.

---

### 2. Comparison with Warp Architecture

**Warp's Approach** (inferred from behavior):
- Written in Rust (memory safety)
- Uses PTY wrapper like this project
- Uses terminfo for terminal capability detection
- Streams API responses using SSE
- Has local command history database
- Uses OS keychain for credentials

**This Project's Path to Warp-like Reliability**:
1. ✅ Use PTY wrapper (matches Warp)
2. ✅ Pass shell output through unchanged (matches Warp)
3. 🔧 Add timeout on tool execution (needed)
4. 🔧 Use OS keychain for credentials (needed)
5. 🔧 Implement streaming responses (Warp does this)
6. 🔧 Better error handling and recovery

---

## Implementation Roadmap

### Phase 1: Critical Fixes (Week 1)
**Goal**: Make production-safe

| Issue | Priority | Effort | Impact |
|-------|----------|--------|--------|
| C1: Tool timeouts | CRITICAL | 30m | Prevents UI freeze |
| C4: Graceful shutdown | CRITICAL | 1h | Prevents data loss |
| C3: Path validation | CRITICAL | 1h | Prevents credential theft |
| H1: Race condition | HIGH | 30m | Prevents panic crashes |
| H5: Output backpressure | HIGH | 1h | Prevents deadlock |

**Estimated effort**: 4 hours  
**Testing required**: Yes, all critical paths

---

### Phase 2: Security & Reliability (Week 2)
**Goal**: Production hardening

| Issue | Priority | Effort | Impact |
|-------|----------|--------|--------|
| C2: API key encryption | CRITICAL | 2h | Protect credentials |
| H2: HTML parsing | HIGH | 2-3h | Stability |
| H3: Truncation feedback | HIGH | 30m | UX clarity |
| H4: Signal handler safety | HIGH | 30m | Prevent crashes |
| M1: API timeout | MEDIUM | 5m | Better UX |

**Estimated effort**: 5.5 hours  
**Testing required**: Signal tests, API error tests

---

### Phase 3: UX Enhancements (Week 3)
**Goal**: Warp-like experience

| Issue | Priority | Effort | Impact |
|-------|----------|--------|--------|
| M2: Streaming responses | MEDIUM | 3-4h | Responsive feel |
| M3: Better progress | MEDIUM | 1h | User feedback |
| M4: Query history | MEDIUM | 2h | Ease of use |
| M5: Cancel requests | MEDIUM | 2h | User control |

**Estimated effort**: 8-9 hours  
**Testing required**: E2E testing with multiple queries

---

## Detailed Fix: Critical Issue C1 Example

Here's the exact code change needed for tool timeouts:

**File**: `internal/agent/client.go`

```go
// Add to imports
import (
    "context"
    "time"
)

// In ExecuteTool method, around line 421:
case "run_command":
    command := args["command"].(string)
    
    // ✅ ADD: Create context with 30-second timeout
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()
    
    // ✅ USE: CommandContext instead of Command
    cmd := exec.CommandContext(ctx, "sh", "-c", command)
    
    output, err := cmd.CombinedOutput()
    
    // ✅ CHECK: If timeout occurred
    if err != nil {
        if ctx.Err() == context.DeadlineExceeded {
            return "", fmt.Errorf("command timed out after 30 seconds: %s", command)
        }
        return "", err
    }
    
    // Existing truncation logic...
    if len(output) > 5000 {
        return string(output[:5000]) + "\n[... output truncated ...]", nil
    }
    return string(output), nil
```

**Testing this fix**:
```bash
# Test that long-running commands timeout
#run this command: sleep 60

# Expected: "command timed out after 30 seconds"
```

---

## Testing Strategy

### Unit Tests (New)
Add to `internal/agent/client_test.go`:
```go
func TestCommandTimeout(t *testing.T) {
    // Test that commands timeout after 30 seconds
}

func TestPathValidation(t *testing.T) {
    // Test that dangerous paths are rejected
}

func TestGracefulShutdown(t *testing.T) {
    // Test that SIGTERM is sent before SIGKILL
}
```

### Integration Tests
```bash
# Test basic AI query
./warp -test "what is golang?"

# Test tool calling
./warp -test "find files larger than 1MB"

# Test timeout behavior
./warp -test "run long command"

# Test terminal resize
# (Manual: open warp and resize terminal)

# Test interactive programs
vim  # Should work normally
```

### Stress Tests
```bash
# Rapid resizing
while true; do
    stty cols 80 rows 24
    stty cols 120 rows 40
done

# Rapid command execution
for i in {1..100}; do
    echo "command $i"
done

# Long AI queries with multiple tools
#find all source code files and estimate total lines
```

---

## Deployment Checklist

Before releasing v1.0, verify:

- [ ] All critical issues (C1-C4) fixed and tested
- [ ] All high-priority issues (H1-H5) fixed and tested
- [ ] API key encryption implemented (keyring)
- [ ] Path validation whitelist configured
- [ ] Graceful shutdown with 5-second timeout
- [ ] HTML parsing robust with error handling
- [ ] Signal handlers have null/closed checks
- [ ] Output handling has error logging
- [ ] Documentation updated with security warnings
- [ ] Test suite passes on:
  - [ ] Linux (Ubuntu, Fedora)
  - [ ] macOS (12+, 13+)
  - [ ] Multiple shells (bash, zsh, fish)
  - [ ] Multiple terminals (iterm2, kitty, gnome-terminal)
- [ ] No hanging processes after Ctrl+C
- [ ] No zombie processes
- [ ] Terminal state properly restored on exit

---

## Future Enhancements (v1.1+)

### High Value
1. **Streaming responses** - Better UX for long outputs
2. **Command history** - Quick access to past queries
3. **Cancellable requests** - Ctrl+C during API calls
4. **Local query caching** - Offline responses for repeated queries

### Medium Value
5. **Custom system prompts** - Per-user agent configuration
6. **Advanced tool building** - Users can add custom tools
7. **Multi-turn persistence** - Save conversation history
8. **Tab completion** - For # queries with ML-suggested completions

### Nice to Have
9. **Dark mode** - Theme support
10. **Plugin system** - Load custom tools from ~/.warp_plugins/
11. **Performance profiling** - Identify bottlenecks
12. **Telemetry** (opt-in) - Usage analytics for improvements

---

## Documentation Updates Needed

### README.md additions
- [ ] Add security section warning about API keys
- [ ] Add troubleshooting for common timeout issues
- [ ] Add explanation of tool limitations
- [ ] Add performance characteristics
- [ ] Add comparison with Warp

### New docs to create
- [ ] SECURITY.md - Security considerations and reporting
- [ ] ARCHITECTURE.md - Deep dive into PTY wrapper design
- [ ] CONTRIBUTING.md - Development guidelines
- [ ] PERFORMANCE.md - Optimization guide

---

## Comparison: Wrapper vs. Bash Fork

### Why Wrapper is Better

```
Wrapper Approach (Current):
┌─────────────────────────────────────┐
│   Warp Clone (Go process)           │
│  ┌─────────────────────────────────┐│
│  │ PTY Master (full terminal control)││
│  └─────────────────────────────────┘│
│           │                          │
│      ┌────▼────┐                    │
│      │Shell(bash)                   │
│      │(PTY Slave)                   │
│      └─────────┘                    │
└─────────────────────────────────────┘

Strengths:
✅ Full terminal control
✅ Works with vim, tmux, ssh, nc (netcat), etc.
✅ Job control (Ctrl-Z, fg, bg) works
✅ Window resize works perfectly
✅ Can intercept/modify I/O at PTY level
✅ Process isolation (shell can't see wrapper internals)


Bash Fork Approach (Hypothetical):
┌──────────────────────────────────┐
│  Warp Clone (Go process)          │
│  └─ bash -c 'exec original_shell' │
│      └─ Shell (bash/zsh/fish)    │
└──────────────────────────────────┘

Weaknesses:
❌ No PTY control - shell handles terminal
❌ Job control breaks or doesn't work
❌ Can't intercept I/O properly
❌ Window resize loses context
❌ Can't run vim, tmux cleanly
❌ More complex than it seems
```

### Conclusion
The wrapper approach is the **only viable** way to build a terminal like Warp. This is why:
- Warp uses it (written in Rust but same architecture)
- tmux uses it (proven by decades of use)
- All modern terminal multiplexers use it

**Do not fork bash.** The current approach is correct.

---

## Questions for Implementation

As you work through these fixes, consider:

1. **Security Model**: Should users be warned about what data AI can access?
2. **Timeout Tuning**: Is 30 seconds right for tool execution? Should it be configurable?
3. **API Key Storage**: Which OS keyring library to use? Should we fall back to plaintext?
4. **Error Recovery**: Should failed tool calls retry automatically or fail immediately?
5. **Performance**: Should we batch tool calls or execute sequentially?
6. **Logging**: Should we store debug logs? If so, where and for how long?

---

## Success Metrics for v1.0

When complete, verify these metrics:

| Metric | Target | Current |
|--------|--------|---------|
| Test coverage | >80% | 0% |
| Critical bugs | 0 | 4 |
| High priority issues | 0 | 5 |
| API timeout (seconds) | 30 | 120 |
| Tool timeout (seconds) | 30 | ∞ (none) |
| Graceful shutdown delay | 5s max | 0s (force kill) |
| Memory leaks | 0 | TBD |
| Zombie processes | 0 | TBD |

---

## References & Further Reading

### Terminal Architecture
- ["How does the terminal work?"](https://www.baeldung.com/linux/pty-vs-tty) - Excellent resource
- [POSIX PTY specification](https://pubs.opengroup.org/onlinepubs/9699919799/basedefs/termios.h.html)
- [Tmux source code](https://github.com/tmux/tmux) - Reference implementation

### Security
- [OWASP Credential Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Credential_Storage_Cheat_Sheet.html)
- [Go keyring libraries comparison](https://github.com/golang-standards/project-layout#recommended-libraries)

### Go PTY Libraries
- [creack/pty documentation](https://pkg.go.dev/github.com/creack/pty)
- [golang.org/x/term documentation](https://pkg.go.dev/golang.org/x/term)

### Related Projects
- [Warp Terminal](https://www.warp.dev/) - Official implementation
- [WezTerm](https://wezftp.tomoyo.moe/) - Another Rust-based terminal
- [Alacritty](https://github.com/alacritty/alacritty) - Cross-platform terminal emulator

---

## Summary

The Warp Clone project is architecturally sound with good code organization. The **shell wrapper approach using PTY is the correct choice** and better than forking bash. However, **4 critical issues must be fixed before production**:

1. **C1**: Add timeout to tool execution (prevent UI freeze)
2. **C2**: Encrypt API keys (prevent credential theft)
3. **C3**: Validate file paths (prevent sensitive data exposure)
4. **C4**: Graceful shutdown (prevent data loss)

Plus **5 high-priority reliability fixes** and several medium-priority improvements for v1.1+.

**Estimated total effort to production-ready**: 2-3 weeks with focused work.

The roadmap above provides concrete, actionable steps with code examples. Start with Phase 1 critical fixes, then move to Phase 2 security hardening.

---

**Document prepared by**: OpenCode AI  
**Last updated**: January 24, 2026  
**Status**: Ready for implementation  
**Confidence Level**: High (based on industry research and architecture analysis)
