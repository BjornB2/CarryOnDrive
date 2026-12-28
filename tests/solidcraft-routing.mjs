// Exercise the real planner through the official MCP SDK loopback fixtures.
import { execFileSync } from "node:child_process";
execFileSync(
  "go",
  ["test", "./internal/library", "-run", "TestMCP", "-count=1"],
  { stdio: "inherit" },
);
