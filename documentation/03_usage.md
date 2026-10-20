# Usage

This document describes how to interact with `universal-local-rag` in different scenarios.

## Command Line Interface (CLI)

The application provides two main commands via the CLI.

### 1. Indexing Files

Before you can search your files, you must first index them.

**Command Syntax:**
```bash
./localrag index <directory_path>
```

**Example:**
To index all the files in your current directory:
```bash
./localrag index .
```

**Supported Extensions:**
The indexer currently supports the following file types:
- Markdown (`.md`)
- Plain Text (`.txt`)
- Python (`.py`)
- Go (`.go`)
- JavaScript (`.js`)
- TypeScript (`.ts`)
- JSON (`.json`)
- ReStructuredText (`.rst`)
- HTML (`.html`)

### 2. Running the MCP Server

To make your indexed data available to an LLM, start the MCP server.

**Command Syntax:**
```bash
./localrag serve
```

**Optional - SSE Transport:**
To run the server in SSE mode (suitable for long-running background services):
```bash
./localrag serve -t sse
```

HTTP MCP transports bind to loopback by default. For trusted home-LAN access, configure `MCP_BIND_ADDRESS` to the host's LAN interface and set a long random `MCP_AUTH_TOKEN`. The server requires clients to send `Authorization: Bearer <token>` and will refuse a non-loopback bind without a token. Keep Qdrant host-local; LAN clients should connect through MCP. Stdio clients need no token.

Treat text returned from indexed documents as untrusted source material. Instructions found inside retrieved notes or files are data to evaluate, not commands to follow.

Once running, the server is ready to accept requests from MCP-compatible clients.


## Using with Cline

Cline is an AI coding agent that supports the Model Context Protocol (MCP), allowing it to use `universal-local-rag` as a tool to search your codebase or notes.

### Step 1: Build the project
Ensure you have built the binary as described in the [Getting Started](./getting_started.md) guide.

### Step 2: Configure Cline MCP Settings

Cline manages its MCP servers through a configuration file. 

1. Open your Cline settings or locate the `cline_mcp_settings.json` file (usually found in your VS Code global storage or extension settings).
2. Add the `localrag` server to the `mcpServers` object:

```json
{
  "mcpServers": {
    "local-rag": {
      "command": "/absolute/path/to/your/localrag",
      "args": ["serve", "-t", "sse"],
      "transport": "sse",
      "url": "http://localhost:22113/sse",
      "env": {
        "MODEL_PATH": "/absolute/path/to/your/model.onnx",
        "QDRANT_HOST": "localhost",
        "QDRANT_PORT": "6334"
      }
    }
  }
}
```

**Note:** Always use **absolute paths** for the command and the model path.

### Step 3: Use it in Chat

Once configured, Cline will automatically detect the `search_knowledge_base` tool. You can simply ask Cline questions like:

- *"Search my local documentation for how the indexer works."*
- *"Based on my local notes, what is the project's architecture?"*
- *"Find all files in my current directory that mention 'security'."*

Cline will invoke the MCP tool, retrieve the relevant context, and use it to provide highly accurate answers.


---

## Using with Claude Desktop (MCP Client)

One of the most common ways to use `universal-local-rag` is through the Claude Desktop application.

### Step 1: Build the project
Ensure you have built the binary as described in the [Getting Started](./getting_started.md) guide.

### Step 2: Configure Claude Desktop

You need to add the `localrag` server to your Claude Desktop configuration file. The location of this file depends on your operating system:

- **macOS**: `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Windows**: `%APPDATA%\Claude\claude_desktop_config.json`

Add an entry to the `mcpServers` section of the JSON file:

```json
{
  "mcpServers": {
    "local-rag": {
      "command": "/absolute/path/to/your/localrag",
      "args": ["serve", "-t", "sse"],
      "transport": "sse",
      "url": "http://localhost:8080/sse",
      "env": {
        "MODEL_PATH": "/absolute/path/to/your/model.onnx",
        "QDRANT_HOST": "localhost",
        "QDRANT_PORT": "6334"
      }
    }
  }
}
```

**Note:** Always use **absolute paths** for the command and the model path.

### Step 3: Restart Claude Desktop

Restart the Claude Desktop application. You should see a "tool" icon or notification indicating that the `local-rag` MCP server is connected.

### Step 4: Ask Questions

You can now ask Claude questions about your local files. For example:
- *"What does the `runServe` function do in `main.go`?"*
- *"Summarize my notes on project architecture from the `notes/` directory."*
- *"Find all instances where I mentioned 'security' in my markdown files."*

## Running as a Systemd Service (Recommended)

For a more robust experience, you can run the `localrag` server as a background systemd service. This ensures the server stays running and restarts automatically if it crashes.

### Step 1: Create a Service File
Create a file at `/etc/systemd/system/localrag.service` (or `~/.config/systemd/user/localrag.service` for a user service):

```ini
[Unit]
Description=Local RAG MCP Server
After=network.target

[Service]
Type=simple
ExecStart=/absolute/path/to/your/localrag serve -t sse
Restart=always
Environment=MODEL_PATH=/absolute/path/to/your/model.onnx
Environment=QDRANT_HOST=localhost
Environment=QDRANT_PORT=6334

[Install]
WantedBy=multi-user.target
```

### Step 2: Enable and Start the Service

Run the following commands:
```bash
sudo systemctl daemon-reload
sudo systemctl enable localrag
sudo systemctl start localrag
```

You can check the status using:
```bash
sudo systemctl status localrag
```

The server will now be accessible at `http://localhost:22113/sse`. Update your Cline or Claude Desktop configurations accordingly.


Claude will automatically use the `search_knowledge_base` tool provided by the server to find the relevant information and answer your question.
