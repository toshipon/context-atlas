package core

import "context"

// ---------------------------------------------------------------------------------------------
// Listing only what changed (ADR 0078)
// ---------------------------------------------------------------------------------------------

// Listing is what a listing of a source gave, and where it ended: the items it yielded, the
// places it could not list among them, and a mark the service gave for "now", from which it
// can say what changed. The mark means something to the adapter that gave it and to nothing
// else. An empty mark means the next listing must be whole.
type Listing struct {
	Mark  string
	Items []SourceItem
}

// Lister is implemented by an adapter that can ask its service for what changed since the mark
// of a listing it made.
type Lister interface {
	// List lists as Discover does and returns the listing it yielded. Given an earlier listing
	// of its own with a mark, it may ask only for what changed since and yield the rest as it
	// was then, with the same revisions and tags; nil lists everything. Either way the listing
	// it returns has the mark the next one starts from.
	List(ctx context.Context, since *Listing, yield func(SourceItem) bool) (Listing, error)
}

// Merged is an earlier listing brought up to date: every earlier item that nothing stands in
// for, and what was listed afresh. An earlier item is replaced by a fresh one of its path, and
// by whatever replaced says is listed again (the documents beneath an item that was listed
// again, which may be fewer than before). The order is the earlier one, then the fresh items.
func (l Listing) Merged(fresh []SourceItem, replaced func(path string) bool) []SourceItem {
	again := make(map[string]bool, len(fresh))
	for _, item := range fresh {
		again[item.Locator.Path] = true
	}
	out := make([]SourceItem, 0, len(l.Items)+len(fresh))
	for _, item := range l.Items {
		if again[item.Locator.Path] || (replaced != nil && replaced(item.Locator.Path)) {
			continue
		}
		out = append(out, item)
	}
	return append(out, fresh...)
}
