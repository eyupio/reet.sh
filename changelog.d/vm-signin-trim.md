- **Fenced VMs take more sign-in formats**: a token with a character such as `#` in it now gets a stand-in, where a
  fenced start refused it before. `reet agent vm signin set` also drops spaces and line breaks pasted around a value,
  and a refusal says when a value holds a space or line break and how to set it again.
