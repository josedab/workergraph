"use client";

import { useCallback, useRef, useState, useEffect, type KeyboardEvent } from "react";

const API_BASE = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

interface TerminalLine {
  type: "input" | "output" | "error";
  content: string;
  timestamp: number;
}

interface EmbeddedTerminalProps {
  className?: string;
}

const COMMANDS: Record<string, string> = {
  help: "Available commands: queues, workers, incidents, health, adapters, clear",
  queues: "GET /v1/queues",
  workers: "GET /v1/workers",
  incidents: "GET /v1/incidents",
  health: "GET /health",
  adapters: "GET /v1/adapters/health",
};

export default function EmbeddedTerminal({ className = "" }: EmbeddedTerminalProps) {
  const [lines, setLines] = useState<TerminalLine[]>([
    { type: "output", content: "WorkerGraph CLI v1.0.0", timestamp: Date.now() },
    { type: "output", content: 'Type "help" for available commands.', timestamp: Date.now() },
  ]);
  const [input, setInput] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [historyIdx, setHistoryIdx] = useState(-1);
  const [loading, setLoading] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    scrollRef.current?.scrollTo(0, scrollRef.current.scrollHeight);
  }, [lines]);

  const addLine = useCallback((type: TerminalLine["type"], content: string) => {
    setLines((prev) => [...prev, { type, content, timestamp: Date.now() }]);
  }, []);

  const executeCommand = useCallback(
    async (cmd: string) => {
      const trimmed = cmd.trim().toLowerCase();
      addLine("input", `$ ${cmd}`);

      if (trimmed === "clear") {
        setLines([]);
        return;
      }

      if (trimmed === "help") {
        addLine("output", COMMANDS.help);
        return;
      }

      const endpoint = COMMANDS[trimmed];
      if (!endpoint) {
        addLine("error", `Unknown command: ${trimmed}. Type "help" for commands.`);
        return;
      }

      const url = `${API_BASE}${endpoint.replace("GET ", "")}`;
      setLoading(true);
      try {
        const res = await fetch(url);
        const data = await res.json();
        const formatted = JSON.stringify(data, null, 2);
        const outputLines = formatted.split("\n");
        for (const line of outputLines.slice(0, 50)) {
          addLine("output", line);
        }
        if (outputLines.length > 50) {
          addLine("output", `... (${outputLines.length - 50} more lines)`);
        }
      } catch (err) {
        addLine("error", `Error: ${err instanceof Error ? err.message : "request failed"}`);
      } finally {
        setLoading(false);
      }
    },
    [addLine]
  );

  const handleKeyDown = useCallback(
    (e: KeyboardEvent<HTMLInputElement>) => {
      if (e.key === "Enter" && input.trim()) {
        executeCommand(input);
        setHistory((prev) => [input, ...prev].slice(0, 50));
        setHistoryIdx(-1);
        setInput("");
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        if (historyIdx < history.length - 1) {
          const idx = historyIdx + 1;
          setHistoryIdx(idx);
          setInput(history[idx]);
        }
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        if (historyIdx > 0) {
          const idx = historyIdx - 1;
          setHistoryIdx(idx);
          setInput(history[idx]);
        } else {
          setHistoryIdx(-1);
          setInput("");
        }
      }
    },
    [input, history, historyIdx, executeCommand]
  );

  return (
    <div
      className={`flex flex-col bg-slate-950 rounded-lg border border-slate-700 font-mono text-sm ${className}`}
      onClick={() => inputRef.current?.focus()}
    >
      <div className="flex items-center gap-2 px-4 py-2 border-b border-slate-700 bg-slate-900/50">
        <span className="h-3 w-3 rounded-full bg-red-500" />
        <span className="h-3 w-3 rounded-full bg-amber-500" />
        <span className="h-3 w-3 rounded-full bg-emerald-500" />
        <span className="ml-2 text-xs text-slate-400">WorkerGraph Terminal</span>
      </div>

      <div ref={scrollRef} className="flex-1 overflow-y-auto p-3 space-y-0.5 max-h-96">
        {lines.map((line, i) => (
          <div
            key={`${line.timestamp}-${i}`}
            className={
              line.type === "input"
                ? "text-cyan-400"
                : line.type === "error"
                ? "text-red-400"
                : "text-slate-300"
            }
          >
            {line.content}
          </div>
        ))}
        {loading && (
          <div className="text-slate-500 animate-pulse">Loading...</div>
        )}
      </div>

      <div className="flex items-center border-t border-slate-700 px-3 py-2">
        <span className="text-cyan-400 mr-2">$</span>
        <input
          ref={inputRef}
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={handleKeyDown}
          className="flex-1 bg-transparent text-slate-200 outline-none placeholder-slate-600"
          placeholder="Type a command..."
          autoFocus
        />
      </div>
    </div>
  );
}
