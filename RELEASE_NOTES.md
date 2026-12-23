## What's Changed

### Changes

- Accept Gemini-format requests (`/v1beta/models/<model>:generateContent` and `:streamGenerateContent`) for every model. They are forwarded unchanged to OpenCode Go's Gemini endpoint, so fields such as `thoughtSignature` survive. Set `gemini-base-url` if `base-url` is custom.
- Recover from starting without a network: an empty catalog is retried after 2 seconds, backing off to 1 minute, instead of after a full `refresh-interval`. CLIProxyAPI is now told when the catalog changes, so recovered and newly added models become routable without a restart.
- Restore namespaced tool identity on the native Responses passthrough path: flattened wire names such as `mcp__cua_repl__js` now come back as leaf name plus `namespace` on non-streaming outputs, `response.output_item.added`/`.done`, `response.function_call_arguments.done`, and the terminal `response.completed` output, so Codex can dispatch them instead of rejecting with `unsupported call`.

## Upgrade Notes

- Replace the old plugin binary with the new release binary.
- Restart CLIProxyAPI after replacing the plugin.

**Full Changelog**: https://github.com/massiveits/opencode-go-cliproxyapi/compare/v0.2.4...v0.2.5
