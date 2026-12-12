package utils

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	// NOTE(ben): Don't import extra packages here lest you bloat Wasm builds.
)

// We have this because otherwise passing a nil *SomeError through Must or
// Must1 will result in a non-nil interface value and a spurious panic.
type comparableError interface {
	comparable
	error
}

// Returns the provided value, or a default value if the input was zero.
func OrDefault[T comparable](v T, def T) T {
	var zero T
	if v == zero {
		return def
	} else {
		return v
	}
}

func Ternary[T any](cond bool, ifTrue, ifFalse T) T {
	if cond {
		return ifTrue
	} else {
		return ifFalse
	}
}

func NonNullSlice[S ~[]E, E any](s S) S {
	if s == nil {
		return S{}
	}
	return s
}

// Takes an (error) return and panics if there is an error.
// Helps avoid `if err != nil` in scripts.
func Must[E comparableError](err E) {
	var zero E
	if err != zero {
		panic(err)
	}
}

// Takes a (something, error) return and panics if there is an error.
// Helps avoid `if err != nil` in scripts.
func Must1[T any, E comparableError](v T, err E) T {
	var zero E
	if err != zero {
		panic(err)
	}
	return v
}

// Takes a (something, something, error) return and panics if there is an
// error. Helps avoid `if err != nil` in scripts.
func Must2[T1 any, T2 any, E comparableError](v1 T1, v2 T2, err E) (T1, T2) {
	var zero E
	if err != zero {
		panic(err)
	}
	return v1, v2
}

func Min[T cmp.Ordered](a, b T) T {
	if a < b {
		return a
	}
	return b
}

func Max[T cmp.Ordered](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func Clamp[T cmp.Ordered](min, t, max T) T {
	return Max(min, Min(t, max))
}

func ClampSlice[T any](s []T, max int) []T {
	return s[:Min(len(s), max)]
}

func DurationRoundUp(d time.Duration, interval time.Duration) time.Duration {
	return (d + interval - 1).Truncate(interval)
}

func NumPages(numThings, thingsPerPage int) int {
	return Max(int(math.Ceil(float64(numThings)/float64(thingsPerPage))), 1)
}

func DaysUntilT(targetTime time.Time, referenceTime time.Time) int {
	d := max(targetTime.Sub(referenceTime), 0)
	return int(DurationRoundUp(d, 24*time.Hour) / (24 * time.Hour))
}

func DaysUntil(t time.Time) int {
	d := max(time.Until(t), 0)
	return int(DurationRoundUp(d, 24*time.Hour) / (24 * time.Hour))
}

// Checks if the given time t is in the range [min, max).
func TimeIsBetween(min, t, max time.Time) bool {
	return (min.Equal(t) || min.Before(t)) && t.Before(max)
}

/*
Recover a panic and convert it to a returned error. Call it like so:

	func MyFunc() (err error) {
		defer utils.RecoverPanicAsError(&err)
	}

If an error was already present, it will be [errors.Join]'d with the panicked
error. Therefore, [errors.Is] and [errors.As] may still be used. (It is worth
noting that this case should be rare, since a panic will usually occur before
an error value is returned.)
*/
func RecoverPanicAsError(err *error) {
	if r := recover(); r != nil {
		var existingError error
		if err != nil {
			existingError = *err
		}

		var recoveredErr error
		if rerr, ok := r.(error); ok {
			recoveredErr = rerr
		} else {
			recoveredErr = fmt.Errorf("panic with value: %v", r)
		}

		// NOTE(ben): This used to use an oops error, but because oops pulls in all
		// of zerolog, I changed it to just a plain old error. Probably oops is all
		// trash that should be replaced anyway, but if we turn out to want it
		// back, we should maybe factor the zerolog-specific stuff into its own
		// package so that the core of wrapping and stack-tracing can be preserved.
		*err = fmt.Errorf("panic recovered as error: %w", errors.Join(existingError, recoveredErr))
	}
}

var ErrSleepInterrupted = errors.New("sleep interrupted by context cancellation")

// An alternative to [time.Sleep] that can be interrupted by a [context.Context].
func SleepContext(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ErrSleepInterrupted
	case <-time.After(d):
		return nil
	}
}

// Panics if the provided value is falsy (so, zero). This works for booleans
// but also normal values, through the magic of generics.
func Assert[T comparable](value T, msg ...any) {
	var zero T
	if value == zero {
		var finalMsg strings.Builder
		for i, arg := range msg {
			if i > 0 {
				finalMsg.WriteString(" ")
			}
			fmt.Fprintf(&finalMsg, "%v", arg)
		}
		panic(finalMsg.String())
	}
}

// Produces a new slice by applying the callback function to each element.
//
// NOTE(ben): As always, don't abuse this! :) For loops are still ok to use.
// But sometimes it's just convenient to do this inline.
func Map[S ~[]E1, E1, E2 any](s S, f func(E1) E2) []E2 {
	if s == nil {
		return nil
	}
	res := make([]E2, len(s))
	for i, v := range s {
		res[i] = f(v)
	}
	return res
}

func MapP[S ~[]E1, E1, E2 any](s S, f func(*E1) E2) []E2 {
	if s == nil {
		return nil
	}
	res := make([]E2, len(s))
	for i := range s {
		res[i] = f(&s[i])
	}
	return res
}

func AsMap[S ~[]E1, E1 any, K comparable](s S, f func(E1) K) map[K]E1 {
	res := make(map[K]E1, len(s))
	for _, v := range s {
		res[f(v)] = v
	}
	return res
}

func Btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Just a utility that wraps up the very common pattern for an optional send:
//
//	select {
//	case c <- v:
//	default:
//	}
//
// Returns whether the send succeeded.
func TrySend[T any](c chan<- T, v T) bool {
	select {
	case c <- v:
		return true
	default:
		return false
	}
}

// Just a utility that wraps up the very common pattern for an optional receive:
//
//	select {
//	case <-c:
//	default:
//	}
//
// Returns the received value, if any.
func TryReceive[T any](c <-chan T) (T, bool) {
	select {
	case res := <-c:
		return res, true
	default:
		var zero T
		return zero, false
	}
}

// Sends a value to a channel but will cancel and return false if the context
// is canceled.
func SendCtx[T any](ctx context.Context, c chan<- T, v T) bool {
	select {
	case c <- v:
		return true
	case <-ctx.Done():
		return false
	}
}

// Receives a value from a channel but will cancel and return false if the
// context is canceled.
func ReceiveCtx[T any](ctx context.Context, c <-chan T) (T, bool) {
	select {
	case res := <-c:
		return res, true
	case <-ctx.Done():
		var zero T
		return zero, false
	}
}
