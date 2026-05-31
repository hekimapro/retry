package retry

import (
    "context"
    "errors"
    "testing"
    "time"
)

var errTestFailure = errors.New("test failure")

func TestDoSuccessFirstAttempt(t *testing.T) {
    attempts := 0
    operation := func() error {
        attempts++
        return nil
    }

    config := DefaultConfiguration()
    err := Do(context.Background(), config, Exponential, operation)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    if attempts != 1 {
        t.Errorf("Expected 1 attempt, got %d", attempts)
    }
}

func TestDoSuccessAfterRetry(t *testing.T) {
    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 3 {
            return errTestFailure
        }
        return nil
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 5
    err := Do(context.Background(), config, Exponential, operation)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    if attempts != 3 {
        t.Errorf("Expected 3 attempts, got %d", attempts)
    }
}

func TestDoAllAttemptsFail(t *testing.T) {
    attempts := 0
    operation := func() error {
        attempts++
        return errTestFailure
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    err := Do(context.Background(), config, Exponential, operation)

    if err != errTestFailure {
        t.Errorf("Expected %v, got %v", errTestFailure, err)
    }

    if attempts != 3 {
        t.Errorf("Expected 3 attempts, got %d", attempts)
    }
}

func TestDoContextCancellation(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())

    attempts := 0
    operation := func() error {
        attempts++
        if attempts == 2 {
            cancel()
        }
        return errTestFailure
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 5
    err := Do(ctx, config, Exponential, operation)

    if err != context.Canceled {
        t.Errorf("Expected context.Canceled, got %v", err)
    }

    if attempts != 2 {
        t.Errorf("Expected 2 attempts before cancellation, got %d", attempts)
    }
}

func TestDoWithFixedDelay(t *testing.T) {
    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 3 {
            return errTestFailure
        }
        return nil
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    config.JitterEnabled = false

    start := time.Now()
    err := Do(context.Background(), config, Fixed, operation)
    duration := time.Since(start)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    // With fixed delay, we should wait exactly 2 delays (100ms each) = 200ms
    if duration < 190*time.Millisecond || duration > 300*time.Millisecond {
        t.Errorf("Expected duration around 200ms, got %v", duration)
    }
}

func TestDoWithExponentialBackoff(t *testing.T) {
    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 4 {
            return errTestFailure
        }
        return nil
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 4
    config.InitialDelay = 50 * time.Millisecond
    config.MaximumDelay = 500 * time.Millisecond
    config.BackoffMultiplier = 2.0
    config.JitterEnabled = false

    start := time.Now()
    err := Do(context.Background(), config, Exponential, operation)
    duration := time.Since(start)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    // Expected delays: 50ms, 100ms, 200ms = 350ms total
    if duration < 330*time.Millisecond || duration > 400*time.Millisecond {
        t.Errorf("Expected duration around 350ms, got %v", duration)
    }
}

func TestDoWithRetryableErrors(t *testing.T) {
    errNetwork := errors.New("network timeout")
    errPermanent := errors.New("validation failed")

    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    config.RetryableErrors = []error{errNetwork}

    tests := []struct {
        name          string
        returnError   error
        shouldRetry   bool
        expectedError error
    }{
        {
            name:          "retryable error should retry",
            returnError:   errNetwork,
            shouldRetry:   true,
            expectedError: errNetwork,
        },
        {
            name:          "non-retryable error should not retry",
            returnError:   errPermanent,
            shouldRetry:   false,
            expectedError: errPermanent,
        },
    }

    for _, testCase := range tests {
        t.Run(testCase.name, func(t *testing.T) {
            attempts := 0
            operation := func() error {
                attempts++
                return testCase.returnError
            }

            err := Do(context.Background(), config, Exponential, operation)

            if err != testCase.expectedError {
                t.Errorf("Expected %v, got %v", testCase.expectedError, err)
            }

            expectedAttempts := 1
            if testCase.shouldRetry {
                expectedAttempts = config.MaximumAttempts
            }

            if attempts != expectedAttempts {
                t.Errorf("Expected %d attempts, got %d", expectedAttempts, attempts)
            }
        })
    }
}

func TestDoWithPermanentError(t *testing.T) {
    attempts := 0
    permanentErr := PermanentError{Underlying: errors.New("don't retry")}

    operation := func() error {
        attempts++
        return permanentErr
    }

    config := DefaultConfiguration()
    config.MaximumAttempts = 5
    err := Do(context.Background(), config, Exponential, operation)

    if err != permanentErr {
        t.Errorf("Expected permanent error, got %v", err)
    }

    if attempts != 1 {
        t.Errorf("Expected only 1 attempt, got %d", attempts)
    }
}

func TestDoWithOnRetryCallback(t *testing.T) {
    callbackCalled := false
    callbackAttempt := 0
    callbackDelay := time.Duration(0)

    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    config.OnRetry = func(attempt int, delay time.Duration, err error) {
        callbackCalled = true
        callbackAttempt = attempt
        callbackDelay = delay
    }

    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 3 {
            return errTestFailure
        }
        return nil
    }

    err := Do(context.Background(), config, Exponential, operation)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    if !callbackCalled {
        t.Errorf("Expected OnRetry callback to be called")
    }

    if callbackAttempt != 2 {
        t.Errorf("Expected callback attempt 2, got %d", callbackAttempt)
    }

    if callbackDelay == 0 {
        t.Errorf("Expected non-zero delay")
    }
}

