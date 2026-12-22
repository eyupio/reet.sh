- **OpenCode in a reet microVM can use this machine's providers and models**: `reet agent vm setup` and
  `reet agent vm signin set OLLAMA_API_KEY` offer the key this machine's OpenCode already uses (Ollama Cloud, OpenRouter,
  Google, Groq, DeepSeek, xAI, Mistral and OpenCode's own), and the VM gets that provider's newest models, where a chat
  on one was refused with "it started on opencode/big-pickle instead". A chat whose provider has no key in the VM now
  says which key to set. Run `reet agent vm prepare` on the machine after updating reet, as part of this is in the template.
