package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hekimapro/retry"
)

func main() {
	fmt.Println("=== Retry Package Examples ===")

	exampleBasicRetry()
	exampleExponentialBackoff()
	exampleFixedDelay()
	exampleContextCancellation()
	examplePermanentError()
	exampleRetryableErrors()
	exampleCustomConfiguration()
	exampleHTTPRequestWithRetry()
	exampleDatabaseOperationWithRetry()
}

func exampleBasicRetry() {
	fmt.Println("1. Basic Retry with Default Configuration")
	fmt.Println("   --------------------------------------")

	ctx := context.Background()

	// Simulate an operation that fails twice then succeeds
	attemptCounter := 0
	flakyOperation := func() error {
		attemptCounter++
		fmt.Printf("   Attempt %d: ", attemptCounter)

		if attemptCounter < 3 {
			fmt.Println("failed (simulated error)")
			return errors.New("temporary network error")
		}

		fmt.Println("succeeded!")
		return nil
	}

	err := retry.DoWithBackoff(ctx, flakyOperation)
	if err != nil {
		fmt.Printf("   Final error: %v\n", err)
	}

	fmt.Println()
}

func exampleExponentialBackoff() {
	fmt.Println("2. Exponential Backoff with Timing")
	fmt.Println("   -------------------------------")

	ctx := context.Background()

	config := retry.Configuration{
		MaximumAttempts:   4,
		InitialDelay:      50 * time.Millisecond,
		MaximumDelay:      1 * time.Second,
		BackoffMultiplier: 2.0,
		JitterEnabled:     false,
	}

	attemptCounter := 0
	operation := func() error {
		attemptCounter++
		fmt.Printf("   Attempt %d at %s\n", attemptCounter, time.Now().Format("15:04:05.000"))

		if attemptCounter < 4 {
			return errors.New("service temporarily unavailable")
		}
		return nil
	}

	start := time.Now()
	err := retry.Do(ctx, config, retry.Exponential, operation)
	duration := time.Since(start)

	if err != nil {
		fmt.Printf("   Failed after %v: %v\n", duration, err)
	} else {
		fmt.Printf("   Succeeded after %v\n", duration)
	}

	fmt.Println()
}

func exampleFixedDelay() {
	fmt.Println("3. Fixed Delay for Rate-Limited APIs")
	fmt.Println("   ---------------------------------")

	ctx := context.Background()

	config := retry.DefaultConfiguration()
	config.MaximumAttempts = 3
	config.InitialDelay = 200 * time.Millisecond
	config.JitterEnabled = false

	attemptCounter := 0
	operation := func() error {
		attemptCounter++
		fmt.Printf("   Attempt %d at %s\n", attemptCounter, time.Now().Format("15:04:05.000"))

		if attemptCounter < 3 {
			return errors.New("rate limit exceeded")
		}
		return nil
	}

	err := retry.Do(ctx, config, retry.Fixed, operation)
	if err != nil {
		fmt.Printf("   Failed: %v\n", err)
	} else {
		fmt.Printf("   Succeeded on attempt %d\n", attemptCounter)
	}

	fmt.Println()
}

func exampleContextCancellation() {
	fmt.Println("4. Context Cancellation")
	fmt.Println("   --------------------")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	operation := func() error {
		fmt.Printf("   Attempt at %s\n", time.Now().Format("15:04:05.000"))
		time.Sleep(100 * time.Millisecond) // Simulate work
		return errors.New("operation failed")
	}

	err := retry.DoWithBackoff(ctx, operation)
	if err == context.DeadlineExceeded {
		fmt.Println("   Context deadline exceeded - cancelled mid-retry")
	} else if err != nil {
		fmt.Printf("   Error: %v\n", err)
	}

	fmt.Println()
}

func examplePermanentError() {
	fmt.Println("5. Permanent Errors (No Retry)")
	fmt.Println("   ---------------------------")

	ctx := context.Background()

	attemptCounter := 0
	operation := func() error {
		attemptCounter++
		fmt.Printf("   Attempt %d: ", attemptCounter)

		if attemptCounter == 1 {
			fmt.Println("validation failed (permanent error)")
			return retry.PermanentError{Underlying: errors.New("invalid email format")}
		}

		fmt.Println("this won't be reached")
		return nil
	}

	err := retry.DoWithBackoff(ctx, operation)
	if retry.IsPermanentError(err) {
		fmt.Println("   Correctly identified as permanent error - no retry attempted")
	}

	fmt.Printf("   Total attempts: %d\n", attemptCounter)
	fmt.Println()
}

