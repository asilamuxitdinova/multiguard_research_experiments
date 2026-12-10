# multiguard-backend conventions

Rules for changes to the Go backend. Each rule has an ID, a severity and a mode. Use the rule ID in findings. Report a rule only when the changed lines break it. Test files (`_test.go`) are out of scope for every rule.

## MG-01 HTTP errors go through writeError
Severity: low. Mode: advisory.
HTTP handlers in `internal/httpapi` return errors with `writeError(w, status, code, message)`, which produces `{"error": {"code": ..., "message": ...}}`. Do not call `http.Error`, and do not write error bodies by hand.

## MG-02 JSON responses go through writeJSON
Severity: low. Mode: advisory.
Handlers write JSON with `writeJSON(w, status, value)`. Do not use `json.NewEncoder(w)` or `w.Write` with marshaled JSON in handlers.

## MG-03 Wrap errors with context and %w
Severity: medium. Mode: advisory.
When a function returns an error it received, wrap it with `fmt.Errorf("what failed: %w", err)`. Do not format errors with `%v` or `%s`, and do not drop the original error, because callers use `errors.Is` and `errors.As`.

## MG-04 SQL uses placeholders
Severity: critical. Mode: strict.
SQL statements pass values as `$1`, `$2`, ... arguments to pgx. Never build SQL with `fmt.Sprintf`, `+` or `strings.Join` from values that come from requests, repositories or models.

## MG-05 Fail closed
Severity: high. Mode: strict.
In the check pipeline (`internal/worker`, `internal/source`, `internal/vcs`, `internal/scanners`, `internal/policyruntime`, `internal/osv`), an error must mark the check as errored or blocked. Never log an error and continue as if the step passed, never return `nil` or an empty result in place of an error, and never treat a timeout as success.

## MG-06 External commands use exec.CommandContext
Severity: high. Mode: strict.
Run external programs with `exec.CommandContext(ctx, ...)` so they stop when the context ends. Never use `exec.Command`, and never run commands through a shell (`sh -c`, `bash -c`). Git runs only through `internal/gitexec`.

## MG-07 Read checkout files through checkoutfs
Severity: high. Mode: strict.
Files inside a checked-out repository are untrusted. Read them with `checkoutfs.ReadRegularFile` (an `os.Root` and a size limit). Never use `os.ReadFile`, `os.Open` or `filepath.Join` with a path inside the checkout.

## MG-08 Log through the injected logger
Severity: low. Mode: advisory.
Log with the injected `*slog.Logger` and key-value pairs, for example `logger.Error("create check", "error", err)`. Do not use `fmt.Print*`, `log.Print*` or `println` outside `cmd/` setup code.

## MG-09 Project endpoints authorize first
Severity: high. Mode: strict.
A handler that reads or changes data of a project must call the authorization check (`authorizeProject` or `authz.Check`) before loading or changing that data.

## MG-10 Pass the request context
Severity: medium. Mode: advisory.
Code that runs for a request or a job uses the context it was given (`r.Context()` or the job's `ctx`). Do not create `context.Background()` or `context.TODO()` inside handlers, workers or repository methods.

## MG-11 No panic in request or job code
Severity: medium. Mode: advisory.
Return errors instead of calling `panic` in handlers, workers and repositories. `panic` is allowed only for programming errors during startup in `cmd/`.
