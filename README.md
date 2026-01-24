# Warpussy - AI-Enhanced Terminal

**⚠️ Disclaimer: This is just a toy project I am building to learn about Go development.**

A Go-based terminal emulator inspired by [Warp](https://www.warp.dev/), featuring integrated AI capabilities powered by [firmware.ai](https://app.firmware.ai).

## Overview

Unlike a traditional TUI that takes over the screen, Warpussy is a **shell wrapper** that passes through all input/output to your real shell, enabling:

- Full terminal functionality (nano, vim, ssh, htop, tmux, etc.)
- Copy/paste using your terminal's standard shortcuts
- Native scrolling and history
- **Inline AI responses** that appear as regular shell output
- **Tool calling** - AI can search the web, run commands, read files, and more

## Features

### AI Agent

- **Inline AI queries**: Type `#<question>` and press Enter to ask the AI
- **Tool calling**: The AI can automatically use tools when needed:
  - `web_search`: Search the web for current information
  - `run_command`: Execute shell commands and return output
  - `read_file`: Read file contents
  - `list_directory`: List directory contents
  - `find_files`: Find files matching a pattern
- **Context awareness**: AI receives your current directory, shell type, and OS info
- **Command suggestions**: AI extracts runnable commands from responses

### Shell Wrapper Architecture

- Works with ALL interactive terminal programs (vim, nano, ssh, htop, tmux, etc.)
- Real shell features work (job control, signals, aliases)
- Your existing shell customizations apply
- True terminal emulator experience

## Installation

### Prerequisites

- Go 1.21 or later
- A firmware.ai API key (get one at https://app.firmware.ai)

### Build from Source

```bash
# Clone the repository
git clone https://github.com/mojomast/warpussy.git
cd warpussy

# Download dependencies
go mod tidy

# Build the application
go build -o warpussy ./cmd/warpussy

# Run it
./warpussy
```

### Install Globally

```bash
go install ./cmd/warpussy
```

## Usage

### Starting Warpussy

```bash
./warpussy
```

### AI Queries

Type `#` followed by your question and press Enter:

```bash
# Ask AI a question
#how do I find files larger than 100MB?

# Search the web for current information
#what's the latest version of kubernetes?

# Get help with errors
#what's causing my docker container to crash?

# Explain files
#explain the go.mod file

# Find files in your project
#find all test files in this project
```

#### Enhanced Features

- **Streaming Responses**: AI responses appear character-by-character as they're generated
- **Query History**: All AI queries are automatically saved and searchable
- **Request Cancellation**: Press `Ctrl+C` during a query to cancel it
- **Progress Feedback**: See real-time status of tool execution with emoji indicators
- **Enhanced Error Handling**: Better error messages with helpful tips

### Configuration

Type `:settings` or `:config` to open the settings menu, where you can:

- Add/update your firmware.ai API key
- Select AI model (Claude, GPT-4o, Gemini, DeepSeek, etc.)

You can also press `Ctrl+O` to open settings.

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `#<query>` + Enter | Ask AI question |
| `:settings` / `:config` | Open settings |
| `:history` / `:h` | Show query history |
| `:search <pattern>` | Search query history |
| `:clear` | Clear query history |
| `Ctrl+O` | Open settings |
| `Ctrl+C` | Cancel AI query / interrupt shell |
| All other keys | Passed through to shell |

## Configuration File

Settings are stored in `~/.warpussy_config.json`:

```json
{
  "firmware_api_key": "your-api-key",
  "firmware_model": "claude-sonnet-4-5",
  "agent_enabled": true,
  "agent_system_prompt": "...",
  "agent_max_tokens": 4096,
  "agent_temperature": 0.7
}
```

## Available AI Models

| Model | Description |
|-------|-------------|
| Claude Sonnet 4.5 | Anthropic's balanced model (default) |
| Claude Haiku 4.5 | Anthropic's fast model |
| Claude Opus 4.5 | Anthropic's most capable model |
| GPT-4o | OpenAI's multimodal model |
| GPT-5 Mini | OpenAI's efficient model |
| GPT-5 | OpenAI's advanced model |
| Gemini 2.5 Flash | Google's fast model |
| Gemini 2.5 Pro | Google's capable model |
| DeepSeek Chat | DeepSeek's chat model |
| DeepSeek Reasoner | DeepSeek's reasoning model |

## Project Structure

```
warpussy/
├── cmd/
│   └── warpussy/
│       └── main.go           # Shell wrapper entry point
├── internal/
│   ├── agent/
│   │   └── client.go         # firmware.ai API client with tool support
│   ├── config/
│   │   └── config.go         # Configuration management
│   ├── terminal/
│   │   └── pty.go            # PTY (pseudo-terminal) handling
│   └── ui/
│       └── styles.go         # Terminal styling (legacy)
├── go.mod
├── go.sum
└── README.md
```

## Dependencies

- [creack/pty](https://github.com/creack/pty) - PTY library for Go
- [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) - Terminal state management

## API Integration

### firmware.ai API

- **Endpoint**: `https://app.firmware.ai/api/v1/chat/completions`
- **Authentication**: Bearer token (API key)
- **Documentation**: https://docs.firmware.ai

### Web Search

- Uses DuckDuckGo HTML API (no API key required)
- Automatically triggered by AI when searching for current information

## Troubleshooting

### API Key Issues

If you see "API key not configured", use `:settings` to add your firmware.ai API key.

### Terminal Display Issues

If output appears with weird spacing:
- Ensure your terminal supports `xterm-256color`
- Try resizing your terminal window
- Check that `TERM` environment variable is set correctly

### Network Errors

If AI queries fail:
- Check your internet connection
- Verify your API key is correct
- The API might be temporarily unavailable; try again

## Future Improvements

- [ ] Streaming AI responses for better responsiveness
- [ ] Multi-turn conversations with context
- [ ] Shell completions for `#` commands
- [ ] Command history for AI queries
- [ ] Syntax highlighting for code in responses

## License

MIT License - see LICENSE file for details.

## Acknowledgments

- Inspired by [Warp Terminal](https://www.warp.dev/)
- Powered by [firmware.ai](https://app.firmware.ai)