func exampleRetryableErrors() {
	fmt.Println("6. Selective Retry Based on Error Type")
	fmt.Println("   -----------------------------------")

	ctx := context.Background()

	errNetworkTimeout := errors.New("network timeout")
	errValidationFailed := errors.New("validation failed")

	config := retry.DefaultConfiguration()
	config.MaximumAttempts = 3
	config.RetryableErrors = []error{errNetworkTimeout}

	tests := []struct {
		name        string
		returnError error
	}{
		{"Network timeout (retryable)", errNetworkTimeout},
		{"Validation error (not retryable)", errValidationFailed},
	}

	for _, testCase := range tests {
		fmt.Printf("   %s:\n", testCase.name)
		attemptCounter := 0

		operation := func() error {
			attemptCounter++
			fmt.Printf("      Attempt %d\n", attemptCounter)
			return testCase.returnError
		}

		retry.Do(ctx, config, retry.Exponential, operation)
		fmt.Printf("      Total attempts: %d\n", attemptCounter)
	}

	fmt.Println()
}

func exampleCustomConfiguration() {
	fmt.Println("7. Custom Configuration with Callback")
	fmt.Println("   ----------------------------------")

	ctx := context.Background()

	config := retry.Configuration{
		MaximumAttempts:   4,
		InitialDelay:      50 * time.Millisecond,
		MaximumDelay:      500 * time.Millisecond,
		BackoffMultiplier: 1.5,
		JitterEnabled:     true,
		JitterPercentage:  0.15,
		OnRetry: func(attempt int, delay time.Duration, err error) {
			fmt.Printf("   Retry %d after %v due to: %v\n", attempt, delay, err)
		},
	}

	attemptCounter := 0
	operation := func() error {
		attemptCounter++
		if attemptCounter < 4 {
			return errors.New("temporary failure")
		}
		return nil
	}

	err := retry.Do(ctx, config, retry.Exponential, operation)
	if err != nil {
		fmt.Printf("   Failed: %v\n", err)
	} else {
		fmt.Printf("   Succeeded on attempt %d\n", attemptCounter)
	}

	fmt.Println()
}

func exampleHTTPRequestWithRetry() {
	fmt.Println("8. HTTP Request with Retry")
	fmt.Println("   ----------------------")

	// Simulate making an HTTP request to an unreliable endpoint
	requestCounter := 0

	makeHTTPRequest := func() error {
		requestCounter++

		// Simulate different failure modes
		if requestCounter == 1 {
			return errors.New("connection refused")
		}
		if requestCounter == 2 {
			return errors.New("timeout")
		}

		fmt.Println("   Request succeeded!")
		return nil
	}

	ctx := context.Background()
	err := retry.DoWithBackoff(ctx, makeHTTPRequest)

	if err != nil {
		fmt.Printf("   HTTP request failed: %v\n", err)
	}

	fmt.Printf("   Total attempts: %d\n", requestCounter)
	fmt.Println()
}

func exampleDatabaseOperationWithRetry() {
	fmt.Println("9. Database Operation with Retry")
	fmt.Println("   -----------------------------")

	ctx := context.Background()

	// Custom retry config for database operations
	dbRetryConfig := retry.Configuration{
		MaximumAttempts:   5,
		InitialDelay:      10 * time.Millisecond,
		MaximumDelay:      1 * time.Second,
		BackoffMultiplier: 2.0,
		JitterEnabled:     true,
		JitterPercentage:  0.1,
		RetryableErrors: []error{
			errors.New("deadlock detected"),
			errors.New("connection pool exhausted"),
			errors.New("statement timeout"),
		},
		OnRetry: func(attempt int, delay time.Duration, err error) {
			fmt.Printf("   Database retry %d after %v: %v\n", attempt, delay, err)
		},
	}

	operationCounter := 0
	databaseOperation := func() error {
		operationCounter++

		// Simulate deadlock that resolves on third attempt
		if operationCounter < 3 {
			return errors.New("deadlock detected")
		}

		fmt.Println("   Database operation succeeded")
		return nil
	}

	err := retry.Do(ctx, dbRetryConfig, retry.Exponential, databaseOperation)
	if err != nil {
		fmt.Printf("   Database operation failed: %v\n", err)
	}

	fmt.Printf("   Total attempts: %d\n", operationCounter)
	fmt.Println()
}
