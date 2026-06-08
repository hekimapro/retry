# retry

A Go package for configurable retry logic with fixed and exponential backoff strategies. Essential for handling transient failures in distributed systems — network timeouts, database drops, rate limit errors, and temporary service unavailability.

## Installation

```bash
go get github.com/hekimapro/retry
```

## Quick Start

```go
import "github.com/hekimapro/retry"

// Exponential backoff with sensible defaults — recommended for most cases
err := retry.DoWithBackoff(ctx, func() error {
    return callExternalAPI()
})

// Fixed delay — for rate-limited APIs where the wait should be constant
err := retry.DoWithFixedDelay(ctx, func() error {
    return callRateLimitedAPI()
})
```

## Backoff Strategies

| Strategy | Behaviour | Best For |
|---|---|---|
| `Exponential` | Delay multiplies by `BackoffMultiplier` each attempt | Congestion, service restarts |
| `Fixed` | Same delay between every retry | APIs with a known rate limit |

With the default configuration and exponential backoff, delays look like:

```
Attempt 1 → fails → wait  100ms
Attempt 2 → fails → wait  200ms
Attempt 3 → fails → wait  400ms (capped at MaximumDelay if exceeded)
```

Jitter adds ±10% random variation to each delay by default, spreading retries across time and preventing thundering herd problems when many clients fail simultaneously.

## Configuration Presets

```go
// General-purpose: 3 attempts, 100ms initial delay, exponential ×2, 10% jitter
cfg := retry.DefaultConfiguration()

// Same as above but with no jitter — useful for deterministic tests
cfg := retry.NoJitterConfiguration()
```

Default values:

| Setting | Value |
|---|---|
| `MaximumAttempts` | `3` |
| `InitialDelay` | `100ms` |
| `MaximumDelay` | `30s` |
| `BackoffMultiplier` | `2.0` |
| `JitterEnabled` | `true` |
| `JitterPercentage` | `0.1` (±10%) |

## Custom Configuration

```go
cfg := retry.Configuration{
    MaximumAttempts:   5,
    InitialDelay:      500 * time.Millisecond,
    MaximumDelay:      10 * time.Second,
    BackoffMultiplier: 1.5,
    JitterEnabled:     true,
    JitterPercentage:  0.2, // ±20%
}

err := retry.Do(ctx, cfg, retry.Exponential, func() error {
    return connectToDatabase()
})
```

## Retrying Only Specific Errors

By default every error triggers a retry. Use `RetryableErrors` to whitelist only the errors worth retrying — permanent failures like validation errors will be returned immediately:

```go
var ErrTimeout   = errors.New("timeout")
var ErrConnReset = errors.New("connection reset")

cfg := retry.DefaultConfiguration()
cfg.RetryableErrors = []error{ErrTimeout, ErrConnReset}

err := retry.Do(ctx, cfg, retry.Exponential, func() error {
    return callService() // only retried on ErrTimeout or ErrConnReset
})
```

## Permanent Errors

Wrap an error in `PermanentError` to signal that retrying would be pointless. `Do` returns immediately without further attempts:

```go
func validateAndSave(input Input) error {
    if input.Email == "" {
        // No point retrying a validation failure
        return retry.PermanentError{Underlying: errors.New("email is required")}
    }
    return db.Save(input)
}

err := retry.DoWithBackoff(ctx, validateAndSave)
if retry.IsPermanentError(err) {
    // Handle validation failure — was never retried
}
```

## Logging and Metrics with `OnRetry`

Attach a callback to observe each retry attempt — useful for structured logging, metrics counters, or status updates:

```go
cfg := retry.DefaultConfiguration()
cfg.OnRetry = func(attempt int, delay time.Duration, err error) {
    log.Info(ctx, "Retrying operation",
        "attempt", attempt,
        "next_delay", delay,
        "error", err,
    )
}

err := retry.Do(ctx, cfg, retry.Exponential, func() error {
    return callExternalAPI()
})
```

## Context Cancellation

`Do` respects context cancellation between attempts. If the context is cancelled or deadline exceeded while waiting, the retry loop stops immediately and returns the context error:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

err := retry.DoWithBackoff(ctx, func() error {
    return slowOperation()
})

if errors.Is(err, context.DeadlineExceeded) {
    // All retries were exhausted within the 5-second window
}
```

## Common Patterns

### Database Reconnection

```go
cfg := retry.Configuration{
    MaximumAttempts:   5,
    InitialDelay:      200 * time.Millisecond,
    MaximumDelay:      5 * time.Second,
    BackoffMultiplier: 2.0,
    JitterEnabled:     true,
    JitterPercentage:  0.15,
    OnRetry: func(attempt int, delay time.Duration, err error) {
        log.Warn(ctx, "Database connection failed, retrying",
            "attempt", attempt, "delay", delay)
    },
}

err := retry.Do(ctx, cfg, retry.Exponential, func() error {
    return db.Ping()
})
```

### Rate-Limited Third-Party API

```go
cfg := retry.Configuration{
    MaximumAttempts: 4,
    InitialDelay:    1 * time.Second, // honour the rate limit window
    JitterEnabled:   false,           // fixed, predictable delay
}

err := retry.Do(ctx, cfg, retry.Fixed, func() error {
    return stripe.ChargeCard(paymentIntent)
})
```

### Testing Without Delays

```go
cfg := retry.NoJitterConfiguration()
cfg.InitialDelay = 0 // skip all waiting in unit tests

err := retry.Do(ctx, cfg, retry.Exponential, func() error {
    return serviceUnderTest.Call()
})
```

## API Reference

### Entry Points

| Function | Strategy | Description |
|---|---|---|
| `DoWithBackoff(ctx, fn)` | Exponential | Recommended default — backoff with jitter |
| `DoWithFixedDelay(ctx, fn)` | Fixed | Constant delay, no jitter |
| `Do(ctx, cfg, strategy, fn)` | Either | Full control |

### `Configuration` Fields

| Field | Type | Description |
|---|---|---|
| `MaximumAttempts` | `int` | Total attempts including the first (must be ≥ 1) |
| `InitialDelay` | `time.Duration` | Delay before first retry; base delay for exponential |
| `MaximumDelay` | `time.Duration` | Upper bound on delay for exponential backoff |
| `BackoffMultiplier` | `float64` | Multiplier applied each attempt (e.g. `2.0` doubles) |
| `JitterEnabled` | `bool` | Add random variation to delay |
| `JitterPercentage` | `float64` | Max jitter as a fraction of delay (`0.0`–`1.0`) |
| `RetryableErrors` | `[]error` | Errors that trigger a retry; `nil` retries all errors |
| `OnRetry` | `func(int, time.Duration, error)` | Callback before each retry |

### `PermanentError`

| Function | Description |
|---|---|
| `IsPermanentError(err)` | Returns `true` if `err` is a `PermanentError` |

Wrap any error: `retry.PermanentError{Underlying: err}` to skip all retries.

## License

See [LICENSE](LICENSE).