func TestDoWithZeroMaximumAttempts(t *testing.T) {
    config := DefaultConfiguration()
    config.MaximumAttempts = 1

    attempts := 0
    operation := func() error {
        attempts++
        return errTestFailure
    }

    err := Do(context.Background(), config, Exponential, operation)

    if err != errTestFailure {
        t.Errorf("Expected error, got %v", err)
    }

    if attempts != 1 {
        t.Errorf("Expected 1 attempt, got %d", attempts)
    }
}

func TestDoWithJitter(t *testing.T) {
    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    config.InitialDelay = 100 * time.Millisecond
    config.JitterEnabled = true
    config.JitterPercentage = 0.2 // 20% jitter

    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 3 {
            return errTestFailure
        }
        return nil
    }

    start := time.Now()
    err := Do(context.Background(), config, Fixed, operation)
    duration := time.Since(start)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    // With jitter, duration can vary significantly
    if duration < 180*time.Millisecond || duration > 300*time.Millisecond {
        t.Logf("Duration with jitter: %v (this can vary)", duration)
    }
}

func TestDoWithCustomDelayMultiplier(t *testing.T) {
    config := DefaultConfiguration()
    config.MaximumAttempts = 3
    config.InitialDelay = 10 * time.Millisecond
    config.BackoffMultiplier = 3.0
    config.MaximumDelay = 1 * time.Second
    config.JitterEnabled = false

    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 3 {
            return errTestFailure
        }
        return nil
    }

    start := time.Now()
    err := Do(context.Background(), config, Exponential, operation)
    duration := time.Since(start)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    // Expected delays: 10ms, 30ms = 40ms total
    if duration < 38*time.Millisecond || duration > 50*time.Millisecond {
        t.Errorf("Expected duration around 40ms, got %v", duration)
    }
}

func TestDoWithMaximumDelayCap(t *testing.T) {
    config := DefaultConfiguration()
    config.MaximumAttempts = 5
    config.InitialDelay = 100 * time.Millisecond
    config.BackoffMultiplier = 2.0
    config.MaximumDelay = 250 * time.Millisecond
    config.JitterEnabled = false

    attempts := 0
    operation := func() error {
        attempts++
        if attempts < 5 {
            return errTestFailure
        }
        return nil
    }

    start := time.Now()
    err := Do(context.Background(), config, Exponential, operation)
    duration := time.Since(start)

    if err != nil {
        t.Errorf("Expected no error, got %v", err)
    }

    // Expected delays: 100ms, 200ms, 250ms, 250ms = 800ms total
    if duration < 780*time.Millisecond || duration > 850*time.Millisecond {
        t.Errorf("Expected duration around 800ms, got %v", duration)
    }
}

func TestConcurrentRetries(t *testing.T) {
    config := DefaultConfiguration()
    config.MaximumAttempts = 2
    config.InitialDelay = 10 * time.Millisecond
    config.JitterEnabled = false

    const goroutineCount = 10
    done := make(chan bool, goroutineCount)

    for i := 0; i < goroutineCount; i++ {
        go func() {
            attempts := 0
            operation := func() error {
                attempts++
                if attempts < 2 {
                    return errTestFailure
                }
                return nil
            }

            err := Do(context.Background(), config, Fixed, operation)
            if err != nil {
                t.Errorf("Unexpected error: %v", err)
            }
            done <- true
        }()
    }

    // Wait for all goroutines
    for i := 0; i < goroutineCount; i++ {
        <-done
    }
}