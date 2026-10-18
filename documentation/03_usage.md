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
      "args": ["serve"],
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
      "args": ["serve"],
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

Claude will automatically use the `search_knowledge_base` tool provided by the server to find the relevant information and answer your question.
