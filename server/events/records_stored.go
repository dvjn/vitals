// Package events is what happens in the app that other parts of it act on.
package events

// RecordsStored is new, changed or deleted raw records of a person's.
type RecordsStored struct {
	UserID int64
}
