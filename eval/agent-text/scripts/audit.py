"""audit.py RUN_DIR: what a run actually opened, from its transcript.

Lists the files the agent read (Read, Grep/Glob paths, and file names in
Bash commands), flags every Markdown file opened, and any path outside the
run's own repo (a leak). Prints JSON.
"""
import json, os, re, sys

run = sys.argv[1]
repo = os.path.realpath(os.path.join(run, "repo"))
opened, md, outside, bash = set(), set(), set(), []
init = {}
result = {}
for line in open(os.path.join(run, "transcript.jsonl")):
    try:
        ev = json.loads(line)
    except ValueError:
        continue
    if ev.get("type") == "system" and ev.get("subtype") == "init":
        init = {k: ev.get(k) for k in ("model", "memory_paths", "skills", "plugins", "mcp_servers", "cwd")}
    if ev.get("type") == "result":
        result = {k: ev.get(k) for k in ("total_cost_usd", "num_turns", "duration_ms", "is_error", "subtype")}
    if ev.get("type") != "assistant":
        continue
    for c in ev.get("message", {}).get("content", []):
        if c.get("type") != "tool_use":
            continue
        inp = c.get("input", {})
        paths = []
        if c["name"] in ("Read", "Edit", "Write"):
            paths.append(inp.get("file_path", ""))
        elif c["name"] in ("Grep", "Glob"):
            paths.append(inp.get("path") or repo)
        elif c["name"] == "Bash":
            cmd = inp.get("command", "")
            bash.append(cmd)
            # Absolute paths start a word; relative ones are kept for .md files.
            paths += re.findall(r"(?:(?<=[\s'\"=])|^)(/[\w.@+-]+(?:/[\w.@+-]+)*)", cmd)
            paths += re.findall(r"(?:(?<=[\s'\"=])|^)([\w.-][\w./-]*\.md)\b", cmd)
            paths += re.findall(r"(?:(?<=[\s'\"=])|^)([\w.-][\w./-]*/README)\b", cmd)
        for p in paths:
            if not p:
                continue
            full = os.path.realpath(p if os.path.isabs(p) else os.path.join(repo, p))
            rel = os.path.relpath(full, repo)
            if rel.startswith(".."):
                # Tool paths like /usr/bin or Go's caches aren't leaks; other
                # eval runs and the eval folder are.
                if re.search(r"evalruns|eval-private|/eval/agent-text|/flamconf\b", full) and not full.startswith(repo):
                    outside.add(full)
                continue
            if c["name"] == "Read" or c["name"] == "Bash":
                opened.add(rel)
            if rel.endswith(".md"):
                md.add(rel)
print(json.dumps({"init": init, "result": result, "markdown_opened": sorted(md),
                  "leaks": sorted(outside), "files_opened": len(opened),
                  "claude_md_opened_with_a_tool": "CLAUDE.md" in md}, indent=1))
