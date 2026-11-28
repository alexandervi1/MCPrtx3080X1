import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StdioClientTransport } from "@modelcontextprotocol/sdk/client/stdio.js";
import { fileURLToPath } from "node:url";
import path from "node:path";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

const transport = new StdioClientTransport({
  command: process.execPath,
  args: [path.join(__dirname, "server.js")],
  cwd: __dirname,
  env: { ...process.env, PX1_MCP_CONFIG: path.join(__dirname, "px1-mcp.config.json") }
});

const client = new Client({ name: "px1-mcp-test", version: "0.1.0" });
await client.connect(transport);

const tools = await client.listTools();
console.log(
  JSON.stringify(
    tools.tools.map((tool) => ({ name: tool.name, description: tool.description })),
    null,
    2
  )
);

for (const [name, args] of [
  ["gpu_status", {}],
  ["gpu_throttle", {}],
  ["px1_status", {}],
  ["px1_profiles", {}],
  ["px1_hotkeys", {}],
  ["px1_apply_profile", { profile: 1, confirm: false }]
]) {
  const result = await client.callTool({ name, arguments: args });
  console.log(`\n=== ${name} ===`);
  console.log(result.content?.[0]?.text ?? JSON.stringify(result, null, 2));
}

await client.close();
