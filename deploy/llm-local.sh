#!/bin/sh
set -eu

model="${LLM_LOCAL_MODEL:-qwen3:1.7b}"

ollama serve &
server=$!

until ollama list >/dev/null 2>&1; do
	sleep 1
done

if ! ollama show "$model" >/dev/null 2>&1; then
	echo "llm-local: pulling $model"
	ollama pull "$model"
fi
echo "llm-local: loading $model into memory"
ollama run --think=false --keepalive "${OLLAMA_KEEP_ALIVE:-24h}" "$model" "ok" >/dev/null 2>&1 || true
echo "llm-local: $model is ready"

wait "$server"
