// Package eventbus defines the minimal event emission contract shared by the
// application services. It lets lower layers publish events without importing
// the desktop runtime; the composition root supplies the real implementation.
package eventbus

// Bus publishes a named event with a typed payload.
type Bus interface {
	Emit(name string, payload any)
}
