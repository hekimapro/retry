// Package retry provides configurable retry mechanisms with multiple backoff strategies.
// This package is essential for handling transient failures in distributed systems
// such as network timeouts, database connection drops, or rate limit exceeded errors.
//
// The package supports fixed delays (good for rate-limited APIs) and exponential
// backoff (good for resolving temporary congestion or service restarts).
package retry

import (
    "context"
    "errors"
    "time"
)

// Configuration holds all parameters for retry behavior.
// Tune these values based on your specific use case and expected failure patterns.
type Configuration struct {
    // MaximumAttempts is the total number of execution attempts including the first.
    // For example, if you want to retry up to 3 times, set this to 4.
    // Must be at least 1.
    MaximumAttempts int

    // InitialDelay is the duration to wait before the first retry.
    // For fixed backoff, this delay is used for every retry.
    // For exponential backoff, this is the starting delay.
    InitialDelay time.Duration

    // MaximumDelay is the upper bound for delay duration when using exponential backoff.
    // Prevents delays from growing indefinitely (e.g., max 30 seconds).
    // Ignored when using fixed backoff strategy.
    MaximumDelay time.Duration

    // BackoffMultiplier is the factor by which delay increases each retry.
    // Only used with exponential backoff. Common values are 1.5, 2.0, or 3.0.
    // A multiplier of 2.0 doubles the delay each retry.
    BackoffMultiplier float64

    // JitterEnabled adds random variation to delay to prevent thundering herd problems.
    // When enabled, actual delay = calculated delay ± random(0, jitterPercentage * delay).
    // Helps distribute retry requests across time when many clients fail simultaneously.
    JitterEnabled bool

    // JitterPercentage is the maximum random variation as a fraction of delay (0.0 to 1.0).
    // For example, 0.2 adds or subtracts up to 20% of the delay.
    JitterPercentage float64

    // RetryableErrors is a list of error types that should trigger a retry.
    // If empty, all errors trigger retries.
    // Use this to avoid retrying on permanent failures like validation errors.
    RetryableErrors []error

    // OnRetry is an optional callback invoked before each retry attempt.
    // Useful for logging, metrics, or updating status.
    OnRetry func(attempt int, delay time.Duration, err error)
}

// BackoffStrategy defines how delays increase between retry attempts.
type BackoffStrategy int

const (
    // Fixed strategy uses the same delay between every retry.
    // Ideal for APIs with known rate limits or predictable recovery times.
    Fixed BackoffStrategy = iota

    // Exponential strategy multiplies delay by the backoff multiplier each retry.
    // Ideal for resolving transient congestion where wait time should increase.
    Exponential
)

// Default configuration values suitable for most use cases.
const (
    DefaultMaximumAttempts   = 3
    DefaultInitialDelay      = 100 * time.Millisecond
    DefaultMaximumDelay      = 30 * time.Second
    DefaultBackoffMultiplier = 2.0
    DefaultJitterPercentage  = 0.1 // 10% jitter
)

// DefaultConfiguration returns a sensible configuration for general use.
// This is safe for most network operations and external API calls.
func DefaultConfiguration() Configuration {
    return Configuration{
        MaximumAttempts:   DefaultMaximumAttempts,
        InitialDelay:      DefaultInitialDelay,
        MaximumDelay:      DefaultMaximumDelay,
        BackoffMultiplier: DefaultBackoffMultiplier,
        JitterEnabled:     true,
        JitterPercentage:  DefaultJitterPercentage,
        RetryableErrors:   nil,
        OnRetry:           nil,
    }
}

// NoJitterConfiguration returns a configuration without random delay variation.
// Use this when you need predictable, deterministic retry timing for testing.
func NoJitterConfiguration() Configuration {
    config := DefaultConfiguration()
    config.JitterEnabled = false
    return config
}

// PermanentError wraps an error that should never be retried.
// Use this to signal that retrying would be pointless (e.g., validation failure).
type PermanentError struct {
    Underlying error
}

func (permanentError PermanentError) Error() string {
    return "permanent error: " + permanentError.Underlying.Error()
}

func (permanentError PermanentError) Unwrap() error {
    return permanentError.Underlying
}

// IsPermanentError checks if an error is permanent and should not be retried.
func IsPermanentError(err error) bool {
    var permanentErr PermanentError
    return errors.As(err, &permanentErr)
}

// Do executes the provided function with retries according to the configuration.
// It returns nil if the function succeeds within the allowed attempts.
// It returns the last error if all attempts fail.
//
// The context can be used to cancel retries early. If the context is cancelled,
// Do returns the context error immediately without further retries.
//
// Example:
//   err := retry.Do(ctx, retry.DefaultConfiguration(), retry.Exponential, func() error {
//       return callExternalAPI()
//   })
func Do(operationContext context.Context, retryConfig Configuration, strategy BackoffStrategy, operation func() error) error {
    var lastError error
    currentDelay := retryConfig.InitialDelay

    for attemptNumber := 1; attemptNumber <= retryConfig.MaximumAttempts; attemptNumber++ {
        // Execute the operation
        lastError = operation()

        // Success - return immediately
        if lastError == nil {
            return nil
        }

        // Check if this is the last attempt
        if attemptNumber == retryConfig.MaximumAttempts {
            break
        }

        // Check if error is permanent and should not be retried
        if IsPermanentError(lastError) {
            return lastError
        }

        // Check if error is in the whitelist of retryable errors
        if len(retryConfig.RetryableErrors) > 0 {
            shouldRetry := false
            for _, retryableErr := range retryConfig.RetryableErrors {
                if errors.Is(lastError, retryableErr) {
                    shouldRetry = true
                    break
                }
            }
            if !shouldRetry {
                return lastError
            }
        }

        // Calculate delay for this retry
        var delay time.Duration
        if strategy == Exponential {
            delay = calculateExponentialDelay(currentDelay, retryConfig.MaximumDelay, retryConfig.BackoffMultiplier)
            currentDelay = delay // Store for next iteration
        } else {
            delay = retryConfig.InitialDelay
        }

        // Apply jitter if enabled
        if retryConfig.JitterEnabled {
            delay = applyJitter(delay, retryConfig.JitterPercentage)
        }

        // Call the on-retry callback if provided
        if retryConfig.OnRetry != nil {
            retryConfig.OnRetry(attemptNumber, delay, lastError)
        }

        // Wait before retrying, respecting context cancellation
        select {
        case <-operationContext.Done():
            return operationContext.Err()
        case <-time.After(delay):
        }
    }

    return lastError
}

// DoWithBackoff is a convenience function that uses exponential backoff with defaults.
// This is the recommended entry point for most use cases.
func DoWithBackoff(operationContext context.Context, operation func() error) error {
    return Do(operationContext, DefaultConfiguration(), Exponential, operation)
}

// DoWithFixedDelay is a convenience function that uses fixed delay with defaults.
// Use this for rate-limited APIs where delay should remain constant.
func DoWithFixedDelay(operationContext context.Context, operation func() error) error {
    config := DefaultConfiguration()
    config.JitterEnabled = false // Fixed delay should be predictable
    return Do(operationContext, config, Fixed, operation)
}

// calculateExponentialDelay computes the next delay using exponential backoff.
// It caps the delay at the configured maximum.
func calculateExponentialDelay(currentDelay, maxDelay time.Duration, multiplier float64) time.Duration {
    nextDelay := time.Duration(float64(currentDelay) * multiplier)
    if nextDelay > maxDelay {
        return maxDelay
    }
    return nextDelay
}

// applyJitter adds random variation to the delay to prevent thundering herd.
// The actual delay will be between delay * (1 - jitterPercentage) and delay * (1 + jitterPercentage).
func applyJitter(delay time.Duration, jitterPercentage float64) time.Duration {
    if jitterPercentage <= 0 {
        return delay
    }

    // Simple pseudo-random jitter using nanosecond timestamp
    // This avoids importing crypto/rand for performance
    jitterRange := float64(delay) * jitterPercentage
    jitterValue := time.Duration(randInt64(int64(jitterRange*2))) - time.Duration(jitterRange)

    result := delay + jitterValue
    if result < 0 {
        return 0
    }
    return result
}

// randInt64 generates a random integer between 0 and max-1.
// This is a simple linear congruential generator for jitter purposes.
func randInt64(max int64) int64 {
    // Using a simple deterministic PRNG based on nanosecond time
    // This is sufficient for jitter and avoids crypto overhead
    seed := time.Now().UnixNano()
    return (seed * 6364136223846793005) & (max - 1)
}